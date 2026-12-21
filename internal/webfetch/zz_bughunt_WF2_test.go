package webfetch

import "testing"

// WF-2: ValidHTTPURL must reject loopback / RFC1918 / link-local / unspecified
// addresses, otherwise a user-pasted URL like http://127.0.0.1:6379/ makes the
// app fetch an internal endpoint (SSRF) and feed its content to the DB + LLM.
func TestBughuntWF2(t *testing.T) {
	internal := []string{
		"http://127.0.0.1:6379/",
		"http://169.254.169.254/latest/",
		"http://10.0.0.1/",
		"http://172.16.0.1/",
		"http://192.168.1.1/admin",
		"http://localhost:8080/",
		"http://[::1]:9000/",
		"http://0.0.0.0/",
	}
	for _, u := range internal {
		if cleaned, ok := ValidHTTPURL(u); ok {
			t.Errorf("ValidHTTPURL(%q) = (%q, true); want rejected: loopback/RFC1918/link-local/unspecified host must not be fetchable", u, cleaned)
		}
	}
	// Sanity: ordinary public URLs must still be accepted.
	for _, u := range []string{"https://example.com/jobs/1", "http://www.youthall.com/x?y=1#frag"} {
		if _, ok := ValidHTTPURL(u); !ok {
			t.Errorf("ValidHTTPURL(%q) rejected a public URL", u)
		}
	}
}
