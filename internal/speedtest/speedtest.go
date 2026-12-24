// Package speedtest lets a test limit how long something takes without
// depending on the machine: the limit is a multiple of a fixed piece of work
// measured next to it, so a slow computer, the race detector or other tests
// running at the same time slow down both sides alike.
package speedtest

import (
	"regexp"
	"strings"
	"testing"
	"time"
)

var (
	refText = strings.Repeat("a posting text of ordinary words, 2026 ve 50.000 TL maaş; ", 2000)
	refRe   = regexp.MustCompile(`(?i)\b(salary|maas|[0-9]+[.,][0-9]{3} ?(eur|usd))\b`)
)

// unit runs the reference work, about 10 ms on a 2024 laptop.
func unit() time.Duration {
	start := time.Now()
	refRe.FindAllStringIndex(refText, -1)
	return time.Since(start)
}

// Limit fails t when f takes more than max units of the reference work. Only
// the fastest of several runs counts, so f must be repeatable.
func Limit(t testing.TB, max float64, f func()) {
	t.Helper()
	ref, took := time.Duration(1<<62), time.Duration(1<<62)
	for range 5 {
		ref = min(ref, unit())
		start := time.Now()
		f()
		took = min(took, time.Since(start))
		ref = min(ref, unit())
		if float64(took) <= max*float64(ref) {
			t.Logf("%.1f units of %v, limit %v", float64(took)/float64(ref), ref, max)
			return
		}
	}
	t.Errorf("took %v, %.1f times the reference work (%v); limit %v", took, float64(took)/float64(ref), ref, max)
}
