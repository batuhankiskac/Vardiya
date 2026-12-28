//go:build unix && !solaris && !illumos && !aix

package instance

import (
	"errors"
	"os"
	"syscall"
)

// lock tries to take f and reports whether another process has it.
func lock(f *os.File) (busy bool, err error) {
	for {
		err := syscall.Flock(int(f.Fd()), syscall.LOCK_EX|syscall.LOCK_NB)
		if errors.Is(err, syscall.EINTR) {
			continue
		}
		if errors.Is(err, syscall.EWOULDBLOCK) {
			return true, nil
		}
		return false, err
	}
}
