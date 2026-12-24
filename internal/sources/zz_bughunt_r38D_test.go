package sources

import "testing"

// The Turkish Sources screen showed the English words "Declarative source"
// under every own source without a description.
func TestBughuntR38DOwnSourceNote(t *testing.T) {
	d := &Def{ID: "mahalle", Name: "Mahalle İlanları"}
	if n := d.Company().Note; n != "" {
		t.Errorf("note %q", n)
	}
	d.Description = "Mahalledeki iş ilanları"
	if n := d.Company().Note; n != d.Description {
		t.Errorf("note %q", n)
	}
}
