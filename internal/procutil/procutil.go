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

// KillTree makes the end of the command's context stop what the program has
// started too: the command-line providers are often a script around the real one.
func KillTree(cmd *exec.Cmd) *exec.Cmd {
	killTree(cmd)
	return cmd
}

// SelectInExplorer shows a file selected in its folder (Windows). Explorer only
// reads quotes around the path itself, while Go would quote the whole argument
// of a path with a space, so the command line is written by hand.
func SelectInExplorer(path string) *exec.Cmd {
	cmd := exec.Command("explorer.exe")
	setCmdLine(cmd, selectLine(path))
	return cmd
}

func selectLine(path string) string { return `explorer.exe /select,"` + path + `"` }
