package quality

import (
	"fmt"
	"math/rand/v2"
	"regexp/syntax"
	"runtime"
	"strings"
	"testing"
	"time"
)

func r19Jobs(n int) []Job {
	words := strings.Fields("yazılım geliştirici aranıyor deneyim takım proje müşteri learn cloud backend systems we are looking for you")
	jobs := make([]Job, n)
	for i := range jobs {
		var b strings.Builder
		for k := 0; b.Len() < 4500; k++ {
			fmt.Fprintf(&b, "%s%d ", words[(i+k)%len(words)], (i*7+k)%97)
		}
		jobs[i] = Job{ID: int64(i + 1), Source: "lever", Title: fmt.Sprintf("Engineer %d", i), Company: fmt.Sprintf("Comp%d", i%50), URL: "https://x.example", Description: b.String()}
	}
	return jobs
}

// The scan runs at startup, after every fetch and before Merge answers.
func TestBughuntR19AssessIsFast(t *testing.T) {
	jobs := r19Jobs(2000)
	start := time.Now()
	for _, j := range jobs {
		Assess(j, start)
	}
	if d := time.Since(start); d > 2*time.Second {
		t.Fatalf("2000 ordinary postings took %v, want < 2s", d)
	}
}

func TestBughuntR19DuplicatesMemory(t *testing.T) {
	jobs := r19Jobs(2000)
	var a, b runtime.MemStats
	runtime.ReadMemStats(&a)
	FindDuplicates(jobs) // one source: no pair is compared
	runtime.ReadMemStats(&b)
	if mb := (b.TotalAlloc - a.TotalAlloc) >> 20; mb > 40 {
		t.Fatalf("2000 postings of one source allocated %d MB, want < 40", mb)
	}
}

// sample builds a random string that re matches (word boundaries aside).
func sample(re *syntax.Regexp, r *rand.Rand) string {
	var b strings.Builder
	repeat := func(lo, hi int) {
		if hi < 0 || hi > lo+3 {
			hi = lo + 3
		}
		for range lo + r.IntN(hi-lo+1) {
			b.WriteString(sample(re.Sub[0], r))
		}
	}
	switch re.Op {
	case syntax.OpLiteral:
		b.WriteString(string(re.Rune))
	case syntax.OpCharClass:
		k := 2 * r.IntN(len(re.Rune)/2)
		c := re.Rune[k] + r.Int32N(min(re.Rune[k+1]-re.Rune[k], 90)+1)
		b.WriteRune(c)
	case syntax.OpAnyChar, syntax.OpAnyCharNotNL:
		b.WriteByte(' ')
	case syntax.OpAlternate:
		b.WriteString(sample(re.Sub[r.IntN(len(re.Sub))], r))
	case syntax.OpConcat, syntax.OpCapture:
		for _, s := range re.Sub {
			b.WriteString(sample(s, r))
		}
	case syntax.OpStar:
		repeat(0, -1)
	case syntax.OpPlus:
		repeat(1, -1)
	case syntax.OpQuest:
		repeat(0, 1)
	case syntax.OpRepeat:
		repeat(re.Min, re.Max)
	}
	return b.String()
}

// The words that let a rule run must not hide a text the rule matches.
func TestBughuntR19RuleWords(t *testing.T) {
	r := rand.New(rand.NewPCG(1, 2))
	for i, rule := range suspiciousRules {
		re, err := syntax.Parse(rule.re.String(), syntax.Perl)
		if err != nil {
			t.Fatal(err)
		}
		matched := 0
		for range 5000 {
			s := sample(re, r)
			if !rule.re.MatchString(s) {
				continue
			}
			matched++
			if !containsAny(s, rule.words) {
				t.Fatalf("rule %d matches %q, which has none of its words", i, s)
			}
		}
		if matched < 1000 {
			t.Fatalf("rule %d: only %d samples matched", i, matched)
		}
	}
}
