package model

import "testing"

func TestR52PlaceOfACorrectedCity(t *testing.T) {
	for _, c := range []struct {
		j    Job
		want string
	}{
		{Job{LocationText: "Ankara, TR", City: "Ankara"}, "Ankara, TR"},
		{Job{City: "Ankara"}, "Ankara"},
		{Job{LocationText: "Ankara", City: "Bursa", FieldSrc: map[string]string{"city": "user"}}, "Bursa"},
		{Job{LocationText: "Ankara", FieldSrc: map[string]string{"city": "user"}}, "Ankara"},
	} {
		if got := c.j.Place(); got != c.want {
			t.Errorf("%+v: %q, want %q", c.j, got, c.want)
		}
	}
}
