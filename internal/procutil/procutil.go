// Package procutil holds small cross-platform helpers for child processes.
package procutil

import "os/exec"

// Quiet stops a child process from flashing a console window. On Windows the
// GUI build (-H windowsgui) has no console, so every spawned typst/claude/
// pdftotext would otherwise open its own. It is a no-op elsewhere.
func Quiet(cmd *exec.Cmd) *exec.Cmd {
	quiet(cmd)
	return cmd
}
