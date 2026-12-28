package store

import (
	"context"
	"database/sql"
	"regexp"
	"slices"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/textnorm"
)

const (
	defaultPageSize = 100
	maxPageSize     = 500
)

// facet dimensions; buildWhere can skip one to compute that facet's counts
// as "what would I get if I changed only this facet".
const (
	dimNone      = ""
	dimTypes     = "types"
	dimRemote    = "remote"
	dimCities    = "cities"
	dimCountries = "countries"
	dimCompanies = "companies"
	dimSources   = "sources"
	dimStates    = "states"
	dimRoles     = "roles"
)

// ftsQuery turns free user text into a safe FTS5 MATCH expression: every
// word is folded, quoted (so FTS operators in user input are inert) and
// prefix-matched; words are ANDed. Short parts of one word ("H&M", "Ar-Ge",
// "e-ticaret") are a phrase: apart they would match nearly every posting. Returns "" when
// there is nothing to match.
func ftsQuery(q string) string {
	var parts []string
	fields := strings.Fields(q)
	for n, w := range fields {
		words := strings.Fields(textnorm.Key(w))
		if strings.ContainsAny(w, "&-.") && slices.ContainsFunc(words, func(s string) bool { return utf8.RuneCountInString(s) <= 2 }) {
			words = []string{strings.Join(words, " ")}
		}
		for i, k := range words {
			// "E sınıfı", "İK uzmanı": as a prefix a short word is in every
			// posting. The last one may still be being typed.
			last := n == len(fields)-1 && i == len(words)-1
			if tail := k[strings.LastIndex(k, " ")+1:]; !last && utf8.RuneCountInString(tail) <= 2 {
				parts = append(parts, `"`+k+`"`)
				continue
			}
			parts = append(parts, `"`+k+`"*`)
		}
	}
	return strings.Join(parts, " ")
}

// reInitials finds "H & M": two single letters around a spaced "&".
var reInitials = regexp.MustCompile(`(^|\s)(\pL)\s+&\s+(\pL)(\s|$)`)

// splitSigned takes the words that end in "+" or "#" ("C++", "C#") out of a
// query. The full-text index drops these signs, so they are matched as text.
func splitSigned(q string) (words string, signed []string) {
	q = reInitials.ReplaceAllString(q, "$1$2&$3$4")
	var rest, signs []string
	for _, w := range strings.FieldsFunc(textnorm.Fold(q), func(r rune) bool { return unicode.IsSpace(r) || strings.ContainsRune("/,;|", r) }) {
		if !strings.ContainsFunc(w, func(r rune) bool { return unicode.IsLetter(r) || unicode.IsDigit(r) }) {
			signs = append(signs, w)
			continue
		}
		if w = strings.Trim(w, `,;"'()`); strings.HasSuffix(w, "+") || strings.HasSuffix(w, "#") {
			signed = append(signed, w)
		} else {
			rest = append(rest, w)
		}
	}
	if len(rest)+len(signed) == 0 {
		signed = signs // nothing but signs: match them, not everything
	}
	return strings.Join(rest, " "), signed
}

// PlaceRemote is the JobFilter.Places token for remote postings.
const PlaceRemote = "remote"

// PlaceUnknown is the JobFilter.Places token for postings that name no city
// (or the whole country), which match.checkLocation does not exclude either.
const PlaceUnknown = "unknown"

// unknownIn starts a PlaceUnknown token for one country ("unknown:DE").
const unknownIn = PlaceUnknown + ":"

// inCountry starts the token of a wanted place that is a whole country ("country:DE").
const inCountry = "country:"

// placeText is all a posting says of its cities; one the user corrected stands alone.
const placeText = `CASE WHEN j.field_src LIKE '%"city":"` + SrcUser + `"%' THEN j.city ELSE j.city || ' ' || j.location_text END`

// notRemote is a posting for who does not work remotely, as in match.checkLocation:
// "İstanbul / Remote" is one, unless the user set the field.
const notRemote = `(j.remote <> 'remote' OR vardiya_townorremote(j.location_text) = '1' AND j.field_src NOT LIKE '%"city":"` + SrcUser + `"%' AND j.field_src NOT LIKE '%"remote":"` + SrcUser + `"%')`

// inPart starts the token of one that is a part of a country ("part:scotland").
const inPart = "part:"

// remoteOpenSQL is the clause for "remote postings open to the home
// country": no country, the home country, or a location text naming a region
// wider than one foreign country or phrased by time zone rather than a
// country. It mirrors match.remoteRestrictedAbroad; both sides derive their
// terms from model (RemoteOpenTerms, RemoteTimezoneTerms), so the two
// cannot drift apart.
func remoteOpenSQL(home string, args *[]any) string {
	return "(j.remote = 'remote' AND " + openSQL(home, args) + ")"
}

