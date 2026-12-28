package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"strconv"
	"strings"

	"github.com/batuhankiskac/vardiya/internal/i18n"
)

// mergeColumns are the fields a user can correct that a merge moves. The deadline
// has its own rules (moveDeadline).
var mergeColumns = []string{"employment_type", "remote", "city", "country", "seniority", "language", "role_category"}

// pin is the value of a field and who decided it.
type pin struct{ value, src string }

// readPins loads every correctable field of a job.
func readPins(ctx context.Context, tx *sql.Tx, id int64) (map[string]pin, error) {
	vals := make([]string, len(mergeColumns))
	var src, reqs string
	dest := []any{&src, &reqs}
	q := `SELECT field_src, COALESCE(requirements, '')`
	for i, c := range mergeColumns {
		q += `, ` + c
		dest = append(dest, &vals[i])
	}
	if err := tx.QueryRowContext(ctx, q+` FROM jobs WHERE id = ?`, id).Scan(dest...); err != nil {
		return nil, err
	}
	m, out := parseFieldSrc(src), map[string]pin{}
	for i, c := range mergeColumns {
		out[c] = pin{vals[i], m[c]}
	}
	r := decodeRequirements(reqs)
	out["class_years"] = pin{r.ClassYears, m["class_years"]}
	out["graduation_window"] = pin{r.GraduationWindow, m["graduation_window"]}
	out["gpa_min"] = pin{strconv.FormatFloat(r.GPAMin, 'g', -1, 64), m["gpa_min"]}
	return out, nil
}

// writePins stores the given fields of a job with their sources.
func writePins(ctx context.Context, tx *sql.Tx, id int64, set map[string]pin) error {
	if len(set) == 0 {
		return nil
	}
	var src, reqs string
	if err := tx.QueryRowContext(ctx, `SELECT field_src, COALESCE(requirements, '') FROM jobs WHERE id = ?`, id).Scan(&src, &reqs); err != nil {
		return err
	}
	m, r, asked := parseFieldSrc(src), decodeRequirements(reqs), false
	for f, p := range set {
		if delete(m, f); p.src != "" {
			m[f] = p.src
		}
		switch f {
		case "class_years":
			r.ClassYears, asked = p.value, true
		case "graduation_window":
			r.GraduationWindow, asked = p.value, true
		case "gpa_min":
			r.GPAMin, _ = strconv.ParseFloat(p.value, 64)
			asked = true
		default: // one of mergeColumns
			if _, err := tx.ExecContext(ctx, `UPDATE jobs SET `+f+` = ? WHERE id = ?`, p.value, id); err != nil {
				return err
			}
		}
	}
	if asked {
		reqs = mustJSON(r)
	}
	if _, err := tx.ExecContext(ctx, `UPDATE jobs SET field_src = ?, requirements = NULLIF(?, '') WHERE id = ?`, encodeFieldSrc(m), reqs, id); err != nil {
		return err
	}
	if err := indexPlace(ctx, tx, id); err != nil {
		return err
	}
	return rejudge(ctx, tx, id)
}

// oldPins is the form of job_merges.old_fields.
type oldPins map[string][2]string

func saveOldPins(ctx context.Context, tx *sql.Tx, dupID int64, old oldPins) error {
	_, err := tx.ExecContext(ctx, `UPDATE job_merges SET old_fields = ? WHERE job_id = ?`, mustJSON(old), dupID)
	return err
}

// moveFields gives what the user corrected on the copy to the kept job, except
// where that has a value of the user too.
func moveFields(ctx context.Context, tx *sql.Tx, dupID, intoID int64) error {
	from, err := readPins(ctx, tx, dupID)
	if err != nil {
		return err
	}
	to, err := readPins(ctx, tx, intoID)
	if err != nil {
		return err
	}
	set, old := map[string]pin{}, oldPins{}
	for f, p := range from {
		if p.src == SrcUser && to[f].src != SrcUser {
			set[f], old[f] = p, [2]string{to[f].value, to[f].src}
		}
	}
	if len(set) == 0 {
		return nil
	}
	if err := writePins(ctx, tx, intoID, set); err != nil {
		return err
	}
	return saveOldPins(ctx, tx, dupID, old)
}

