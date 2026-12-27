package webfetch

import (
	"context"
	"errors"
	"net"
	"testing"
	"time"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestR45DialFallback(t *testing.T) {
	for name, ips := range map[string][]net.IP{
		"control: working address first": {net.ParseIP("93.184.216.34"), net.ParseIP("2606:2800:220:1::1")},
		"IPv6 without a route first":     {net.ParseIP("2606:2800:220:1::1"), net.ParseIP("93.184.216.34")},
	} {
		g := &dialGuard{lookup: func(context.Context, string) ([]net.IP, error) { return ips, nil },
			dial: func(_ context.Context, _, addr string) (net.Conn, error) {
				if addr != "93.184.216.34:443" {
					return nil, errors.New("connect: no route to host")
				}
				c, _ := net.Pipe()
				return c, nil
			}}
		c, err := g.DialContext(context.Background(), "tcp", "jobs.example.com:443")
		if err != nil {
			t.Errorf("%s: %v", name, err)
			continue
		}
		c.Close()
	}
}

func TestR45SilentAddress(t *testing.T) {
	g := &dialGuard{lookup: func(context.Context, string) ([]net.IP, error) {
		return []net.IP{net.ParseIP("2606:2800:220:1::1"), net.ParseIP("93.184.216.34")}, nil
	}, dial: func(ctx context.Context, _, addr string) (net.Conn, error) {
		if addr != "93.184.216.34:443" {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		c, _ := net.Pipe()
		return c, nil
	}}
	at := time.Now()
	if _, err := g.DialContext(t.Context(), "tcp", "jobs.example.com:443"); err != nil || time.Since(at) > 5*time.Second {
		t.Errorf("%v after %v", err, time.Since(at))
	}
}

func TestR45EmploymentWords(t *testing.T) {
	for in, want := range map[string]model.EmploymentType{"FULL_TIME": model.EmploymentFullTime, "Full-time": model.EmploymentFullTime, "FULLTIME": model.EmploymentFullTime,
		"Part time": model.EmploymentPartTime, "INTERN": model.EmploymentInternship, "OTHER": "", "INTERNATIONAL": ""} {
		if got := employmentHint([]string{in}); got != want {
			t.Errorf("%s: %q, want %q", in, got, want)
		}
	}
}
