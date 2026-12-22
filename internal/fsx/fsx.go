// Package fsx wraps the os calls that fail for a moment on Windows: a file that
// is open cannot be replaced or removed there, and one that is being replaced
// cannot be opened. Readers in this app, virus scanners and indexers hold files
// for milliseconds, so these calls wait for them. Elsewhere they are plain os
// calls.
package fsx

import (
	"os"
	"time"
)

// patience is how long a call waits before the error is taken as lasting.
var patience = 2 * time.Second

func retry(f func() error) error {
	start, pause := time.Now(), time.Millisecond
	for {
		err := f()
		if err == nil || !transient(err) || time.Since(start)+pause > patience {
			return err
		}
		time.Sleep(pause)
		pause = min(pause*2, 50*time.Millisecond)
	}
}

// ReadFile is os.ReadFile.
func ReadFile(name string) (b []byte, err error) {
	err = retry(func() error { b, err = os.ReadFile(name); return err })
	return b, err
}

// Open is os.Open.
func Open(name string) (f *os.File, err error) {
	err = retry(func() error { f, err = os.Open(name); return err })
	return f, err
}

// WriteFile is os.WriteFile.
func WriteFile(name string, data []byte, perm os.FileMode) error {
	return retry(func() error { return os.WriteFile(name, data, perm) })
}

// Rename is os.Rename.
func Rename(from, to string) error { return retry(func() error { return os.Rename(from, to) }) }

// Remove is os.Remove.
func Remove(name string) error { return retry(func() error { return os.Remove(name) }) }

// RemoveAll is os.RemoveAll.
func RemoveAll(path string) error { return retry(func() error { return os.RemoveAll(path) }) }
