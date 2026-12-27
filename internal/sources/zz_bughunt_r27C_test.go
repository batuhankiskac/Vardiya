package sources

import (
	"reflect"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

// Four roles in two cities are eight phrases: the cap must not drop a role.
func TestBughuntR27CEveryRoleIsSearched(t *testing.T) {
	roles := []string{"Hemşire", "Ebe", "Anestezi Teknikeri", "Hasta Bakıcı"}
	if got := QueriesFromProfile(roles, []string{"İstanbul", "Ankara"}); !reflect.DeepEqual(got, roles) {
		t.Errorf("4 roles x 2 cities = %q, want the roles alone", got)
	}
	if got := QueriesFromProfile(roles[:3], []string{"İstanbul", "Ankara"}); len(got) != 6 || got[5] != "Anestezi Teknikeri Ankara" {
		t.Errorf("3 roles x 2 cities = %q", got)
	}
	if got := QueriesFromProfile(roles, []string{"İzmir"}); len(got) != 4 || got[3] != "Hasta Bakıcı İzmir" {
		t.Errorf("4 roles x 1 city = %q", got)
	}
}

// The cells of a table and the items of a list are separate words.
func TestBughuntR27CCallTextTableAndList(t *testing.T) {
	for in, want := range map[string]string{
		"[table][tr][td]Hemşire[/td][td]12[/td][/tr][tr][td]Ebe[/td][td]3[/td][/tr][/table]": "<div>Hemşire 12 <br>Ebe 3 <br></div>",
		"[ul][li]KPSS puanı[/li][li]Diploma[/li][/ul]":                                       "<div>KPSS puanı<br>Diploma<br></div>",
		"[list][*]KPSS puanı[*]Diploma[/list]":                                               "<div><br>KPSS puanı<br>Diploma</div>",
		"[b]Şart[/b]: H[sub]2[/sub]O":                                                        "<div><b>Şart</b>: H2O</div>",
	} {
		if got := bbcodeToHTML(in); got != want {
			t.Errorf("%s\n got %s\nwant %s", in, got, want)
		}
	}
}

// A deadline at midnight means the end of that day, in the summary as well.
func TestBughuntR27CSummaryDeadline(t *testing.T) {
	for in, want := range map[string]string{
		"2026-12-20T00:00:00": "</b> 20.12.2026</p>",
		"2026-12-20T17:30:00": "</b> 20.12.2026 17:30</p>",
	} {
		if got := kkSummaryHTML(kkIlan{IlanTipi: kkTypeLinkOut, BitTarih: in}, ""); !strings.HasSuffix(got, want) {
			t.Errorf("%s: %s, want ...%s", in, got, want)
		}
	}
}

// "Kısmi süreli" is the legal term for part-time work.
func TestBughuntR27CPartTimeLabel(t *testing.T) {
	for in, want := range map[string]model.EmploymentType{
		"Kısmi Süreli": model.EmploymentPartTime, "KISMİ ZAMANLI": model.EmploymentPartTime,
		"Tam Süreli": model.EmploymentFullTime, "Belirli Süreli": model.EmploymentUnknown,
	} {
		if got := turkishEmploymentHint(in); got != want {
			t.Errorf("%s = %q, want %q", in, got, want)
		}
	}
}

// Lever and user-defined sources give the employer's own label, often Turkish.
func TestBughuntR27CTurkishLabelOnAnySource(t *testing.T) {
	for in, want := range map[string]model.EmploymentType{
		"Tam Zamanlı": model.EmploymentFullTime, "YARI ZAMANLI": model.EmploymentPartTime, "Kısmi süreli": model.EmploymentPartTime,
		"Sözleşmeli": model.EmploymentContract, "Tam Zamanlı / Sözleşmeli": model.EmploymentContract, "Stajyer": model.EmploymentInternship,
		"Full-time contract": model.EmploymentContract, "Zamanlama": model.EmploymentUnknown, "Belirtilmemiş": model.EmploymentUnknown,
	} {
		if got := employmentFromLabel(in); got != want {
			t.Errorf("%s = %q, want %q", in, got, want)
		}
	}
}
