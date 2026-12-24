package collect

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// Two calls stored as one job before migration 1237: the second becomes a job
// of its own, with its text. As a "known" posting it came without one.
func TestBughuntR28CSplitCallHasItsText(t *testing.T) {
	ctx := t.Context()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if strings.HasSuffix(r.URL.Path, "/GetIlanPreviewPublic") {
			var q struct{ IlanGuid string }
			_ = json.NewDecoder(r.Body).Decode(&q)
			_ = json.NewEncoder(w).Encode(map[string]string{"ilanMetni": "Metin " + q.IlanGuid + strings.Repeat(" sözleşmeli personel alınacaktır", 20)})
			return
		}
		call := func(id string) map[string]any {
			return map[string]any{"guid": id, "kurumAdi": "ÖRNEK ÜNİVERSİTESİ", "ilanBaslik": "Personel Alımı", "ilanTipi": 1, "bitTarih": "2099-01-10T23:59:00"}
		}
		_ = json.NewEncoder(w).Encode(map[string]any{"searchIlan": []any{call("a"), call("b")}})
	}))
	defer srv.Close()

	st, err := store.Open(filepath.Join(t.TempDir(), "k.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	co := model.Company{Slug: "kariyerkapisi", Name: "Kariyer Kapısı", ATS: model.ATSKariyerKapisi, Board: "feed"}
	if err := st.SyncCompanies(ctx, []model.Company{co}); err != nil {
		t.Fatal(err)
	}
	old := Normalize(co, sources.RawJob{SourceID: "a", Title: "Personel Alımı", Company: "ÖRNEK ÜNİVERSİTESİ", URL: "https://example.com/a",
		CountryHint: "TR", DescriptionHTML: "Metin a" + strings.Repeat(" sözleşmeli personel alınacaktır", 20)})
	old.CanonicalKey = strings.TrimSuffix(old.CanonicalKey, "|a") // as 0.9.2 stored it
	old.Postings = append(old.Postings, model.Posting{Source: co.ATS, SourceID: "b", URL: "https://example.com/b"})
	ids, _, err := st.UpsertJobs(ctx, "2026-12-20T00:00:00Z", []model.Job{old})
	if err != nil {
		t.Fatal(err)
	}
	if err := st.SetUserState(ctx, ids[0], model.StateApplied); err != nil {
		t.Fatal(err)
	}
	b, err := os.ReadFile("../store/migrations/1237_public_call_keys.sql")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := st.DB().ExecContext(ctx, string(b)); err != nil {
		t.Fatal(err)
	}

	src := &sources.KariyerKapisi{APIURL: srv.URL, SiteURL: "https://example.com"}
	c := New(st, sources.Registry{co.ATS: src}, Options{Client: srv.Client()})
	bhFetch(t, c, co.Slug)
	for id, want := range map[string]model.UserState{"a": model.StateApplied, "b": model.StateNew} {
		job, ok, err := st.JobIDBySource(ctx, string(co.ATS), id)
		if err != nil || !ok {
			t.Fatalf("call %s: %v %v", id, ok, err)
		}
		j, err := st.GetJob(ctx, job)
		if err != nil || !strings.Contains(j.DescriptionText, "Metin "+id) || j.UserState != want || j.SourceID != id || j.Closed {
			t.Errorf("call %s: source %s, state %s, closed %v, text %.40q, %v", id, j.SourceID, j.UserState, j.Closed, j.DescriptionText, err)
		}
	}
}
