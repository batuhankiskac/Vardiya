package clip

import (
	"bytes"
	"context"
	"net/http"
	"testing"
	"time"
)

// The popup of the extension closes with a click beside it, which aborts its request.
func TestH41PopupClosedWhileStoring(t *testing.T) {
	started, result := make(chan struct{}), make(chan error, 1)
	s, host, err := Start(0, "tok", func(ctx context.Context, _ Page) (Added, error) {
		close(started)
		select {
		case <-ctx.Done():
			result <- ctx.Err()
		case <-time.After(500 * time.Millisecond):
			result <- nil
		}
		return Added{}, nil
	})
	if err != nil {
		t.Fatal(err)
	}
	defer s.Stop()
	ctx, closePopup := context.WithCancel(t.Context())
	req, _ := http.NewRequestWithContext(ctx, "POST", "http://"+host+"/clip", bytes.NewReader([]byte(`{"url":"u","html":"h"}`)))
	req.Header.Set("Origin", "chrome-extension://x")
	req.Header.Set(TokenHeader, "tok")
	go func() { <-started; closePopup() }()
	_, _ = http.DefaultClient.Do(req)
	if err := <-result; err != nil {
		t.Fatalf("storing the page was cancelled: %v", err)
	}
}
