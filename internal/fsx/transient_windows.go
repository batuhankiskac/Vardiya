package fsx

import (
	"errors"
	"syscall"
)

const (
	errSharingViolation = syscall.Errno(32)
	errLockViolation    = syscall.Errno(33)
)

// transient errors go away once the other handle is closed. Replacing or
// opening a file at the wrong moment also reports "access denied".
var transient = func(err error) bool {
	return errors.Is(err, errSharingViolation) || errors.Is(err, errLockViolation) || errors.Is(err, syscall.ERROR_ACCESS_DENIED)
}
