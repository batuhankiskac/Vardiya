package services

import (
	"context"
	"fmt"
	"math/rand"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/autopilot"
	"github.com/batuhankiskac/vardiya/internal/collect"
	"github.com/batuhankiskac/vardiya/internal/contract"
	"github.com/batuhankiskac/vardiya/internal/match"
	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
	"github.com/batuhankiskac/vardiya/internal/sources"
	"github.com/batuhankiskac/vardiya/internal/store"
)

// The model: people and postings with a known truth for each requirement.
type r38BJobKind struct {
	cat    string
	titles [2][]string // Turkish, English
	text   [2]string
	skills [2]string
}

var r38BKinds = map[string]r38BJobKind{
	"nurse": {"healthcare", [2][]string{{"Hemşire", "Yoğun Bakım Hemşiresi", "Klinik Hemşiresi"}, {"Nurse", "Registered Nurse", "Staff Nurse"}},
		[2]string{"Hastanemizde hasta bakımı yapacak, ilaç uygulayacak hemşire arıyoruz. Vardiyalı çalışma.", "We are looking for a nurse to care for patients and give medication on our ward. Shift work."}, [2]string{"Hasta bakımı", "Patient care"}},
	"driver": {"manufacturing-trades", [2][]string{{"Şoför", "Kamyon Şoförü", "Servis Şoförü"}, {"Driver", "Truck Driver", "Delivery Driver"}},
		[2]string{"Şehir içi teslimat yapacak, E sınıfı ehliyetli ve SRC belgeli şoför aranıyor.", "Driver wanted for deliveries in the city. A valid truck licence is required."}, [2]string{"E sınıfı ehliyet", "Truck licence"}},
	"cook": {"hospitality-retail", [2][]string{{"Aşçı", "Aşçı Yardımcısı", "Mutfak Personeli"}, {"Cook", "Line Cook", "Kitchen Staff"}},
		[2]string{"Otel mutfağımızda sıcak yemek hazırlayacak aşçı arıyoruz.", "Our hotel kitchen needs a cook to prepare hot meals."}, [2]string{"Yemek hazırlama", "Food preparation"}},
	"teacher": {"education", [2][]string{{"İngilizce Öğretmeni", "Matematik Öğretmeni", "Öğretmen"}, {"English Teacher", "Math Teacher", "Teacher"}},
		[2]string{"Okulumuzda ders anlatacak, sınıf yönetimi güçlü öğretmen arıyoruz.", "Our school needs a teacher with good classroom management to teach lessons."}, [2]string{"Sınıf yönetimi", "Classroom management"}},
	"engineer": {"engineering", [2][]string{{"Makine Mühendisi", "İnşaat Mühendisi", "Endüstri Mühendisi"}, {"Mechanical Engineer", "Civil Engineer", "Industrial Engineer"}},
		[2]string{"Tasarım ve üretim süreçlerinde görev alacak, AutoCAD bilen mühendis arıyoruz.", "We need an engineer for design and production who knows AutoCAD."}, [2]string{"AutoCAD", "AutoCAD"}},
	"accountant": {"finance-accounting", [2][]string{{"Muhasebe Uzmanı", "Muhasebe Elemanı", "Ön Muhasebe Personeli"}, {"Accountant", "Accounting Clerk", "Staff Accountant"}},
		[2]string{"Fatura ve bordro işlemlerini yapacak muhasebe çalışanı arıyoruz.", "We need an accountant for invoices and payroll."}, [2]string{"Fatura", "Invoices"}},
}

var r38BKindNames = []string{"nurse", "driver", "cook", "teacher", "engineer", "accountant"}

type r38BPlace struct {
	loc, city, country string // as a board sends it
	in                 []string
	cc, remote         string // remote: "" | hybrid | world | europe | a country
}