// openSQL is that clause for any posting.
func openSQL(home string, args *[]any) string {
	home = model.HomeCountryOr(home)
	ors := []string{"j.country IN ('', ?)"}
	*args = append(*args, home)
	// Whole words: "us" is also inside "Austria", "india" inside "Indiana".
	termClause := func(t string) {
		ors = append(ors, "(j.location_text LIKE ? AND ' ' || vardiya_key(j.location_text) || ' ' LIKE ?)")
		*args = append(*args, "%"+t+"%", "% "+t+" %")
	}
	for _, t := range model.RemoteOpenTerms(home) {
		termClause(t)
	}
	// Time-zone wording ("UTC+0 to +3") reads as open beyond one country,
	// the same rule match.remoteRestrictedAbroad applies with these words;
	// the list is model's, so the two sides cannot drift.
	for _, t := range model.RemoteTimezoneTerms() {
		termClause(t)
	}
	// LIKE folds ASCII case only; add the Turkish written forms for TR.
	if home == "TR" {
		for _, t := range []string{"türkiye", "İstanbul"} {
			ors = append(ors, "j.location_text LIKE ?")
			*args = append(*args, "%"+t+"%")
		}
	}
	return "(" + strings.Join(ors, " OR ") + ")"
}

// seniorityLevels are the job seniority values the Levels chips and the
// Seniority filter accept (contract.SeniorityLevels).
var seniorityLevels = func() map[string]bool {
	m := make(map[string]bool, len(contract.SeniorityLevels))
	for _, l := range contract.SeniorityLevels {
		m[l] = true
	}
	return m
}()

func uniqueStrings(vals ...string) []string {
	seen := map[string]bool{}
	var out []string
	for _, v := range vals {
		if v != "" && !seen[v] {
			seen[v] = true
			out = append(out, v)
		}
	}
	return out
}

func inClause(col string, vals []string, where *[]string, args *[]any) {
	if len(vals) == 0 {
		return
	}
	ph := make([]string, len(vals))
	for i, v := range vals {
		ph[i] = "?"
		*args = append(*args, v)
	}
	*where = append(*where, col+" IN ("+strings.Join(ph, ",")+")")
}

func toStrings[T ~string](in []T) []string {
	out := make([]string, len(in))
	for i, v := range in {
		out[i] = string(v)
	}
	return out
}

// withHome fills the filter's home country from the profile, so that every
// list and count of the same filter agrees, and the other names of its places.
func (s *Store) withHome(f model.JobFilter) model.JobFilter {
	if f.HomeCountry == "" && s.HomeCountry != nil {
		f.HomeCountry = s.HomeCountry()
	}
	if len(f.Places) > 0 {
		var places, countries []string
		for _, p := range f.Places {
			if p == PlaceRemote || p == PlaceUnknown {
				places = append(places, p)
				continue
			}
			places = append(places, textnorm.Key(p))
			places = append(places, contract.PlaceKeys(p, f.HomeCountry)...)
			if cc := contract.WholeCountry(p, f.HomeCountry); cc != "" {
				places = append(places, inCountry+cc)
			}
			for _, part := range contract.PartsOf(p) {
				places = append(places, inPart+part)
			}
			countries = append(countries, unknownIn+contract.PlaceCountry(p, f.HomeCountry))
		}
		// Without a city, a country none of the places is in excludes a posting.
		if i := slices.Index(places, PlaceUnknown); i >= 0 && len(countries) > 0 && !slices.Contains(countries, unknownIn) {
			places = append(slices.Delete(places, i, i+1), countries...)
		}
		f.Places = uniqueStrings(places...)
	}
	return f
}

