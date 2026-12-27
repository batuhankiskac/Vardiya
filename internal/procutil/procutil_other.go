//go:build !windows

package procutil

import (
	"os/exec"
	"syscall"
)

func quiet(*exec.Cmd) {}

func killTree(cmd *exec.Cmd) {
	if cmd.SysProcAttr == nil {
		cmd.SysProcAttr = &syscall.SysProcAttr{}
	}
	cmd.SysProcAttr.Setpgid = true
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
}

func setCmdLine(*exec.Cmd, string) {}
