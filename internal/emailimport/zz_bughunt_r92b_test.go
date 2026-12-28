package emailimport

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"strings"
	"testing"

	"github.com/emersion/go-imap/v2"
)

// r92bServer answers every LOGIN with reply; "" closes the connection.
func r92bServer(t *testing.T, greeting, reply string) int {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { ln.Close() })
	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			fmt.Fprint(c, greeting+"\r\n")
			sc := bufio.NewScanner(c)
			for strings.HasPrefix(greeting, "* OK") && sc.Scan() {
				tag, rest, _ := strings.Cut(sc.Text(), " ")
				if !strings.HasPrefix(rest, "LOGIN") {
					fmt.Fprintf(c, "%s OK done\r\n", tag)
					continue
				}
				if reply == "" {
					break
				}
				fmt.Fprint(c, strings.ReplaceAll(reply, "TAG", tag)+"\r\n")
			}
			c.Close()
		}
	}()
	return ln.Addr().(*net.TCPAddr).Port
}

// A server that is down is no wrong password: nobody should make a new app password for it.
func TestBughuntR92BOutageIsNoWrongPassword(t *testing.T) {
	const ok = "* OK [CAPABILITY IMAP4rev1] ready"
	for _, c := range []struct {
		name, greeting, reply string
		password              bool
	}{
		{"wrong password", ok, "TAG NO [AUTHENTICATIONFAILED] Invalid credentials (Failure)", true},
		{"wrong password without a code", ok, "TAG NO LOGIN failed", true},
		{"unavailable", ok, "TAG NO [UNAVAILABLE] Temporary problem, please try again", false},
		{"connection lost", ok, "", false},
		{"too many connections", "* BYE Too many connections", "", false},
	} {
		t.Run(c.name, func(t *testing.T) {
			cfg := IMAPConfig{Host: "127.0.0.1", Port: r92bServer(t, c.greeting, c.reply), Security: SecurityNone, Username: "ben@example.com"}
			_, err := FetchNew(context.Background(), cfg, "app-sifre", IMAPState{})
			if err == nil {
				t.Fatal("no error")
			}
			if got := strings.Contains(err.Error(), "uygulama şifresi"); got != c.password {
				t.Errorf("blames the app password = %v, want %v: %v", got, c.password, err)
			}
		})
	}
}

// Control: folders with Turkish names are read.
func TestBughuntR92BTurkishFolder(t *testing.T) {
	user, port := startServer(t)
	for _, f := range []string{"İş ilanları", "Gelen Kutusu/İş & Başvuru"} {
		if err := user.Create(f, nil); err != nil {
			t.Fatal(err)
		}
		raw := msg("Kariyer.net <bilgi@mail.kariyer.net>", "A", "y")
		if _, err := user.Append(f, &literal{strings.NewReader(string(raw)), int64(len(raw))}, &imap.AppendOptions{}); err != nil {
			t.Fatal(err)
		}
		r, err := FetchNew(context.Background(), IMAPConfig{Host: "127.0.0.1", Port: port, Security: SecurityNone, Username: "ben@example.com", Folder: f}, "app-sifre", IMAPState{})
		if err != nil || len(r.Messages) != 1 {
			t.Errorf("%s: %d messages, %v", f, len(r.Messages), err)
		}
	}
}
