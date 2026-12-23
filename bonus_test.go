package appie

import (
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

func TestGetBonusProductsSkipsFailingCategory(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body := `{"bonusGroupOrProducts": [{"product": {"webshopId": 1, "title": "` + r.URL.Query().Get("category") + `"}}]}`
		if strings.HasSuffix(r.URL.Path, "/metadata") {
			body = `{"periods": [{"tabs": [{"urlMetadataList": [
				{"bonusType": "NATIONAL", "description": "Zuivel"},
				{"bonusType": "NATIONAL", "description": "Sport"},
				{"bonusType": "NATIONAL", "description": "Koffie"}]}]}]}`
		} else if r.URL.Query().Get("category") == "Sport" {
			w.WriteHeader(http.StatusFailedDependency)
			body = `Failed dependency`
		}
		if _, err := w.Write([]byte(body)); err != nil {
			t.Error(err)
		}
	}))
	defer srv.Close()

	products, err := New(WithBaseURL(srv.URL)).GetBonusProducts(t.Context())
	if err == nil || !strings.Contains(err.Error(), "Sport") {
		t.Errorf("got error %v, want one naming the failed category", err)
	}
	var titles []string
	for _, p := range products {
		titles = append(titles, p.Title)
	}
	if got := strings.Join(titles, ","); got != "Zuivel,Koffie" {
		t.Errorf("got products %q, want those of the other categories", got)
	}
}
