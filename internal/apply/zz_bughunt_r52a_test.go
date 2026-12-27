package apply

import "testing"

func TestR52RangeBelowZero(t *testing.T) {
	const line = "-20 to -80 °C freezers were in my care"
	if got := cleanLine(line); got != line {
		t.Errorf("%q", got)
	}
}