// buildWhere renders the filter as a WHERE clause (without the keyword) over
// the jobs table aliased as j. skip names a dimension to leave out.
func buildWhere(f model.JobFilter, skip string) (string, []any) {
	var where []string
	var args []any
	if skip != dimTypes {
		inClause("j.employment_type", toStrings(f.Types), &where, &args)
	}
	if skip != dimRemote {
		inClause("j.remote", toStrings(f.Remote), &where, &args)
	}
	if skip != dimCities {
		inClause("j.city", f.Cities, &where, &args)
	}
	if skip != dimCountries {
		inClause("j.country", f.Countries, &where, &args)
	}
	if skip != dimCompanies {
		// A saved view from before EmployerSlug may hold the slug of a platform
		// or of a board ("u-acme") that is not the key of an employer.
		var by []string
		inClause(employerExpr, f.Companies, &by, &args)
		inClause("(vardiya_feed(j.source) = '1' OR j.company_slug NOT IN (SELECT vardiya_employer(company) FROM jobs)) AND j.company_slug", f.Companies, &by, &args)
		if len(by) > 0 {
			where = append(where, "("+strings.Join(by, " OR ")+")")
		}
	}
	if skip != dimSources {
		inClause("j.source", toStrings(f.Sources), &where, &args)
	}
	if skip != dimStates {
		if len(f.States) == 0 {
			where = append(where, "j.user_state <> 'hidden'")
		} else {
			inClause("j.user_state", toStrings(f.States), &where, &args)
		}
	}
	if skip != dimRoles {
		// Legacy values ("business") are expanded by the calling layer before
		// the filter reaches the store (services expands them at every entry
		// point; stored views are rewritten at startup), so the store matches
		// the categories as given (FAZ 6C).
		inClause("j.role_category", f.RoleCategories, &where, &args)
	}
	// Rows the user merged into another job are shown through that job.
	where = append(where, "j.id NOT IN (SELECT job_id FROM job_merges)")
	if f.HideSuspicious {
		where = append(where, "j.id NOT IN (SELECT job_id FROM job_flags WHERE code = 'suspicious')")
	}
	if f.HideStale {
		where = append(where, "j.id NOT IN (SELECT job_id FROM job_flags WHERE code = 'stale')")
	}
	if f.HideClosed {
		where = append(where, "j.closed = 0")
	}
	if len(f.Levels) > 0 {
		var ors []string
		for _, l := range f.Levels {
			switch l {
			case "internship", "new_grad":
				ors = append(ors, "j.employment_type = ?")
				args = append(args, l)
			case "junior":
				ors = append(ors, "j.seniority IN ('junior','intern')")
			default:
				if seniorityLevels[l] {
					ors = append(ors, "j.seniority = ?")
					args = append(args, l)
				}
			}
		}
		if len(ors) > 0 {
			where = append(where, "("+strings.Join(ors, " OR ")+")")
		}
	}
	if len(f.Places) > 0 {
		var ors, names []string
		for _, p := range f.Places {
			if p == PlaceRemote {
				ors = append(ors, remoteOpenSQL(f.HomeCountry, &args))
				continue
			}
			if cc, ok := strings.CutPrefix(p, inCountry); ok {
				c := "j.country = ?"
				if !slices.Contains(f.Places, PlaceRemote) {
					c = "(j.country = ? AND " + notRemote + ")"
				}
				ors = append(ors, c)
				args = append(args, cc)
				continue
			}
			if part, ok := strings.CutPrefix(p, inPart); ok { // as contract.InPart
				cc, in, out := contract.PartCities(part)
				c := "(j.city <> '' AND (j.country IN ('', ?) AND vardiya_names(j.city, ?) OR j.country = ? AND (NOT vardiya_names(j.city, ?) OR vardiya_names(" + placeText + ", ?))))"
				if !slices.Contains(f.Places, PlaceRemote) {
					c = "(" + notRemote + " AND " + c + ")"
				}
				ors = append(ors, c)
				args = append(args, cc, strings.Join(in, "|"), cc, strings.Join(out, "|"), strings.Join(in, "|"))
				continue
			}
			if cc, one := strings.CutPrefix(p, unknownIn); one || p == PlaceUnknown {
				open := "1"
				if one {
					open = openSQL(cc, &args)
				}
				var all []string
				inClause("vardiya_key(j.city)", model.Nationwide, &all, &args)
				args = append(args, model.HomeCountryOr(f.HomeCountry))
				ors = append(ors, "("+notRemote+" AND (j.city = '' AND "+open+" OR "+all[0]+" AND j.country IN ('', ?)))")
				continue
			}
			names = append(names, textnorm.Key(p))
		}
		if len(names) > 0 {
			// Folded whole words, as in match.checkLocation: "Istanbul" finds
			// "İstanbul" and "Van" does not find "Vancouver". A city the user
			// corrected counts instead of the posting's own text.
			ors = append(ors, "vardiya_names("+placeText+", ?)")
			args = append(args, strings.Join(names, "|"))
		}
		where = append(where, "("+strings.Join(ors, " OR ")+")")
	}
	if f.HideSenior {
		where = append(where, "j.seniority NOT IN ('senior','lead','manager','director','staff','principal')")
	}
	if len(f.Seniority) > 0 {
		ph := []string{"''"}
		for _, l := range f.Seniority {
			if seniorityLevels[l] {
				ph = append(ph, "?")
				args = append(args, l)
			}
		}
		where = append(where, "j.seniority IN ("+strings.Join(ph, ",")+")")
	}
	if f.MinScore > 0 {
		where = append(where, minScoreWhere)
		args = append(args, f.MinScore, f.MinScore)
	}
	if f.HideFilteredOut {
		where = append(where, "j.match_status <> 'filtered_out'")
	}
	words, signed := splitSigned(f.Query)
	for _, w := range signed {
		// jobs_fts holds the folded text. Its index leaves only the postings with
		// the word itself to be read; folding every description takes seconds.
		word := ""
		if k := textnorm.Key(w); k != "" {
			word = "jobs_fts MATCH ? AND "
			args = append(args, `"`+k+`"`)
		}
		where = append(where, "j.id IN (SELECT rowid FROM jobs_fts WHERE "+word+"(instr(title, ?) > 0 OR instr(company, ?) > 0 OR instr(description_text, ?) > 0))")
		args = append(args, w, w, w)
	}
	if q := ftsQuery(words); q != "" {
		where = append(where, "j.id IN (SELECT rowid FROM jobs_fts WHERE jobs_fts MATCH ?)")
		args = append(args, q)
	}
	if len(where) == 0 {
		return "1=1", nil
	}
	return strings.Join(where, " AND "), args
}

