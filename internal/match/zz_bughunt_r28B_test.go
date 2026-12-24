package match

import (
	"context"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/store"
)

var r28bNow = time.Date(2026, 12, 23, 9, 0, 0, 0, time.UTC)

func r28bCheck(t *testing.T, p *profile.Profile, j model.Job, filter string, want verdict, label string) {
	t.Helper()
	got := pass
	r := HardFilters(p, j, r28bNow)
	for _, f := range r.Unknown {
		if f.Filter == filter {
			got = unknown
		}
	}
	for _, f := range r.Failed {
		if f.Filter == filter {
			got = fail
		}
	}
	if (got == fail) != (want == fail) {
		t.Errorf("%s: %s verdict %v, want %v (%+v)", label, filter, got, want, r.Failed)
	}
}

// A hotel asks for one of three languages; a comma separates the first two.
// The posting may also say that a language is only an advantage.
func TestBughuntR28BLanguageLists(t *testing.T) {
	langs := func(kv ...string) *profile.Profile {
		p := &profile.Profile{}
		for i := 0; i < len(kv); i += 2 {
			p.Languages = append(p.Languages, profile.Language{Language: kv[i], Level: kv[i+1]})
		}
		return p
	}
	en, de, ru := langs("İngilizce", "B2"), langs("Almanca", "B2"), langs("Rusça", "C1")
	for _, c := range []struct {
		p    *profile.Profile
		req  string
		want verdict
	}{
		{en, "İngilizce, Almanca veya Rusça", pass},
		{de, "İngilizce, Almanca veya Rusça", pass},
		{ru, "İngilizce, Almanca veya Rusça", pass},
		{en, "English, German or Russian", pass},
		{de, "İngilizce, Almanca, Rusça dillerinden en az biri", pass},
		{en, "At least one of: German, English, French", pass},
		{en, "Almanca, Fransızca veya Rusça", fail},
		{en, "İngilizce, Almanca", fail}, // both
		{en, "Almanca, İngilizce", fail},
		{de, "İngilizce, iyi derecede", fail},
		{en, "İngilizce, iyi derecede", pass},
		{en, "Almanca (tercihen)", pass},
		{en, "Rusça bilmesi tercih sebebidir", pass},
		{en, "Arapça avantajdır", pass},
		{en, "German is a plus", pass},
		{en, "French (preferred)", pass},
		{en, "Almanca (iyi)", fail},
		{en, "İngilizce (iyi), tercihen C2", pass},
		{langs("İngilizce", "B1"), "B2/C1 İngilizce", pass},
		{langs("İngilizce", "B1"), "İngilizce (B2/C1)", pass},
		{langs("İngilizce", "A2"), "B2/C1 İngilizce", fail},
		{langs("İngilizce", "B1"), "C1 İngilizce", fail},
		{langs("English/İngilizce", "B2"), "İngilizce (iyi)", pass},
		{langs("Almanca, İngilizce", ""), "İngilizce (iyi)", pass},
	} {
		r28bCheck(t, c.p, model.Job{Requirements: model.Requirements{Languages: []string{c.req}}}, FilterLanguage, c.want, c.p.Languages[0].Language+" | "+c.req)
	}
}

// In a country whose language the user does not list, that language is most
// likely their own.
func TestBughuntR28BOwnLanguageOfHomeCountry(t *testing.T) {
	gb := &profile.Profile{Languages: []profile.Language{{Language: "French", Level: "B1"}}}
	gb.Basics.Country = "GB"
	r28bCheck(t, gb, model.Job{Requirements: model.Requirements{Languages: []string{"English (fluent)"}}}, FilterLanguage, pass, "GB, only French listed")
	r28bCheck(t, gb, model.Job{Requirements: model.Requirements{Languages: []string{"German (fluent)"}}}, FilterLanguage, fail, "GB, German asked")
	// Somebody who lists a native language has listed what they speak.
	de := &profile.Profile{Languages: []profile.Language{{Language: "Arabic", Level: "native"}, {Language: "English", Level: "B2"}}}
	de.Basics.Country = "DE"
	r28bCheck(t, de, model.Job{Requirements: model.Requirements{Languages: []string{"Deutsch C1", "German (C1)"}}}, FilterLanguage, fail, "DE, Arabic native")
}

