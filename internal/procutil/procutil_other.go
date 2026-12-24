//go:build !windows

package procutil

import "os/exec"

func quiet(*exec.Cmd) {}

func setCmdLine(*exec.Cmd, string) {}
