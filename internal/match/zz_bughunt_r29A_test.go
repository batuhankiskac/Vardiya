package match

import (
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
	"github.com/batuhankiskac/vardiya/internal/profile"
)

// "Second language (German, Russian, Arabic)" asks for one of them.
func TestBughuntR29ALanguages(t *testing.T) {
	langs := func(kv ...string) *profile.Profile {
		p := &profile.Profile{}
		for i := 0; i < len(kv); i += 2 {
			p.Languages = append(p.Languages, profile.Language{Language: kv[i], Level: kv[i+1]})
		}
		return p
	}
	en, de, ru, enRu := langs("İngilizce", "B2"), langs("Almanca", "B2"), langs("Rusça", "B2"), langs("İngilizce", "B2", "Rusça", "B2")
	for _, c := range []struct {
		p    *profile.Profile
		req  string
		want verdict
	}{
		{ru, "İkinci yabancı dil (Almanca, Rusça, Arapça)", pass},
		{en, "İkinci yabancı dil (Almanca, Rusça)", fail},
		{enRu, "İngilizce ve ikinci bir yabancı dil (Almanca, Rusça, Arapça)", pass},
		{enRu, "English and a second language (German, Russian, Arabic)", pass},
		{enRu, "English plus another language (German, Russian)", pass},
		{ru, "Almanca, Rusça gibi diller", pass},
		{ru, "German, Russian, etc.", pass},
		{en, "Bir yabancı dil (İngilizce, Almanca)", pass},
		{de, "İngilizce ve Almanca dillerinden biri", pass},
		{en, "İngilizce ve Almanca", fail},
		{en, "Both English and German", fail},
		{en, "İngilizce + Almanca", fail},
		{en, "Very good German plus English", fail},
		{en, "Almanca bilmek artıdır", pass},
		{en, "German (nice-to-have)", pass},
		{en, "Ideally German", pass},
		{en, "Almanca bilenler önceliklidir", pass},
		{en, "German is a big plus", pass},
		{langs("İngilizce", "C1"), "English (native/fluent)", pass},
		{langs("İngilizce", "B1"), "English (native/fluent)", fail},
		{langs("İngilizce", "B1"), "Native or C2 English", fail},
		{langs("İngilizce", "A1"), "İngilizce veya Almanca (iyi)", fail},
	} {
		r28bCheck(t, c.p, model.Job{Requirements: model.Requirements{Languages: []string{c.req}}}, FilterLanguage, c.want, c.p.Languages[0].Language+" | "+c.req)
	}
}

func TestBughuntR29AStudies(t *testing.T) {
	y1, y2 := r28bStudent("Lisans", "2026-09", "2030-06", 0), r28bStudent("Lisans", "2025-09", "2029-06", 0)
	y3, y4 := r28bStudent("Lisans", "2024-09", "2028-06", 0), r28bStudent("Lisans", "2023-09", "2027-06", 0)
	for _, c := range []struct {
		p    *profile.Profile
		req  string
		want verdict
	}{
		{y3, "penultimate or final year", pass},
		{y4, "penultimate or final year", pass},
		{y2, "penultimate or final year", fail},
		{y3, "Penultimate-year students", pass},
		{y1, "Penultimate-year students", fail},
		{y3, "final year", fail},
		{y3, "Lisans (tercihen yüksek lisans)", pass},
		{y3, "Üniversite öğrencisi veya yüksek lisans öğrencisi", pass},
		{y3, "Üniversitelerin yüksek lisans öğrencileri", fail},
		{y3, "Lisansüstü (yüksek lisans, doktora)", fail},
	} {
		r28bCheck(t, c.p, model.Job{Requirements: model.Requirements{ClassYears: c.req}}, FilterClassYear, c.want, c.p.Education[0].Start+" | "+c.req)
	}
}

func TestBughuntR29APlaces(t *testing.T) {
	for _, c := range []struct {
		cc, city string
		j        model.Job
		want     verdict
	}{
		{"TR", "İstanbul", model.Job{City: "Turkey", Country: "TR"}, pass},
		{"DE", "Köln", model.Job{City: "Turkey", Country: "TR"}, fail},
		{"AT", "Wien", model.Job{Remote: model.RemoteRemote, Country: "DE", LocationText: "Remote - DACH"}, pass},
		{"FR", "Paris", model.Job{Remote: model.RemoteRemote, Country: "DE", LocationText: "Remote - DACH"}, fail},
	} {
		p := &profile.Profile{}
		p.Basics.Country, p.Preferences.Cities, p.Preferences.RemoteOK = c.cc, []string{c.city}, true
		r28bCheck(t, p, c.j, FilterLocation, c.want, c.cc+" | "+c.j.City+c.j.LocationText)
	}
}