func r28bStudent(degree, start, end string, class int) *profile.Profile {
	return &profile.Profile{Education: []profile.Education{{School: "Örnek", Degree: degree, Start: start, End: end, ClassYear: class}}}
}

func TestBughuntR28BClassYears(t *testing.T) {
	msc := r28bStudent("Yüksek lisans", "2026-09", "2028-06", 0)
	y2 := r28bStudent("Lisans", "2025-09", "2029-06", 0)
	y3 := r28bStudent("Lisans", "2024-09", "2028-06", 0)
	y4 := r28bStudent("Lisans", "2023-09", "2027-06", 0)
	lise := r28bStudent("Lise", "2023-09", "2027-06", 0)
	for _, c := range []struct {
		name string
		p    *profile.Profile
		req  string
		want verdict
	}{
		{"msc", msc, "3-4. sınıf veya yüksek lisans", pass},
		{"msc", msc, "3. sınıf ve üzeri", pass},
		{"msc", msc, "3-4. sınıf", fail},
		{"y3", y3, "3-4. sınıf veya yüksek lisans", pass},
		{"y2", y2, "3-4. sınıf veya yüksek lisans", fail},
		{"y3", y3, "lisans veya yüksek lisans", pass},
		{"y3", y3, "Bachelor's or Master's students", pass},
		{"y3", y3, "yüksek lisans", fail},
		{"y3", y3, "yüksek lisans veya doktora", fail},
		{"y3", y3, "son 2 sınıf", pass},
		{"y4", y4, "son iki sınıf öğrencileri", pass},
		{"y2", y2, "son 2 sınıf", fail},
		{"y3", y3, "2. sınıfı tamamlamış", pass},
		{"y2", y2, "2. sınıfını bitirmiş olmak", pass},
		{"y2", y2, "3. sınıfı tamamlamış", fail},
		{"lise", lise, "meslek lisesi 12. sınıf", pass},
		{"lise", lise, "11. ve 12. sınıf", pass},
		{"y4", y4, "2-3. sınıf", fail},
	} {
		r28bCheck(t, c.p, model.Job{Requirements: model.Requirements{ClassYears: c.req}}, FilterClassYear, c.want, c.name+" | "+c.req)
	}
}

func TestBughuntR28BGraduation(t *testing.T) {
	// Graduated in 2026, now in a master's programme until 2028.
	p := r28bStudent("Yüksek lisans", "2026-09", "2028-06", 0)
	p.Education = append(p.Education, profile.Education{School: "Örnek", Degree: "Lisans", Start: "2022-09", End: "2026-06"},
		profile.Education{School: "Örnek Lisesi", Degree: "Lise", Start: "2018-09", End: "2022-06"})
	grad := r28bStudent("Lisans", "2021-09", "2025-06", 0)
	for _, c := range []struct {
		name string
		p    *profile.Profile
		req  string
		want verdict
	}{
		{"msc", p, "2025-2026 mezunları", pass},
		{"msc", p, "2028 mezunu", pass},
		{"msc", p, "2022 mezunu", fail},
		{"msc", p, "2027 mezunu", fail},
		{"grad 2025", grad, "Haziran 2026 itibarıyla mezun olmak", pass},
		{"grad 2025", grad, "2026 itibariyle mezun", pass},
		{"grad 2025", grad, "2026'dan itibaren", fail},
		{"y2028", r28bStudent("Lisans", "2024-09", "2028-06", 0), "Haziran 2026 itibarıyla mezun olmak", fail},
	} {
		r28bCheck(t, c.p, model.Job{Requirements: model.Requirements{GraduationWindow: c.req}}, FilterGraduation, c.want, c.name+" | "+c.req)
	}
}