var r38BPlaces = []r38BPlace{
	{"İstanbul", "", "", []string{"istanbul"}, "TR", ""}, {"Istanbul, Turkey", "", "", []string{"istanbul"}, "TR", ""},
	{"İstanbul(Asya)", "", "", []string{"istanbul"}, "TR", ""}, {"Kadıköy, İstanbul, Türkiye", "", "", []string{"istanbul"}, "TR", ""},
	{"İstanbul / Ankara", "", "", []string{"istanbul", "ankara"}, "TR", ""}, {"İzmir, Türkiye (Hibrit)", "", "", []string{"izmir"}, "TR", "hybrid"},
	{"Muğla, Türkiye", "Muğla", "Türkiye", []string{"mugla"}, "TR", ""}, {"Gebze, Kocaeli", "", "", []string{"kocaeli"}, "TR", ""},
	{"Türkiye", "", "", nil, "TR", ""}, {"Stuttgart, Germany", "", "", nil, "DE", ""}, {"", "", "", nil, "", ""},
	{"Remote", "", "", nil, "", "world"}, {"Uzaktan", "", "", nil, "", "world"}, {"Remote - Europe", "", "", nil, "", "europe"},
	{"Remote - Turkey", "", "", nil, "TR", "TR"}, {"İstanbul (Uzaktan)", "", "", []string{"istanbul"}, "TR", "TR"},
	{"Remote - Germany", "", "", nil, "DE", "DE"}, {"Berlin, Germany (Remote)", "", "", []string{"berlin"}, "DE", "DE"},
	{"Remote (UK)", "", "", nil, "GB", "GB"}, {"Remote - US", "", "", nil, "US", "US"},
	{"Berlin, Germany", "", "", []string{"berlin"}, "DE", ""}, {"Cologne, Germany", "", "", []string{"cologne"}, "DE", ""},
	{"London, UK", "", "", []string{"london"}, "GB", ""}, {"London, England, United Kingdom", "", "", []string{"london"}, "GB", ""},
	{"Leeds, UK", "Leeds", "GB", []string{"leeds"}, "GB", ""}, {"Manchester, UK / Leeds, UK", "", "", []string{"manchester", "leeds"}, "GB", ""},
}

// Cities as people write them, with the place meant.
var r38BWritten = map[string][]string{
	"TR": {"İstanbul=istanbul", "Istanbul=istanbul", "Kadıköy / İstanbul=istanbul", "Ankara=ankara", "İzmir=izmir", "İzmit=kocaeli", "Kocaeli=kocaeli", "Muğla=mugla", "Londra=london", "Berlin=berlin"},
	"DE": {"Berlin=berlin", "Köln=cologne", "Cologne=cologne"},
	"GB": {"London=london", "London, UK=london", "Leeds=leeds", "Manchester=manchester"},
}

type r38BPerson struct {
	kind   string
	p      *profile.Profile
	in     []string // wanted cities
	home   string
	levels []string
	langs  map[string]int // folded name -> level
	year   int            // class year, 0 = no student
}

var r38BNow = time.Date(2026, 12, 14, 10, 0, 0, 0, time.UTC)