// takeFieldsBack undoes moveFields, unless the user changed the field since. Like
// the deadline, a value another merged copy has too becomes that one's.
func takeFieldsBack(ctx context.Context, tx *sql.Tx, dupID, kept int64, stored string) error {
	var old oldPins
	if json.Unmarshal([]byte(stored), &old) != nil || len(old) == 0 {
		return nil
	}
	from, err := readPins(ctx, tx, dupID)
	if err != nil {
		return err
	}
	now, err := readPins(ctx, tx, kept)
	if err != nil {
		return err
	}
	others, err := mergedCopies(ctx, tx, kept)
	if err != nil {
		return err
	}
	set := map[string]pin{}
	for f, o := range old {
		if now[f] == from[f] {
			set[f] = pin{o[0], o[1]}
		}
	}
	for _, c := range others {
		have, err := readPins(ctx, tx, c.id)
		if err != nil {
			return err
		}
		theirs := oldPins{}
		_ = json.Unmarshal([]byte(c.old), &theirs)
		took := false
		for f := range set {
			if o, mine := old[f]; mine && have[f].src == SrcUser {
				set[f], theirs[f], took = have[f], o, true
				delete(old, f) // the first copy takes it
			}
		}
		if took {
			if err := saveOldPins(ctx, tx, c.id, theirs); err != nil {
				return err
			}
		}
	}
	return writePins(ctx, tx, kept, set)
}

type mergedCopy struct {
	id  int64
	old string
}

func mergedCopies(ctx context.Context, tx *sql.Tx, kept int64) ([]mergedCopy, error) {
	rows, err := tx.QueryContext(ctx, `SELECT job_id, old_fields FROM job_merges WHERE into_id = ? ORDER BY job_id`, kept)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []mergedCopy
	for rows.Next() {
		var c mergedCopy
		if err := rows.Scan(&c.id, &c.old); err != nil {
			return nil, err
		}
		out = append(out, c)
	}
	return out, rows.Err()
}

// moveText gives the text of the copy to a kept job that has none, or only what an alert
// mail said: the copy is out of sight and out of the search.
func moveText(ctx context.Context, tx *sql.Tx, dupID, intoID int64) error {
	var before, after string
	if err := tx.QueryRowContext(ctx, `SELECT description_text FROM jobs WHERE id = ?`, intoID).Scan(&before); err != nil {
		return err
	}
	if err := giveText(ctx, tx, dupID, intoID); err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, `SELECT description_text FROM jobs WHERE id = ?`, intoID).Scan(&after); err != nil {
		return err
	}
	if Rewritten(before, after) {
		return markRewritten(ctx, tx, intoID)
	}
	return nil
}

