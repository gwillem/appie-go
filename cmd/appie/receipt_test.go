package main

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	appie "github.com/gwillem/appie-go"
)

func TestDeleteReceipt(t *testing.T) {
	for _, tc := range []struct {
		name, id, input string
		yes, terminal   bool
		code            int // of the returned error, 0 for none
		wantErr         string
		deleted         bool
	}{
		{name: "confirmed", id: "known", input: "y\n", terminal: true, deleted: true},
		{name: "declined", id: "known", input: "n\n", terminal: true, code: 1, wantErr: "not deleted"},
		{name: "default is no", id: "known", input: "\n", terminal: true, code: 1, wantErr: "not deleted"},
		{name: "end of input", id: "known", terminal: true, code: 1, wantErr: "not deleted"},
		{name: "no terminal", id: "known", input: "y\n", code: 1, wantErr: "--yes"},
		{name: "yes flag", id: "known", yes: true, deleted: true},
		{name: "unknown receipt", id: "nope", yes: true, code: 3, wantErr: "not found"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			var deleted bool
			client := deleteServer(t, &deleted)
			var prompt bytes.Buffer
			err := deleteReceipt(t.Context(), client, tc.id, tc.yes, tc.terminal, strings.NewReader(tc.input), &prompt)
			switch {
			case tc.code == 0 && err != nil:
				t.Fatal(err)
			case tc.code != 0 && (err == nil || exitCode(err) != tc.code || !strings.Contains(err.Error(), tc.wantErr)):
				t.Errorf("got error %v, want %q with exit code %d", err, tc.wantErr, tc.code)
			}
			if deleted != tc.deleted {
				t.Errorf("deleted = %v, want %v", deleted, tc.deleted)
			}
			if asked := strings.Contains(prompt.String(), "2025-01-15T14:30:00, 42.50"); asked != (tc.terminal && !tc.yes) {
				t.Errorf("unexpected prompt %q", prompt.String())
			}
		})
	}
}

// Ctrl-C only cancels the context, so the prompt must not keep waiting for input.
func TestDeleteReceiptInterrupted(t *testing.T) {
	var deleted bool
	client := deleteServer(t, &deleted)
	ctx, cancel := context.WithCancel(t.Context())
	stdin, w := io.Pipe()
	defer w.Close() //nolint:errcheck
	err := deleteReceipt(ctx, client, "known", false, true, stdin, writerFunc(func(p []byte) (int, error) {
		cancel()
		return len(p), nil
	}))
	if !errors.Is(err, context.Canceled) || deleted {
		t.Errorf("got error %v, deleted = %v", err, deleted)
	}
}

type writerFunc func([]byte) (int, error)

func (f writerFunc) Write(p []byte) (int, error) { return f(p) }

func deleteServer(t *testing.T, deleted *bool) *appie.Client {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		body, err := io.ReadAll(r.Body)
		if err != nil {
			t.Error(err)
		}
		resp := `{"data":{"posReceiptsPage":{"posReceipts":[{"id":"known","dateTime":"2025-01-15T14:30:00.000Z","totalAmount":{"amount":42.5}}]}}}`
		if bytes.Contains(body, []byte("posReceiptsDelete")) {
			*deleted = true
			resp = `{"data":{"posReceiptsDelete":{"status":"SUCCESS"}}}`
		}
		io.WriteString(w, resp) //nolint:errcheck
	}))
	t.Cleanup(srv.Close)
	return appie.New(appie.WithBaseURL(srv.URL))
}