func r38BMakePerson(r *rand.Rand) r38BPerson {
	x := r38BPerson{kind: r38BKindNames[r.Intn(len(r38BKindNames))], home: []string{"TR", "TR", "TR", "DE", "GB"}[r.Intn(5)], langs: map[string]int{}}
	p := profile.New()
	x.p = p
	p.Basics.Name, p.Basics.Country = "Deneme Kişi", x.home
	if x.home == "TR" && r.Intn(2) == 0 {
		p.Basics.Country = "" // the default
	}
	k := r38BKinds[x.kind]
	lang := 1
	if x.home == "TR" {
		lang = 0
	}
	p.Skills = []profile.SkillGroup{{Name: "Beceriler", Items: []profile.Skill{{Name: k.skills[lang]}}}}
	p.Preferences.TargetRoles = k.titles[lang][:1]
	if r.Intn(2) == 0 {
		p.Preferences.RoleCategories = []string{k.cat}
	}
	switch r.Intn(5) {
	case 0: // student, third year
		p.Education = []profile.Education{{School: "Örnek Üniversitesi", Degree: "Lisans", Field: "Bölüm", Start: "2024-09", End: "2028-06"}}
		p.Preferences.CareerStage, x.levels, x.year = "student", []string{"intern", "junior"}, 3
		p.Preferences.EmploymentTypes = []string{"internship", "part_time"}
	case 1:
		p.Education = []profile.Education{{School: "Örnek Üniversitesi", Degree: "Lisans", Field: "Bölüm", Start: "2022-09", End: "2026-06"}}
		p.Preferences.CareerStage, x.levels = "new_grad", []string{"intern", "junior"}
		p.Preferences.EmploymentTypes = []string{"full_time", "new_grad"}
	case 2:
		p.Preferences.CareerStage, x.levels = "career_change", []string{"intern", "junior", "mid"}
	default:
		p.Preferences.CareerStage, x.levels = "experienced", contract.SeniorityLevels
		if r.Intn(2) == 0 {
			p.Preferences.EmploymentTypes = []string{"full_time"}
		}
	}
	for range r.Intn(4) {
		w, in, _ := strings.Cut(r38BWritten[x.home][r.Intn(len(r38BWritten[x.home]))], "=")
		p.Preferences.Cities, x.in = append(p.Preferences.Cities, w), append(x.in, in)
	}
	p.Preferences.RemoteOK = r.Intn(2) == 0
	home := map[string]string{"TR": "türkçe", "DE": "almanca", "GB": "ingilizce"}[x.home]
	x.langs[home] = 7
	p.Languages = []profile.Language{{Language: home, Level: "native"}}
	if home != "ingilizce" && r.Intn(2) == 0 {
		lvl := []string{"A2", "B1", "C1"}[r.Intn(3)]
		x.langs["ingilizce"] = map[string]int{"A2": 2, "B1": 3, "C1": 5}[lvl]
		p.Languages = append(p.Languages, profile.Language{Language: "İngilizce", Level: lvl})
	}
	profile.Normalize(p)
	return x
}

type r38BJob struct {
	kind     string
	title    int
	level    string // intern | "" | senior | manager
	et       model.EmploymentType
	place    r38BPlace
	needs    string // language: "" | ingilizce | almanca
	level2   int    // its level
	deadline time.Time
	years    []int
}

func r38BMakeJob(r *rand.Rand) r38BJob {
	j := r38BJob{kind: r38BKindNames[r.Intn(len(r38BKindNames))], title: r.Intn(3), place: r38BPlaces[r.Intn(len(r38BPlaces))],
		level: []string{"", "", "", "senior", "manager", "intern"}[r.Intn(6)], et: []model.EmploymentType{"full_time", "full_time", "part_time", "unknown"}[r.Intn(4)]}
	if j.level == "intern" {
		j.et = model.EmploymentInternship
		if r.Intn(2) == 0 {
			j.years = [][]int{{3, 4}, {4}}[r.Intn(2)]
		}
	}
	if r.Intn(3) == 0 {
		j.needs, j.level2 = []string{"ingilizce", "almanca"}[r.Intn(2)], []int{4, 5}[r.Intn(2)]
	}
	if r.Intn(2) == 0 {
		j.deadline = r38BNow.Truncate(24*time.Hour).AddDate(0, 0, r.Intn(20)-4)
	}
	return j
}

// store.Patch of a truthful reading, in the words of the posting's language.
func (j r38BJob) raw(id string, lang int) (sources.RawJob, store.Patch) {
	k := r38BKinds[j.kind]
	title := k.titles[lang][j.title]
	switch j.level {
	case "intern":
		title = []string{"Stajyer " + title, title + " Intern"}[lang]
	case "senior":
		title = []string{"Kıdemli " + title, "Senior " + title}[lang]
	case "manager":
		title = []string{title + " - Müdür", title + " Manager"}[lang]
	}
	r := sources.RawJob{SourceID: id, URL: "https://example.com/" + id, Title: title, LocationText: j.place.loc, CityHint: j.place.city, CountryHint: j.place.country,
		DescriptionHTML: "<p>" + k.text[lang] + "</p>", EmploymentHint: j.et}
	if !j.deadline.IsZero() {
		r.DeadlineAt = model.FormatTime(j.deadline)
	}
	p := store.Patch{Summary: "x", RoleCategory: k.cat, SkillsRequired: []string{k.skills[lang]}}
	if j.needs != "" {
		p.Requirements.Languages = []string{map[string][2]string{"ingilizce": {"İngilizce", "English"}, "almanca": {"Almanca", "German"}}[j.needs][lang] +
			map[int][2]string{4: {" (iyi)", " (good)"}, 5: {" (ileri)", " (fluent)"}}[j.level2][lang]}
	}
	if len(j.years) == 2 {
		p.Requirements.ClassYears = []string{"3. veya 4. sınıf", "3-4. sınıf"}[lang]
	} else if len(j.years) == 1 {
		p.Requirements.ClassYears = "4. sınıf"
	}
	return r, p
}

