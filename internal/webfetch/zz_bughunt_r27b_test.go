package webfetch

import "testing"

// RFC 9309: the rules of all groups with the same user agent count together.
func TestBughuntR27BRobotsGroupsCombined(t *testing.T) {
	body := "User-agent: *\nCrawl-delay: 5\n\nUser-agent: BadBot\nDisallow: /\n\nUser-agent: *\nDisallow: /private/\nAllow: /private/open\n"
	r := parseRobots(body, "vardiya")
	for path, want := range map[string]bool{"/private/x": false, "/private/open": true, "/jobs": true} {
		if got := r.allowed(path); got != want {
			t.Errorf("allowed(%q) = %v, want %v", path, got, want)
		}
	}
	// A group of our own still replaces the general one.
	r = parseRobots(body+"\nUser-agent: Vardiya\nDisallow: /a\n\nUser-agent: Vardiya\nDisallow: /b\n", "vardiya")
	for path, want := range map[string]bool{"/private/x": true, "/a": false, "/b": false} {
		if got := r.allowed(path); got != want {
			t.Errorf("own group: allowed(%q) = %v, want %v", path, got, want)
		}
	}
}
