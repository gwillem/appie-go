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
		{404, `gone`, ErrNotFound, "API error: 404 gone"},
		{404, `{"code":"X","message":"no such order"}`, ErrNotFound, "no such order"},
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
