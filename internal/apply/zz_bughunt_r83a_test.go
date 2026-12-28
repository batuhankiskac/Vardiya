package apply

import "testing"

func TestR83AFindIn(t *testing.T) {
	for _, c := range []struct {
		name, page, want string
		found            bool
	}{
		{"control", "ممرضة Berlin", "ممرضة", true},
		{"emoji of three signs", "ممرضة Berlin", "👩‍⚕️ ممرضة", true},
		{"flag and dash", "أولى ممرضة Berlin", "🇹🇷 ممرضة – أولى", true},
		{"joiner lost in the page", "برنامهنویس ارشد", "برنامه‌نویس ارشد", true},
		{"joiner became a space", "برنامه نویس ارشد", "برنامه‌نویس ارشد", true},
		{"turned by word", "ارشد برنامه‌نویس", "برنامه‌نویس ارشد", true},
		{"another title", "برنامه‌نویس Berlin", "حسابدار ارشد", false},
		{"only an emoji", "ممرضة", "👩‍⚕️", false},
		{"Latin with emoji missing", "Nurse", "👩‍⚕️ Nurse", false},
	} {
		if i, _ := findIn(squash(c.page), c.want); (i >= 0) != c.found {
			t.Errorf("%s: %v", c.name, i >= 0)
		}
	}
}
