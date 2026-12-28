package i18n

import (
	"os"
	"os/exec"
	"strings"
	"sync"
	"testing"
)

// Round 71, reviewer A. GetJob runs on several goroutines (Wails calls, workers): the first
// reads after a start build the tables of both languages while others read them.
func TestR71AFirstReadsTogether(t *testing.T) {
	if mode := os.Getenv("R71A_CHILD"); mode != "" {
		SetCurrent(EN)
		if mode == "warm" { // control: built by one goroutine first
			Relocalize("ilan dil koşulu belirtmiyor", "match.filter.")
		}
		start := make(chan struct{})
		var wg sync.WaitGroup
		for range 8 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				<-start
				for range 3000 {
					Relocalize("the posting does not state a language requirement", "match.filter.")
				}
			}()
		}
		wg.Add(1)
		go func() {
			defer wg.Done()
			<-start
			Relocalize("ilan dil koşulu belirtmiyor", "match.filter.")
		}()
		close(start)
		wg.Wait()
		return
	}
	for _, mode := range []string{"warm", "cold"} {
		failed, out := 0, ""
		for range 10 {
			cmd := exec.Command(os.Args[0], "-test.run=^TestR71AFirstReadsTogether$")
			cmd.Env = append(os.Environ(), "R71A_CHILD="+mode)
			if b, err := cmd.CombinedOutput(); err != nil {
				failed++
				out, _, _ = strings.Cut(string(b), "\n")
			}
		}
		if failed > 0 {
			t.Errorf("%s: %d of 10 processes died: %s", mode, failed, out)
		}
	}
}
