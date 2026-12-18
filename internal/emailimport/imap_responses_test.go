package emailimport

import (
	"context"
	"strings"
	"testing"
)

func TestFetchResponsesIsUnfilteredAndIncremental(t *testing.T) {
	user, port := startServer(t)
	appendMsg(t, user, msg("LinkedIn <jobalerts-noreply@linkedin.com>", "Alert", "https://www.linkedin.com/jobs/view/3912345678/"))
	appendMsg(t, user, msg("Friend <friend@gmail.com>", "Hello", "not a job alert"))
	appendMsg(t, user, msg("Acme HR <hr@acme.com>", "Interview invitation", "We invite you to an interview."))

	cfg := IMAPConfig{Host: "127.0.0.1", Port: port, Security: SecurityNone, Username: "ben@example.com"}
	ctx := context.Background()

	// FetchNew keeps its sender filter: only the job-board alert.
	alerts, err := FetchNew(ctx, cfg, "app-sifre", IMAPState{})
	if err != nil || len(alerts.Messages) != 1 {
		t.Fatalf("FetchNew: %d messages err=%v, want 1", len(alerts.Messages), err)
	}
	// FetchResponses scans the whole folder, including the employer reply.
	res, err := FetchResponses(ctx, cfg, "app-sifre", IMAPState{})
	if err != nil {
		t.Fatal(err)
	}
	if len(res.Messages) != 3 {
		t.Fatalf("FetchResponses: %d messages, want 3", len(res.Messages))
	}
	if !strings.Contains(string(res.Messages[0]), "Alert") || !strings.Contains(string(res.Messages[2]), "Interview invitation") {
		t.Errorf("order/content: %q ... %q", res.Messages[0], res.Messages[2])
	}
	if res.State.LastUID < 3 || res.State.UIDValidity == 0 {
		t.Errorf("state not advanced: %+v", res.State)
	}

	again, err := FetchResponses(ctx, cfg, "app-sifre", res.State)
	if err != nil || len(again.Messages) != 0 {
		t.Fatalf("second check: %d messages err=%v, want none", len(again.Messages), err)
	}
	appendMsg(t, user, msg("Globex HR <hr@globex.com>", "İş teklifi", "teklif"))
	third, err := FetchResponses(ctx, cfg, "app-sifre", again.State)
	if err != nil || len(third.Messages) != 1 || !strings.Contains(string(third.Messages[0]), "teklif") {
		t.Fatalf("third check: %d err=%v", len(third.Messages), err)
	}
}
