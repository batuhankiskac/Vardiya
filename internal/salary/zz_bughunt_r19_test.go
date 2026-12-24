package salary

import (
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/speedtest"
)

// A source may put a whole posting in its pay field; it is parsed while the
// store's only connection is held, and again at every start when unreadable.
func TestBughuntR19LongText(t *testing.T) {
	text := strings.Repeat("2027 mezun 50.000 TL ", 5000)
	speedtest.Limit(t, 100, func() { Parse(text) })
}
