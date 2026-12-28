//go:build !unix || solaris || illumos || aix

package instance

import (
	"errors"
	"os"
)

// On Windows Wails keeps the app single (see singleInstance in main.go).
func lock(*os.File) (bool, error) { return false, errors.ErrUnsupported }
