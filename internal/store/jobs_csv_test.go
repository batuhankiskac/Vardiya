package store

import (
	"bytes"
	"encoding/csv"
	"fmt"
	"strconv"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestJobsCSVHeaderQuotingAndOrder(t *testing.T) {
	s := openTest(t)
	a := job("Acme", "First", "İstanbul", model.EmploymentInternship, model.RemoteRemote, "csv-1")
	a.Seniority = "intern"
	a.RoleCategory = "software"
	a.Language = "tr"
	a.PostedAt = "2026-12-01T00:00:00Z"
	a.DeadlineAt = "2026-12-31T00:00:00Z"
	b := job("Beta", "Second", "Ankara", model.EmploymentFullTime, model.RemoteHybrid, "csv-2")
	if _, _, err := s.UpsertJobs(ctx, "2026-12-16T10:00:00Z", []model.Job{a, b}); err != nil {
		t.Fatal(err)
	}
	// Force tricky text plus match metadata through the store.
	var firstID, secondID int64
	if err := s.DB().QueryRow(`SELECT id FROM jobs WHERE title = ?`, "First").Scan(&firstID); err != nil {
		t.Fatal(err)
	}
	if err := s.DB().QueryRow(`SELECT id FROM jobs WHERE title = ?`, "Second").Scan(&secondID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`UPDATE jobs SET title = ?, company = ?, notes = ?, match_score = ?, match_status = ?, closed = 0 WHERE id = ?`,
		"Intern, \"Backend\"\nEngineer", "Acme, Inc", "line1\nline2, \"quoted\"", 82.5, "ranked", firstID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`UPDATE jobs SET closed = 1 WHERE id = ?`, secondID); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	n, err := s.JobsCSV(ctx, &buf)
	if err != nil {
		t.Fatal(err)
	}
	if n != 2 {
		t.Fatalf("rows = %d, want 2", n)
	}
	raw := buf.Bytes()
	if !bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("missing UTF-8 BOM")
	}
	r := csv.NewReader(bytes.NewReader(raw[3:]))
	recs, err := r.ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != 3 {
		t.Fatalf("records = %d, want 3", len(recs))
	}
	wantHeader := "id,title,company,company_slug,source,url,apply_url,city,country,remote,employment_type,seniority,role_category,language,posted_at,deadline_at,first_seen_at,last_seen_at,closed,user_state,match_score,match_status,notes"
	if got := strings.Join(recs[0], ","); got != wantHeader {
		t.Fatalf("header = %q", got)
	}
	col := map[string]int{}
	for i, h := range recs[0] {
		col[h] = i
	}
	row1, row2 := recs[1], recs[2]
	// Deterministic order by id.
	if row1[col["id"]] != "1" || row2[col["id"]] != "2" {
		t.Fatalf("ids = %q, %q; want 1,2", row1[col["id"]], row2[col["id"]])
	}
	if row1[col["title"]] != "Intern, \"Backend\"\nEngineer" || row1[col["company"]] != "Acme, Inc" || row1[col["notes"]] != "line1\nline2, \"quoted\"" {
		t.Errorf("quoting round trip failed: %+v", row1)
	}
	if row1[col["match_score"]] != "82.5" || row1[col["match_status"]] != "ranked" || row1[col["closed"]] != "false" {
		t.Errorf("first metadata = score %q status %q closed %q", row1[col["match_score"]], row1[col["match_status"]], row1[col["closed"]])
	}
	if row1[col["city"]] != "İstanbul" || row1[col["country"]] != "TR" || row1[col["remote"]] != "remote" ||
		row1[col["employment_type"]] != "internship" || row1[col["seniority"]] != "intern" ||
		row1[col["role_category"]] != "software" || row1[col["language"]] != "tr" ||
		row1[col["posted_at"]] != "2026-12-01T00:00:00Z" || row1[col["deadline_at"]] != "2026-12-31T00:00:00Z" {
		t.Errorf("job fields = %+v", row1)
	}
	if row2[col["closed"]] != "true" || row2[col["city"]] != "Ankara" || row2[col["country"]] != "TR" || row2[col["remote"]] != "hybrid" {
		t.Errorf("second row = %+v", row2)
	}
}

func TestJobsCSVNeutralizesFormulaCells(t *testing.T) {
	s := openTest(t)
	leads := []string{"=HYPERLINK(\"http://x\",\"x\")", "+1+1", "-2+3", "@SUM(A1)", "\t=cmd", "\r=cmd"}
	jobs := make([]model.Job, 0, len(leads))
	for i, lead := range leads {
		jobs = append(jobs, job("Acme", fmt.Sprintf("%sTitle%d", lead, i), "İstanbul", model.EmploymentInternship, model.RemoteOnsite, fmt.Sprintf("f%d", i)))
	}
	if _, _, err := s.UpsertJobs(ctx, "2026-12-16T10:00:00Z", jobs); err != nil {
		t.Fatal(err)
	}
	var firstID int64
	if err := s.DB().QueryRow(`SELECT id FROM jobs ORDER BY id LIMIT 1`).Scan(&firstID); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`UPDATE jobs SET match_score = 50.5`); err != nil {
		t.Fatal(err)
	}
	if _, err := s.DB().Exec(`UPDATE jobs SET notes = ? WHERE id = ?`, "normal note", firstID); err != nil {
		t.Fatal(err)
	}

	var buf bytes.Buffer
	n, err := s.JobsCSV(ctx, &buf)
	if err != nil || n != len(leads) {
		t.Fatalf("jobs csv = %d, %v", n, err)
	}
	raw := buf.Bytes()
	if !bytes.HasPrefix(raw, []byte{0xEF, 0xBB, 0xBF}) {
		t.Fatal("missing UTF-8 BOM")
	}
	recs, err := csv.NewReader(bytes.NewReader(raw[3:])).ReadAll()
	if err != nil {
		t.Fatal(err)
	}
	if len(recs) != len(leads)+1 {
		t.Fatalf("records = %d, want %d", len(recs), len(leads)+1)
	}
	col := map[string]int{}
	for i, h := range recs[0] {
		col[h] = i
	}
	seenTitles := map[string]bool{}
	notes := map[string]string{}
	for _, row := range recs[1:] {
		if _, err := strconv.ParseInt(row[col["id"]], 10, 64); err != nil {
			t.Errorf("id cell %q was not numeric: %v", row[col["id"]], err)
		}
		if row[col["match_score"]] != "50.5" {
			t.Errorf("match_score = %q, want numeric 50.5", row[col["match_score"]])
		}
		if row[col["company"]] != "Acme" {
			t.Errorf("ordinary company mangled: %q", row[col["company"]])
		}
		seenTitles[row[col["title"]]] = true
		notes[row[col["id"]]] = row[col["notes"]]
	}
	for i, lead := range leads {
		want := "'" + fmt.Sprintf("%sTitle%d", lead, i)
		if !seenTitles[want] {
			t.Errorf("missing neutralized title %q; got titles %v", want, seenTitles)
		}
	}
	if notes[strconv.FormatInt(firstID, 10)] != "normal note" {
		t.Errorf("ordinary notes mangled: %q", notes[strconv.FormatInt(firstID, 10)])
	}
}
