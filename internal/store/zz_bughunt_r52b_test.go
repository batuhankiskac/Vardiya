// file: internal/store/zz_bughunt_r52b_test.go
package store

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func r52Titles(t *testing.T, s *Store, q string) map[string]bool {
	t.Helper()
	l, err := s.ListJobs(ctx, model.JobFilter{Query: q}, model.Page{})
	if err != nil {
		t.Fatal(err)
	}
	got := map[string]bool{}
	for _, it := range l.Items {
		got[it.Title] = true
	}
	return got
}

// The city the user set is what the search box finds, as the place and city filters do.
func TestR52SearchFindsCorrectedCity(t *testing.T) {
	s := openTest(t)
	if _, err := s.ApplyFetch(ctx, "acme", "2026-12-16T10:00:00Z", []model.Job{
		job("acme", "Hemşire", "İzmir", model.EmploymentFullTime, model.RemoteOnsite, "1"),
		job("acme", "Aşçı", "Bursa", model.EmploymentFullTime, model.RemoteOnsite, "2")}); err != nil {
		t.Fatal(err)
	}
	if got := r52Titles(t, s, "izmir"); len(got) != 1 || !got["Hemşire"] { // control
		t.Fatalf("before: izmir = %v", got)
	}
	l, err := s.ListJobs(ctx, model.JobFilter{Query: "izmir"}, model.Page{})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SetUserField(ctx, l.Items[0].ID, "city", "Ankara"); err != nil {
		t.Fatal(err)
	}
	if l, err := s.ListJobs(ctx, model.JobFilter{Cities: []string{"Ankara"}}, model.Page{}); err != nil || l.Total != 1 { // control: the filter has it
		t.Fatalf("city filter: %d %v", l.Total, err)
	}
	if got := r52Titles(t, s, "bursa"); len(got) != 1 { // control: the other job is untouched
		t.Fatalf("bursa = %v", got)
	}
	if got := r52Titles(t, s, "hemşire ankara"); !got["Hemşire"] {
		t.Errorf(`search "hemşire ankara" = %v, want the job the user moved to Ankara`, got)
	}
}

// A single letter before another word is a word of its own ("B sınıfı"), not a prefix.
func TestR52SearchSingleLetter(t *testing.T) {
	s := openTest(t)
	mk := func(id, title, text string) model.Job {
		j := job("acme", title, "Bursa", model.EmploymentFullTime, model.RemoteOnsite, id)
		j.DescriptionText = text
		return j
	}
	if _, err := s.ApplyFetch(ctx, "acme", "2026-12-16T10:00:00Z", []model.Job{
		mk("1", "Tır Şoförü", "E sınıfı ehliyet sahibi, uzun yol."),
		mk("2", "Kurye", "B sınıfı ehliyet sahibi, esnek saatler, ekip arkadaşı."),
		mk("3", "Analist", "R programlama dili bilen."),
		mk("4", "Yazılımcı", "Java programlama, raporlama."),
	}); err != nil {
		t.Fatal(err)
	}
	for q, want := range map[string]string{"ehliyet uzun": "Tır Şoförü", "java programlama": "Yazılımcı", "sınıfı ehliyet esn": "Kurye"} { // controls
		if got := r52Titles(t, s, q); len(got) != 1 || !got[want] {
			t.Fatalf("control %q = %v", q, got)
		}
	}
	for q, want := range map[string]string{"E sınıfı ehliyet": "Tır Şoförü", "R programlama": "Analist"} {
		if got := r52Titles(t, s, q); len(got) != 1 || !got[want] {
			t.Errorf("%q = %v, want only %q", q, got, want)
		}
	}
}