func TestBughuntR28BPlaces(t *testing.T) {
	city := func(cc string, cities ...string) *profile.Profile {
		p := &profile.Profile{}
		p.Basics.Country, p.Preferences.Cities, p.Preferences.RemoteOK = cc, cities, true
		return p
	}
	for _, c := range []struct {
		name string
		p    *profile.Profile
		j    model.Job
		want verdict
	}{
		{"nationwide", city("TR", "İstanbul"), model.Job{City: "Türkiye Geneli", Country: "TR"}, pass},
		{"all Turkey", city("TR", "İstanbul"), model.Job{City: "Tüm Türkiye", Country: "TR"}, pass},
		{"Köln", city("DE", "Köln"), model.Job{City: "Cologne", Country: "DE", LocationText: "Cologne, Germany"}, pass},
		{"München", city("DE", "München"), model.Job{City: "Munich", Country: "DE", LocationText: "Munich"}, pass},
		{"Londra", city("TR", "Londra"), model.Job{City: "London", Country: "GB", LocationText: "London"}, pass},
		{"Köln/Berlin", city("DE", "Köln"), model.Job{City: "Berlin", Country: "DE", LocationText: "Berlin"}, fail},
		{"DACH, AT", city("AT", "Wien"), model.Job{Remote: model.RemoteRemote, Country: "DE", LocationText: "Remote - Germany, Austria, Switzerland"}, pass},
		{"US+UK, GB", city("GB", "Leeds"), model.Job{Remote: model.RemoteRemote, Country: "US", LocationText: "Remote - US, UK"}, pass},
		{"CA+US, US", city("US", "Boston"), model.Job{Remote: model.RemoteRemote, Country: "CA", LocationText: "Remote (Canada, US)"}, pass},
		{"CA+US, CA", city("CA", "Toronto"), model.Job{Remote: model.RemoteRemote, Country: "US", LocationText: "Remote (US, Canada)"}, pass},
		{"US, AT", city("AT", "Wien"), model.Job{Remote: model.RemoteRemote, Country: "US", LocationText: "Remote - United States"}, fail},
		{"AU, US", city("US", "Boston"), model.Job{Remote: model.RemoteRemote, Country: "AU", LocationText: "Remote - Australia"}, fail},
	} {
		r28bCheck(t, c.p, c.j, FilterLocation, c.want, c.name)
	}
}

// "Score anyway" on a filtered job stays after the next ordinary run, also
// when a field of the job was corrected by hand.
func TestBughuntR28BForcedScoreStays(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	id := e.ids[0]
	if err := e.st.SetUserField(ctx, id, "city", "Ankara"); err != nil {
		t.Fatal(err)
	}
	if _, err := e.eng.Execute(ctx, RunRequest{IDs: []int64{id}, Selected: true}); err != nil {
		t.Fatal(err)
	}
	if s := e.job(t, 0).MatchStatus; s != model.MatchRanked {
		t.Fatalf("setup: %s", s)
	}
	if _, err := e.eng.Execute(ctx, RunRequest{IDs: e.ids[:3]}); err != nil {
		t.Fatal(err)
	}
	if s := e.job(t, 0).MatchStatus; s != model.MatchRanked {
		t.Errorf("the score the user asked for was replaced by %q", s)
	}
}

// A job scored first and read by the AI later: what the reading found must
// reach the hard filters.
func TestBughuntR28BLaterExtractionReachesFilters(t *testing.T) {
	ctx := context.Background()
	e := newEnv(t)
	id := e.ids[0]
	if _, err := e.eng.Execute(ctx, RunRequest{IDs: []int64{id}}); err != nil {
		t.Fatal(err)
	}
	rows, err := e.st.MatchRows(ctx, []int64{id})
	if err != nil || rows[0].Status != model.MatchRanked {
		t.Fatalf("setup: %v %+v", err, rows)
	}
	j := rows[0].Job
	at := model.FormatTime(now.Add(time.Hour))
	if err := e.st.ApplyExtraction(ctx, id, store.Patch{SkillsRequired: j.SkillsRequired, SkillsNice: j.SkillsNice, Summary: "Özet",
		Requirements: model.Requirements{Languages: []string{"Almanca (C1)"}, Other: j.Requirements.Other}}, at); err != nil {
		t.Fatal(err)
	}
	if _, err := e.eng.Execute(ctx, RunRequest{IDs: []int64{id}}); err != nil {
		t.Fatal(err)
	}
	if s := e.job(t, 0).MatchStatus; s != model.MatchFilteredOut {
		t.Errorf("status %q although the posting asks for German", s)
	}
}
