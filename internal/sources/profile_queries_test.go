package sources

import (
	"reflect"
	"testing"
)

func TestQueriesFromProfile(t *testing.T) {
	cases := []struct {
		name          string
		roles, cities []string
		want          []string
	}{
		{"empty", nil, nil, nil},
		{"roles only", []string{"Hemşire", " muhasebe  uzmanı "}, nil, []string{"Hemşire", "muhasebe uzmanı"}},
		{"roles x two cities", []string{"Hemşire"}, []string{"İstanbul", "Ankara"}, []string{"Hemşire İstanbul", "Hemşire Ankara"}},
		{"many cities: roles alone", []string{"Hemşire"}, []string{"A", "B", "C"}, []string{"Hemşire"}},
		{"cities only", nil, []string{"İzmir", "izmir", "Bursa"}, []string{"İzmir", "Bursa"}},
		{"dedupe folded", []string{"Satış", "satis", ""}, nil, []string{"Satış"}},
		{"cap", []string{"a1", "a2", "a3", "a4", "a5", "a6", "a7"}, nil, []string{"a1", "a2", "a3", "a4", "a5", "a6"}},
	}
	for _, c := range cases {
		if got := QueriesFromProfile(c.roles, c.cities); !reflect.DeepEqual(got, c.want) {
			t.Errorf("%s: got %v want %v", c.name, got, c.want)
		}
	}
}

func TestSecretCVPathsFromCities(t *testing.T) {
	if got := SecretCVPathsFromCities(nil); got != nil {
		t.Errorf("nil cities: %v", got)
	}
	got := SecretCVPathsFromCities([]string{"İstanbul", "Eskişehir", "istanbul"})
	want := []string{"is-ilanlari", "is-ilanlari/istanbul-is-ilanlari", "is-ilanlari/eskisehir-is-ilanlari"}
	if !reflect.DeepEqual(got, want) {
		t.Errorf("got %v want %v", got, want)
	}
	for _, p := range got {
		if _, ok := secretCVListPath(p); !ok {
			t.Errorf("path %q rejected by adapter", p)
		}
	}
}