// cityByUser: the user corrected the city, which then stands for the posting's text.
const cityByUser = `(j.city <> '' AND j.field_src LIKE '%"city":"` + SrcUser + `"%')`

// minScoreWhere keeps the jobs with a lowest score, given twice.
const minScoreWhere = `(j.match_status = 'ranked' AND j.match_score >= ? OR ` + localFitExpr + ` >= ?)`

// localFitExpr is the approximate fit of a job no provider scored, else 0.
const localFitExpr = `(CASE WHEN j.match_status = 'prefiltered' AND json_valid(j.match_reasons) THEN COALESCE(json_extract(j.match_reasons, '$.local'), 0) ELSE 0 END)`

func orderBy(sort string) string {
	if sort == "first_seen" {
		return "j.first_seen_at DESC, j.id DESC"
	}
	if sort == "match" {
		// Ranked (LLM score) first, then prefiltered (approximate fit), then
		// unmatched, then filtered out; newest as the tie-breaker.
		return `CASE j.match_status WHEN 'ranked' THEN 0 WHEN 'prefiltered' THEN 1 WHEN '' THEN 2 ELSE 3 END,
			CASE j.match_status WHEN 'ranked' THEN COALESCE(j.match_score, 0) WHEN 'prefiltered' THEN ` + localFitExpr + ` + j.match_pre ELSE 0 END DESC,
			COALESCE(NULLIF(j.posted_at, ''), j.first_seen_at) DESC, j.id DESC`
	}
	return "COALESCE(NULLIF(j.posted_at, ''), j.first_seen_at) DESC, j.id DESC"
}