// broken returns the filters the posting breaks for the person, in truth.
func (x r38BPerson) broken(j r38BJob) map[string]bool {
	out := map[string]bool{}
	pr := x.p.Preferences
	if len(pr.EmploymentTypes) > 0 && j.et != "unknown" && !slices.Contains(pr.EmploymentTypes, string(j.et)) {
		out[match.FilterEmployment] = true
	}
	if j.level != "" && !slices.Contains(x.levels, j.level) {
		out[match.FilterSeniority] = true
	}
	if len(pr.RoleCategories) > 0 && r38BKinds[j.kind].cat != pr.RoleCategories[0] {
		out[match.FilterRole] = true
	}
	if !x.placeFits(j) {
		out[match.FilterLocation] = true
	}
	if len(j.years) > 0 && x.year > 0 && !slices.Contains(j.years, x.year) {
		out[match.FilterClassYear] = true
	}
	if j.needs != "" {
		if have := x.langs[j.needs]; have == 0 || have <= j.level2-2 {
			out[match.FilterLanguage] = true
		}
	}
	if !j.deadline.IsZero() && j.deadline.AddDate(0, 0, 1).Before(r38BNow) {
		out[match.FilterDeadline] = true
	}
	return out
}

func (x r38BPerson) placeFits(j r38BJob) bool {
	pr, pl := x.p.Preferences, j.place
	wanted := slices.ContainsFunc(pl.in, func(c string) bool { return slices.Contains(x.in, c) })
	switch {
	case len(x.in) == 0:
		return true
	case pl.remote != "" && pl.remote != "hybrid":
		return pr.RemoteOK && (wanted || pl.remote == "world" || pl.remote == "europe" || pl.remote == x.home)
	}
	if pl.in == nil && pl.cc != "" { // no known city, but the country: it must be that of a wanted one
		if slices.ContainsFunc(pr.Cities, func(c string) bool { return match.PlaceCountry(c, x.p.Basics.Country) == "" }) {
			return true // "İzmit": the app does not know where that is
		}
		return slices.ContainsFunc(r38BPlaces, func(o r38BPlace) bool {
			return o.cc == pl.cc && slices.ContainsFunc(o.in, func(c string) bool { return slices.Contains(x.in, c) })
		})
	}
	return wanted || pl.in == nil
}

// r38BFit is fitFields of InboxPage.tsx.
func r38BFit(p *profile.Profile) model.JobFilter {
	pr := p.Preferences
	f := model.JobFilter{HideClosed: true}
	if len(pr.EmploymentTypes) > 0 {
		for _, e := range append(slices.Clone(pr.EmploymentTypes), "unknown") {
			f.Types = append(f.Types, model.EmploymentType(e))
		}
	}
	if len(pr.RoleCategories) > 0 {
		f.RoleCategories = append(slices.Clone(pr.RoleCategories), "other", "")
	}
	if len(pr.Cities) > 0 {
		f.Places = append(slices.Clone(pr.Cities), store.PlaceUnknown)
		if pr.RemoteOK {
			f.Places = append(f.Places, store.PlaceRemote)
		}
	}
	return f
}

func r38BStore(t *testing.T, x r38BPerson) *store.Store {
	t.Helper()
	st, err := store.Open(":memory:")
	if err != nil {
		t.Fatal(err)
	}
	st.HomeCountry = func() string { return x.p.Basics.Country } // as main.go does
	st.PlaceKeys, st.PlaceCountry = match.PlaceKeys, match.PlaceCountry
	return st
}