// giveText is moveText without a word about what was made from the text before.
func giveText(ctx context.Context, tx *sql.Tx, dupID, intoID int64) error {
	var text, html, oldText, oldHTML string
	if err := tx.QueryRowContext(ctx, `SELECT description_text, description_html FROM jobs WHERE id = ?`, dupID).Scan(&text, &html); err != nil {
		return err
	}
	if err := tx.QueryRowContext(ctx, `SELECT description_text, description_html FROM jobs WHERE id = ?`, intoID).Scan(&oldText, &oldHTML); err != nil {
		return err
	}
	if strings.TrimSpace(text) == "" || strings.TrimSpace(oldText) != "" && !(onlyAlert(oldText) && !onlyAlert(text)) {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE jobs SET description_text = ?, description_html = ? WHERE id = ?`, text, html, intoID); err != nil {
		return err
	}
	// The text before may be that of another copy, which may leave first: the undo goes
	// back to the job's own.
	err := tx.QueryRowContext(ctx, `SELECT old_text, old_html FROM job_merges WHERE into_id = ? AND job_id <> ? AND text_given = 1 AND given_text = ? LIMIT 1`, intoID, dupID, oldText).Scan(&oldText, &oldHTML)
	if err != nil && err != sql.ErrNoRows {
		return err
	}
	if _, err := tx.ExecContext(ctx, `UPDATE job_merges SET text_given = 1, given_text = ?, old_text = ?, old_html = ? WHERE job_id = ?`, text, oldText, oldHTML, dupID); err != nil {
		return err
	}
	return indexText(ctx, tx, intoID)
}

// onlyAlert reports a text that says itself that it is from an alert mail, in either
// language: it ends with the line of emailimport.Candidate.Description.
func onlyAlert(text string) bool {
	for _, lang := range []string{i18n.TR, i18n.EN} {
		_, end, _ := strings.Cut(i18n.T(lang, "emailimport.fromAlert", "\x00"), "\x00")
		if strings.HasSuffix(strings.TrimSpace(text), strings.TrimSpace(end)) {
			return true
		}
	}
	return false
}

// takeTextBack undoes moveText while the text is still the given one. The copy may
// have a newer one since.
func takeTextBack(ctx context.Context, tx *sql.Tx, dupID, kept int64, given, oldText, oldHTML string) error {
	var before, after string
	if err := tx.QueryRowContext(ctx, `SELECT description_text FROM jobs WHERE id = ?`, kept).Scan(&before); err != nil {
		return err
	}
	r, err := tx.ExecContext(ctx, `UPDATE jobs SET description_text = ?, description_html = ?
		WHERE id = ? AND description_text = COALESCE(NULLIF(?, ''), (SELECT description_text FROM jobs WHERE id = ?))`, oldText, oldHTML, kept, given, dupID)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return nil
	}
	if err := indexText(ctx, tx, kept); err != nil {
		return err
	}
	// Another copy that is still merged gives its own; that of a posting goes before that
	// of an alert mail.
	copies, err := mergedCopies(ctx, tx, kept)
	if err != nil {
		return err
	}
	for _, c := range copies {
		if err := giveText(ctx, tx, c.id, kept); err != nil {
			return err
		}
	}
	if err := tx.QueryRowContext(ctx, `SELECT description_text FROM jobs WHERE id = ?`, kept).Scan(&after); err != nil {
		return err
	}
	if Rewritten(before, after) {
		return markRewritten(ctx, tx, kept)
	}
	return nil
}

// fillSalary gives a job whose own posting names no pay that of the copy merged into it
// first, and takes back one of a copy that has gone.
func fillSalary(ctx context.Context, tx *sql.Tx, id int64) error {
	var pay, fields string
	if err := tx.QueryRowContext(ctx, `SELECT salary_text, field_src FROM jobs WHERE id = ?`, id).Scan(&pay, &fields); err != nil {
		return err
	}
	src := parseFieldSrc(fields)
	if pay != "" && src["salary_text"] != SrcCopy {
		return nil
	}
	var from int64
	err := tx.QueryRowContext(ctx, `SELECT m.job_id FROM job_merges m JOIN jobs j ON j.id = m.job_id WHERE m.into_id = ? AND j.salary_text <> '' ORDER BY m.merged_at, m.job_id LIMIT 1`, id).Scan(&from)
	switch {
	case err == nil:
		src["salary_text"] = SrcCopy
	case !errors.Is(err, sql.ErrNoRows):
		return err
	case pay == "":
		return nil
	default:
		delete(src, "salary_text")
		if _, err := tx.ExecContext(ctx, `UPDATE jobs SET salary_text = '' WHERE id = ?`, id); err != nil {
			return err
		}
		if err := clearSalary(ctx, tx, id); err != nil {
			return err
		}
	}
	if from != 0 {
		if _, err := tx.ExecContext(ctx, `UPDATE jobs SET (salary_text, salary_min, salary_max, salary_currency, salary_period, salary_net) =
			(SELECT salary_text, salary_min, salary_max, salary_currency, salary_period, salary_net FROM jobs WHERE id = ?) WHERE id = ?`, from, id); err != nil {
			return err
		}
	}
	_, err = tx.ExecContext(ctx, `UPDATE jobs SET field_src = ? WHERE id = ?`, encodeFieldSrc(src), id)
	return err
}

// indexText brings the text in the search index up to date.
func indexText(ctx context.Context, tx *sql.Tx, id int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE jobs_fts SET description_text = vardiya_fold(j.description_text) FROM jobs j WHERE j.id = jobs_fts.rowid AND jobs_fts.rowid = ?`, id)
	return err
}