// ListJobs returns one page of jobs matching f, the total, and facet counts.
func (s *Store) ListJobs(ctx context.Context, f model.JobFilter, p model.Page) (model.JobList, error) {
	out := model.JobList{Items: []model.JobSummary{}}
	if p.Limit <= 0 {
		p.Limit = defaultPageSize
	}
	if p.Limit > maxPageSize {
		p.Limit = maxPageSize
	}
	if p.Offset < 0 {
		p.Offset = 0
	}
	f = s.withHome(f)
	where, args := buildWhere(f, dimNone)
	// The total, the item page and the facets are one logical read; run them
	// all in a single short transaction so a concurrent commit cannot tear
	// them apart. Nothing else may touch the database while it is open: the
	// pool has only one connection.
	tx, err := s.db.BeginTx(ctx, nil)
	if err != nil {
		return out, err
	}
	defer tx.Rollback()
	if err := tx.QueryRowContext(ctx, `SELECT COUNT(*) FROM jobs j WHERE `+where, args...).Scan(&out.Total); err != nil {
		return out, err
	}
	rows, err := tx.QueryContext(ctx, `SELECT j.id, j.title, j.company, j.company_slug, j.source,
		CASE WHEN `+cityByUser+` THEN '' ELSE j.location_text END,
		j.city, j.country, j.remote, j.employment_type, j.posted_at, j.first_seen_at, j.closed, j.user_state,
		j.role_category, j.extraction_status, j.deadline_at,
		j.match_status, COALESCE(j.match_score, 0), j.match_pre, `+localFitExpr+`, `+staleExpr+`,
		COALESCE((SELECT GROUP_CONCAT(code) FROM job_flags WHERE job_id = j.id), '')
		FROM jobs j WHERE `+where+` ORDER BY `+orderBy(f.Sort)+` LIMIT ? OFFSET ?`,
		append(args, p.Limit, p.Offset)...)
	if err != nil {
		return out, err
	}
	for rows.Next() {
		var js model.JobSummary
		var src, remote, et, state string
		var closed, stale int
		var flags string
		if err := rows.Scan(&js.ID, &js.Title, &js.Company, &js.CompanySlug, &src, &js.LocationText,
			&js.City, &js.Country, &remote, &et, &js.PostedAt, &js.FirstSeenAt, &closed, &state,
			&js.RoleCategory, &js.ExtractionStatus, &js.DeadlineAt,
			&js.MatchStatus, &js.MatchScore, &js.MatchPre, &js.MatchLocal, &stale, &flags); err != nil {
			rows.Close()
			return out, err
		}
		js.Source, js.Remote, js.EmploymentType, js.UserState, js.Closed = model.ATS(src), model.Remote(remote), model.EmploymentType(et), model.UserState(state), closed == 1
		js.MatchStale = stale == 1
		js.Flags = []string{}
		if flags != "" {
			js.Flags = strings.Split(flags, ",")
		}
		out.Items = append(out.Items, js)
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return out, err
	}

	facet := func(dim, col, labelCol string) ([]model.FacetCount, error) {
		w, a := buildWhere(f, dim)
		// "+" keeps SQLite off the one-column indexes, which would read every row.
		q := `SELECT ` + col + `, ` + labelCol + `, COUNT(*) FROM jobs j WHERE ` + w + ` AND ` + col + ` <> '' GROUP BY +` + col + ` ORDER BY COUNT(*) DESC, ` + labelCol + ` COLLATE NOCASE`
		rows, err := tx.QueryContext(ctx, q, a...)
		if err != nil {
			return nil, err
		}
		defer rows.Close()
		res := []model.FacetCount{}
		for rows.Next() {
			var fc model.FacetCount
			if err := rows.Scan(&fc.Value, &fc.Label, &fc.Count); err != nil {
				return nil, err
			}
			res = append(res, fc)
		}
		return res, rows.Err()
	}
	if out.Facets.Types, err = facet(dimTypes, "j.employment_type", "j.employment_type"); err != nil {
		return out, err
	}
	if out.Facets.Remote, err = facet(dimRemote, "j.remote", "j.remote"); err != nil {
		return out, err
	}
	if out.Facets.Cities, err = facet(dimCities, "j.city", "j.city"); err != nil {
		return out, err
	}
	if out.Facets.Countries, err = facet(dimCountries, "j.country", "j.country"); err != nil {
		return out, err
	}
	// MAX(company) picks a display name for the employer.
	if out.Facets.Companies, err = facet(dimCompanies, employerExpr, "MAX(j.company)"); err != nil {
		return out, err
	}
	if out.Facets.Companies, err = withTicked(ctx, tx, out.Facets.Companies, f.Companies); err != nil {
		return out, err
	}
	if out.Facets.Sources, err = facet(dimSources, "j.source", "j.source"); err != nil {
		return out, err
	}
	if out.Facets.States, err = facet(dimStates, "j.user_state", "j.user_state"); err != nil {
		return out, err
	}
	if out.Facets.Roles, err = facet(dimRoles, "j.role_category", "j.role_category"); err != nil {
		return out, err
	}
	if err := tx.Commit(); err != nil {
		return out, err
	}
	return out, nil
}

// withTicked adds the ticked employers that the other filters leave no job: the
// list shows them, and only the database knows their names.
func withTicked(ctx context.Context, tx *sql.Tx, list []model.FacetCount, ticked []string) ([]model.FacetCount, error) {
	var missing []string
	for _, c := range ticked {
		if !slices.ContainsFunc(list, func(f model.FacetCount) bool { return f.Value == c }) {
			missing = append(missing, c)
		}
	}
	if len(missing) == 0 {
		return list, nil
	}
	var where []string
	var args []any
	inClause(employerExpr, missing, &where, &args)
	rows, err := tx.QueryContext(ctx, `SELECT `+employerExpr+`, MAX(j.company) FROM jobs j WHERE `+where[0]+` GROUP BY 1`, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var fc model.FacetCount
		if err := rows.Scan(&fc.Value, &fc.Label); err != nil {
			return nil, err
		}
		list = append(list, fc)
	}
	return list, rows.Err()
}