func TestBughuntR38BMatchModel(t *testing.T) {
	runs := 40
	if v, err := strconv.Atoi(os.Getenv("R38B_RUNS")); err == nil {
		runs = v // more seeds by hand
	}
	ctx := context.Background()
	co := model.Company{Slug: "acme", Name: "Acme", ATS: model.ATSGreenhouse, Board: "acme"}
	stats := map[string]int{}
	for seed := 1; seed <= runs && !t.Failed(); seed++ {
		r := rand.New(rand.NewSource(int64(seed)))
		x := r38BMakePerson(r)
		st := r38BStore(t, x)
		var truth []r38BJob
		var jobs []model.Job
		var patches []store.Patch
		for range 30 {
			j := r38BMakeJob(r)
			for lang := range 2 { // the same posting in Turkish and in English
				raw, p := j.raw(strconv.Itoa(len(jobs)), lang)
				job := collect.Normalize(co, raw)
				job.CanonicalKey += "|" + raw.SourceID
				truth, jobs, patches = append(truth, j), append(jobs, job), append(patches, p)
			}
		}
		ids, _, err := st.UpsertJobs(ctx, "2026-12-13T00:00:00Z", jobs)
		if err != nil {
			t.Fatal(err)
		}
		show := func(i int) string {
			pr := x.p.Preferences
			return fmt.Sprintf("seed %d: %s from %s, stage %s, types %v, roles %v, cities %q, remote %v, languages %v | %q in %q %s, %+v", seed, x.kind, x.home, pr.CareerStage,
				pr.EmploymentTypes, pr.RoleCategories, pr.Cities, pr.RemoteOK, x.langs, jobs[i].Title, jobs[i].LocationText, jobs[i].EmploymentType, truth[i])
		}
		pass := map[int64]bool{}
		for _, read := range []bool{false, true} { // before and after the AI read the postings
			if read {
				for i, id := range ids {
					if err := st.ApplyExtraction(ctx, id, patches[i], "2026-12-13T01:00:00Z"); err != nil {
						t.Fatal(err)
					}
				}
			}
			rows, err := st.MatchRows(ctx, ids)
			if err != nil {
				t.Fatal(err)
			}
			listed := map[int64]bool{}
			shown, err := st.JobIDs(ctx, r38BFit(x.p), 0)
			if err != nil {
				t.Fatal(err)
			}
			for _, id := range shown {
				listed[id] = true
			}
			for i, row := range rows {
				want := x.broken(truth[i])
				if !read {
					delete(want, match.FilterClassYear)
					delete(want, match.FilterLanguage)
					if row.Job.RoleCategory == "other" {
						delete(want, match.FilterRole)
					}
				}
				got := match.HardFilters(x.p, row.Job, r38BNow)
				for _, f := range got.Failed {
					if !want[f.Filter] {
						t.Errorf("excluded without a reason (%s: %s)\n%s", f.Filter, f.Detail, show(i))
					}
					stats[f.Filter]++
					delete(want, f.Filter)
				}
				for f := range want {
					t.Errorf("%s is broken, but the job passes (read %v)\n%s", f, read, show(i))
				}
				pass[row.Job.ID] = got.Passed
				fits := !slices.ContainsFunc(got.Failed, func(f model.FilterOutcome) bool {
					return f.Filter == match.FilterLocation || f.Filter == match.FilterEmployment || f.Filter == match.FilterRole
				})
				// A remote job in a wanted city stays in the list without "remote".
				if fits != listed[row.Job.ID] && !(listed[row.Job.ID] && !x.p.Preferences.RemoteOK && row.Job.Remote == model.RemoteRemote) {
					t.Errorf("fits %v, but the inbox shows it: %v %+v\n%s", fits, listed[row.Job.ID], got.Failed, show(i))
				}
				if fits && truth[i].kind == x.kind {
					stats["own field"]++
				}
			}
		}
		// Today, the run and the facets agree with the filters.
		n := 0
		for _, ok := range pass {
			if ok {
				n++
			}
		}
		_, eligible, err := autopilot.UnscoredEligible(ctx, st, x.p, r38BNow)
		if err != nil || len(eligible) != n {
			t.Errorf("seed %d: Today offers %d jobs, %d pass %v", seed, len(eligible), n, err)
		}
		e := match.NewEngine(st, nil, func() (*profile.Profile, error) { return x.p, nil })
		e.Now = func() time.Time { return r38BNow }
		res, err := e.Execute(ctx, match.RunRequest{IDs: ids})
		if err != nil || res.FilteredOut != len(ids)-n || res.Prefiltered != n {
			t.Errorf("seed %d: run %+v, want %d of %d %v", seed, res, n, len(ids), err)
		}
		l, err := st.ListJobs(ctx, model.JobFilter{HideFilteredOut: true, Sort: "match"}, model.Page{Limit: 500})
		if err != nil || l.Total != n {
			t.Errorf("seed %d: the list shows %d jobs, %d pass %v", seed, l.Total, n, err)
		}
		// A job of the own field comes before the jobs of other fields, in both languages.
		other := ""
		for _, it := range l.Items {
			own := truth[slices.Index(ids, it.ID)].kind == x.kind
			if !own && other == "" {
				other = it.Title
			}
			if own && it.MatchPre == 0 {
				t.Errorf("seed %d: %q of the own field has no pre-score, %q comes first", seed, it.Title, other)
			}
			if own && other != "" {
				stats["below"]++ // two fields may share a word ("E sınıfı", "sınıf yönetimi")
			}
		}
		f := r38BFit(x.p)
		fl, err := st.ListJobs(ctx, f, model.Page{})
		if err != nil {
			t.Fatal(err)
		}
		for _, c := range fl.Facets.Cities {
			g := f
			g.Cities = []string{c.Value}
			if k, err := st.ListJobs(ctx, g, model.Page{}); err != nil || k.Total != c.Count {
				t.Errorf("seed %d: city %s counts %d, lists %d %v", seed, c.Value, c.Count, k.Total, err)
			}
		}
		for _, c := range fl.Facets.Roles {
			g := f
			g.RoleCategories = []string{c.Value}
			if k, err := st.ListJobs(ctx, g, model.Page{}); err != nil || k.Total != c.Count {
				t.Errorf("seed %d: role %s counts %d, lists %d %v", seed, c.Value, c.Count, k.Total, err)
			}
		}
		st.Close()
	}
	t.Log(stats)
}

