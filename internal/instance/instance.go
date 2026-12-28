// Package instance keeps a second copy of the app off a data folder that is in use. Two
// copies would send the same work to the AI twice, and a restore or reset that waits for the
// next start would replace the database under the first one.
package instance

import (
	"net"
	"os"
	"path/filepath"
	"time"
)

const (
	lockName   = "instance.lock"
	socketName = "instance.sock"
)

// patience is how long a start waits for a copy that holds the folder and does not answer:
// one that is closing lets go of it, one that is starting answers soon.
var patience = 20 * time.Second

// Claim takes the data folder for this process and reports whether it is free. The lock ends
// with the process, however that ends. When another copy holds the folder it is asked to show
// its window. show is called for such a request; it returns false when there is no window (yet).
//
// Where locks do not work (some network folders) the app starts as if it were alone.
func Claim(dir string, show func() bool) bool {
	f, err := os.OpenFile(filepath.Join(dir, lockName), os.O_RDWR|os.O_CREATE, 0o600)
	if err != nil {
		return true
	}
	for end := time.Now().Add(patience); ; time.Sleep(200 * time.Millisecond) {
		busy, err := lock(f)
		if err != nil {
			f.Close()
			return true
		}
		if !busy {
			held = append(held, f) // open as long as the process runs
			go answer(filepath.Join(dir, socketName), show)
			return true
		}
		if ask(filepath.Join(dir, socketName)) || time.Now().After(end) {
			f.Close()
			return false
		}
	}
}

var held []*os.File

// answer serves the starts that follow.
func answer(path string, show func() bool) {
	_ = os.Remove(path) // left behind by a crash: the lock is ours
	l, err := net.Listen("unix", path)
	if err != nil {
		return // a very long path; the second start ends without showing the window
	}
	for {
		c, err := l.Accept()
		if err != nil {
			return
		}
		if show() {
			_, _ = c.Write([]byte{'y'})
		}
		c.Close()
	}
}

// ask reports whether the copy that holds the folder has shown its window.
func ask(path string) bool {
	c, err := net.DialTimeout("unix", path, time.Second)
	if err != nil {
		return false
	}
	defer c.Close()
	_ = c.SetReadDeadline(time.Now().Add(3 * time.Second))
	n, _ := c.Read(make([]byte, 1))
	return n == 1
}
