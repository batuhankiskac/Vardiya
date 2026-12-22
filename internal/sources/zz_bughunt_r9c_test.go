package sources

import (
	"context"
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/batuhankiskac/vardiya/internal/model"
)

func TestBughuntR9CSecretCVAllPagesMissing(t *testing.T) {
	srv := httptest.NewServer(http.NotFoundHandler())
	defer srv.Close()
	res, err := (&SecretCV{BaseURL: srv.URL}).Fetch(context.Background(), srv.Client(), Request{Company: model.Company{Queries: []string{"is-ilanlari/ankara", "is-ilanlari/izmir"}}})
	if err == nil {
		t.Errorf("every listing page answered 404, but the fetch succeeded with %d jobs", len(res.Jobs))
	}
}