// The default list ("Fits me") finds the jobs of a wanted city however the
// person wrote it, and so does a click on the city.
func TestBughuntR38BInboxCities(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		wanted, home, loc string
		want              bool
	}{
		{"Kadıköy / İstanbul", "TR", "İstanbul", true}, {"Kadıköy İstanbul", "", "Istanbul, Turkey", true}, {"Köln", "DE", "Cologne, Germany", true},
		{"Londra", "TR", "London, UK", true}, {"İzmit", "TR", "Kocaeli", true}, {"istanbul", "TR", "İstanbul", true},
		{"Kadıköy / İstanbul", "TR", "Ankara", false}, {"Austin, Texas", "US", "Houston, Texas", false}, {"Van", "TR", "Vancouver, Canada", false},
	} {
		x := r38BPerson{p: profile.New()}
		x.p.Basics.Country = c.home
		st := r38BStore(t, x)
		j := collect.Normalize(model.Company{Slug: "a", Name: "A", ATS: model.ATSLever}, sources.RawJob{SourceID: "1", URL: "https://example.com/1", Title: "Nurse", LocationText: c.loc})
		if _, _, err := st.UpsertJobs(ctx, "2026-12-13T00:00:00Z", []model.Job{j}); err != nil {
			t.Fatal(err)
		}
		l, err := st.ListJobs(ctx, model.JobFilter{Places: []string{c.wanted}}, model.Page{})
		if err != nil || (l.Total == 1) != c.want {
			t.Errorf("%q finds %d jobs in %q %v", c.wanted, l.Total, c.loc, err)
		}
		st.Close()
	}
}
