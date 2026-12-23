package appie

import (
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
)

func TestDoRequestErrorKinds(t *testing.T) {
	for _, tc := range []struct {
		status   int
		body     string
		want     error
		wantText string
	}{
		{401, `{"error":"invalid_token"}`, ErrNotAuthenticated, `API error: 401 {"error":"invalid_token"}`},
		{404, `gone`, nil, "API error: 404 gone"}, // such as a retired endpoint,
		{401, `{"code":"X","message":"log in"}`, ErrNotAuthenticated, "log in"},
		{500, `oops`, nil, "API error: 500 oops"},
	} {
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
			w.WriteHeader(tc.status)
			io.WriteString(w, tc.body) //nolint:errcheck
		}))
		err := New(WithBaseURL(srv.URL)).DoRequest(context.Background(), http.MethodGet, "/x", nil, nil)
		srv.Close()
		if err == nil || err.Error() != tc.wantText {
			t.Errorf("%d: got %v, want %s", tc.status, err, tc.wantText)
		}
		for _, kind := range []error{ErrNotAuthenticated, ErrNotFound} {
			if errors.Is(err, kind) != (kind == tc.want) {
				t.Errorf("%d: errors.Is(%v, %v) = %v", tc.status, err, kind, errors.Is(err, kind))
			}
		}
	}
	if !errors.Is(ErrOrderNotFound, ErrNotFound) {
		t.Error("ErrOrderNotFound is not an ErrNotFound")
	}
}

func TestNotFoundErrors(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/graphql" {
			w.WriteHeader(http.StatusNotFound)
			return
		}
		io.WriteString(w, `{"data":{"favoriteListV2":[{"id":"A","items":[{"id":"i","productId":1,"quantity":1}]}]}}`) //nolint:errcheck
	}))
	defer srv.Close()
	client := New(WithBaseURL(srv.URL))

	if _, err := client.GetOrderDetails(t.Context(), 7); !errors.Is(err, ErrOrderNotFound) {
		t.Errorf("unknown order: got %v", err)
	}
	if err := client.RemoveFromFavoriteList(t.Context(), "A", []int{999}); !errors.Is(err, ErrNotFound) {
		t.Errorf("product not in list: got %v", err)
	}
	if _, err := client.SearchProducts(t.Context(), "kaas", 1); err == nil || errors.Is(err, ErrNotFound) {
		t.Errorf("missing endpoint: got %v, want another error than ErrNotFound", err)
	}
}
