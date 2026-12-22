package pipeline

import (
	"context"
	"strings"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/emailimport"
	"github.com/batuhankiskac/vardiya/internal/i18n"
	"github.com/batuhankiskac/vardiya/internal/store"
)

func TestBughuntR16BUntitledEmailJobInEnglish(t *testing.T) {
	defer i18n.SetCurrent(i18n.Current())
	i18n.SetCurrent(i18n.EN)
	st, err := store.Open(t.TempDir() + "/v.db")
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	res, err := New(st, nil).AddEmailJob(context.Background(), nil, emailimport.Candidate{URL: "https://www.linkedin.com/jobs/view/4012345678/"})
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(res.Title, "ilan") {
		t.Fatalf("English UI stored the title %q", res.Title)
	}
}
