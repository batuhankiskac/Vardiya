package emailimport

import (
	"context"
	"io"
	"net"
	"testing"
	"time"
)

// A server that greets but never answers STARTTLS held the check forever, also
// after it was cancelled, and with it every later check.
func TestBughuntR33DSilentServerEndsCheck(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			go func() {
				defer c.Close()
				_, _ = io.WriteString(c, "* OK ready\r\n")
				_, _ = io.Copy(io.Discard, c) // reads, says nothing
			}()
		}
	}()
	for _, sec := range []string{SecuritySTARTTLS, SecurityNone} {
		ctx, cancel := context.WithTimeout(context.Background(), 300*time.Millisecond)
		done := make(chan error, 1)
		go func() {
			_, err := FetchNew(ctx, IMAPConfig{Host: "127.0.0.1", Port: ln.Addr().(*net.TCPAddr).Port, Security: sec, Username: "u"}, "pw", IMAPState{})
			done <- err
		}()
		select {
		case err := <-done:
			if err == nil {
				t.Errorf("%s: no error", sec)
			}
		case <-time.After(5 * time.Second):
			t.Errorf("%s: the check goes on after it was cancelled", sec)
		}
		cancel()
	}
}
