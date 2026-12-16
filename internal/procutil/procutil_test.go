package procutil

import (
	"os/exec"
	"testing"
)

func TestQuietReturnsSameCmd(t *testing.T) {
	cmd := exec.Command("x")
	if Quiet(cmd) != cmd {
		t.Fatal("Quiet must return its argument")
	}
}
