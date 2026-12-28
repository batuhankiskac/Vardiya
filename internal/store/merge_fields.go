package store

import (
	"context"
	"database/sql"
	"encoding/json"
	"strconv"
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

// moveText gives the text of the copy to a kept job that has none (one known from
// an alert mail): the copy is out of sight and out of the search.
func moveText(ctx context.Context, tx *sql.Tx, dupID, intoID int64) error {
	r, err := tx.ExecContext(ctx, `UPDATE jobs SET description_text = d.description_text, description_html = d.description_html
		FROM (SELECT description_text, description_html FROM jobs WHERE id = ?) d
		WHERE jobs.id = ? AND trim(jobs.description_text) = '' AND trim(d.description_text) <> ''`, dupID, intoID)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return nil
	}
	if _, err := tx.ExecContext(ctx, `UPDATE job_merges SET text_given = 1, given_text = (SELECT description_text FROM jobs WHERE id = ?) WHERE job_id = ?`, dupID, dupID); err != nil {
		return err
	}
	return indexText(ctx, tx, intoID)
}

// takeTextBack undoes moveText while the text is still the given one. The copy may
// have a newer one since.
func takeTextBack(ctx context.Context, tx *sql.Tx, dupID, kept int64, given string) error {
	r, err := tx.ExecContext(ctx, `UPDATE jobs SET description_text = '', description_html = ''
		WHERE id = ? AND description_text = COALESCE(NULLIF(?, ''), (SELECT description_text FROM jobs WHERE id = ?))`, kept, given, dupID)
	if err != nil {
		return err
	}
	if n, _ := r.RowsAffected(); n == 0 {
		return nil
	}
	if err := indexText(ctx, tx, kept); err != nil {
		return err
	}
	// Another copy that is still merged gives its own.
	var other int64
	err = tx.QueryRowContext(ctx, `SELECT m.job_id FROM job_merges m JOIN jobs j ON j.id = m.job_id
		WHERE m.into_id = ? AND trim(j.description_text) <> '' ORDER BY m.job_id LIMIT 1`, kept).Scan(&other)
	if err == sql.ErrNoRows {
		return nil
	}
	if err != nil {
		return err
	}
	return moveText(ctx, tx, other, kept)
}

// indexText brings the text in the search index up to date.
func indexText(ctx context.Context, tx *sql.Tx, id int64) error {
	_, err := tx.ExecContext(ctx, `UPDATE jobs_fts SET description_text = vardiya_fold(j.description_text) FROM jobs j WHERE j.id = jobs_fts.rowid AND jobs_fts.rowid = ?`, id)
	return err
}
