package sources

import "testing"

// Many pages write a line break inside a JSON string (as WF-18 for Youthall).
func TestBughuntR40CSecretCVLineBreak(t *testing.T) {
	d, ok := parseSecretCVDetail("<script type=\"application/ld+json\">{\"@type\":\"JobPosting\",\"title\":\"Garson\",\"description\":\"Servis\r\nTemizlik\",\"validThrough\":\"2027-04-06\"}</script>")
	if !ok || d.Title != "Garson" || d.ValidThrough != "2027-04-06" || secretCVDescriptionHTML(d.Description) != "<p>Servis</p><p>Temizlik</p>" {
		t.Errorf("%v %+v", ok, d)
	}
}
