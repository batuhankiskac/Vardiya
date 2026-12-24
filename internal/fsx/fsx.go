// Package fsx wraps the os calls that fail for a moment on Windows: a file that
// is open cannot be replaced or removed there, and one that is being replaced
// cannot be opened, or is missing for a moment. Virus scanners and indexers hold
// files for milliseconds, so these calls wait for them. Among themselves they
// take turns: no reader here finds a file missing that is only being replaced.
package fsx

import (
	"os"
	"sync"
	"time"
)

// mu is held for one call each, never while waiting.
var mu sync.RWMutex

func reading(f func() error) error  { mu.RLock(); defer mu.RUnlock(); return f() }
func changing(f func() error) error { mu.Lock(); defer mu.Unlock(); return f() }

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
	err = retry(func() error { return reading(func() error { b, err = os.ReadFile(name); return err }) })
	return b, err
}

// Open is os.Open.
func Open(name string) (f *os.File, err error) {
	err = retry(func() error { return reading(func() error { f, err = os.Open(name); return err }) })
	return f, err
}

// Lstat is os.Lstat.
func Lstat(name string) (st os.FileInfo, err error) {
	err = reading(func() error { st, err = os.Lstat(name); return err })
	return st, err
}

// PrivateDir creates dir for this user only and closes one that others on this
// computer can read: it holds CVs, notes and the database.
func PrivateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return err
	}
	if st, err := os.Stat(dir); err == nil && st.Mode().Perm()&0o077 != 0 {
		_ = os.Chmod(dir, 0o700) // a disk without permissions must not stop the app
	}
	return nil
}

// WriteFile is os.WriteFile.
func WriteFile(name string, data []byte, perm os.FileMode) error {
	return retry(func() error { return changing(func() error { return os.WriteFile(name, data, perm) }) })
}

// Rename is os.Rename.
func Rename(from, to string) error {
	return retry(func() error { return changing(func() error { return os.Rename(from, to) }) })
}

// Remove is os.Remove.
func Remove(name string) error {
	return retry(func() error { return changing(func() error { return os.Remove(name) }) })
}

// RemoveAll is os.RemoveAll; it does not take turns, a large folder takes long.
func RemoveAll(path string) error { return retry(func() error { return os.RemoveAll(path) }) }
