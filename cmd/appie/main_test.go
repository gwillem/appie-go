package main

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	appie "github.com/gwillem/appie-go"
)

// TestRunCommandLine covers command lines that must be answered without a network
// call. The config path does not exist, so a command that does run fails with
// "not authenticated".
func TestRunCommandLine(t *testing.T) {
	const notRun = "not authenticated"
	tests := []struct {
		args   string
		code   int
		stdout string
		stderr string
	}{
		// A bare tool or noun shows the available commands.
		{"", 0, "Available commands:", ""},
		{"order", 0, "remove", ""},
		{"receipt", 0, "download", ""},
		{"shoplist", 0, "remove", ""},
		{"order --help", 0, "Available commands:", ""},

		// A bare ID gets a hint.
		{"order 123", 1, "", "did you mean: appie order show 123"},
		{"receipt TXN-1", 1, "", "did you mean: appie receipt show TXN-1"},
		{"shoplist a1b2-c3", 1, "", "did you mean: appie shoplist show a1b2-c3"},

		// Typos and prefixes are errors that name the valid commands.
		{"order lsit", 1, "", "add, list, remove or show"},
		{"order sh 123", 1, "", "add, list, remove or show"},

		// Leftover words are errors.
		{"order list foo", 1, "", `unexpected argument "foo"`},
		{"receipt list foo", 1, "", `unexpected argument "foo"`},
		{"shoplist list foo", 1, "", `unexpected argument "foo"`},
		{"login foo", 1, "", `unexpected argument "foo"`},

		// Old names are gone.
		{"list", 1, "", "Unknown command `list'"},
		{"shoplist rm a 1", 1, "", "Unknown command `rm'"},
		{"receipt pdf x", 1, "", "Unknown command `pdf'"},

		{"koopjes 3521GZ", 1, "", "Unknown command `koopjes'"},
		{"koopje list 3521GZ --postcode 3521GZ", 1, "", `unexpected argument "3521GZ"`},
		{"koopje list", 1, "", "--postcode"},

		{"search kaas", 1, "", "Unknown command `search'"},
		{"product search oude kaas", 1, "", `unexpected argument "kaas"`},

		// Read commands take --json, other commands do not.
		{"order list --json", 4, "", notRun},
		{"order show 1 --json", 4, "", notRun},
		{"receipt list --json", 4, "", notRun},
		{"receipt show x --json", 4, "", notRun},
		{"shoplist list --json", 4, "", notRun},
		{"shoplist show a --json", 4, "", notRun},
		{"product search kaas --json", 4, "", notRun},
		{"koopje list --postcode 3521GZ --json", 4, "", notRun},
		{"order add 1 2 --json", 1, "", "unknown flag `json'"},

		// Replaced flags and invalid limits.
		{"order list --closed", 1, "", "unknown flag `closed'"},
		{"order list --open", 1, "", "unknown flag `open'"},
		{"order list --status closed --all", 1, "", "mutually exclusive"},
		{"order list --status foo", 1, "", "open or closed"},
		{"order add 1 2 -n 3", 1, "", "unknown flag `n'"},
		{"shoplist add a 2 -n 3", 1, "", "unknown flag `n'"},
		{"order list -n 0", 1, "", "must be at least 1"},
		{"receipt list --limit=-1", 1, "", "must be at least 1"},
		{"product search kaas -n x", 1, "", "must be at least 1"},

		// Valid commands reach their handler.
		{"order list --status closed -n 3", 4, "", notRun},
		{"order list --all", 4, "", "appie login"},
		{"order add 1 2 -q 3", 4, "", notRun},
		{"shoplist add a 2 --quantity 3", 4, "", notRun},
		{"order list -n 3", 4, "", notRun},
		{"order list --limit 3", 4, "", notRun},
		{"receipt list --limit 3", 4, "", notRun},
		{"receipt download x", 4, "", notRun},
		{"receipt delete x", 4, "", notRun},
		{"receipt delete x -y", 4, "", notRun},
		{"receipt delete", 1, "", "transaction-id"},
		{"koopje list --postcode 3521GZ", 4, "", notRun},
		{"product search kaas", 4, "", notRun},
		{"shoplist list", 4, "", notRun},
		{"shoplist show a", 4, "", notRun},
		{"shoplist remove a 1", 4, "", notRun},
	}
	defaults := globalOpts
	defer func() { globalOpts = defaults }()
	for _, tt := range tests {
		t.Run(tt.args, func(t *testing.T) {
			globalOpts = defaults // flags of the previous case stay set
			var stdout, stderr bytes.Buffer
			args := append([]string{"--config", filepath.Join(t.TempDir(), "config.json")}, strings.Fields(tt.args)...)
			if code := run(args, &stdout, &stderr); code != tt.code {
				t.Errorf("exit code %d, want %d", code, tt.code)
			}
			for _, c := range []struct{ name, got, want string }{
				{"stdout", stdout.String(), tt.stdout},
				{"stderr", stderr.String(), tt.stderr},
			} {
				if !strings.Contains(c.got, c.want) || (c.want == "" && c.got != "") {
					t.Errorf("%s = %q, want %q", c.name, c.got, c.want)
				}
			}
		})
	}
}

func TestExitCode(t *testing.T) {
	_, listErr := findList(nil, "a")
	orderErr := changeOrder(t.Context(), io.Discard, nil, nil, 1, nil)
	for _, tt := range []struct {
		err  error
		want int
	}{
		{errors.New("x"), 1},
		{fmt.Errorf("get: %w", appie.ErrNotFound), 3},
		{fmt.Errorf("get: %w", appie.ErrOrderNotFound), 3},
		{listErr, 3},
		{orderErr, 3},
		{fmt.Errorf("get: %w", appie.ErrNotAuthenticated), 4},
	} {
		if got := exitCode(tt.err); got != tt.want {
			t.Errorf("%v: got %d, want %d", tt.err, got, tt.want)
		}
	}
}

func TestLimitTo(t *testing.T) {
	for _, tt := range []struct {
		items, limit, want int
		notice             bool
	}{{3, 2, 2, true}, {2, 2, 2, false}, {0, 2, 0, false}} {
		var stderr bytes.Buffer
		got, notice := limitTo(&stderr, make([]int, tt.items), limitFlag(tt.limit))
		notice()
		if len(got) != tt.want || strings.Contains(stderr.String(), "--limit") != tt.notice {
			t.Errorf("%+v: got %d items, stderr %q", tt, len(got), stderr.String())
		}
	}
}

// AH does not say why a receipt request fails, so an unknown ID is found by
// looking in the list.
func TestReceiptError(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		io.WriteString(w, `{"data":{"posReceiptsPage":{"posReceipts":[{"id":"known"}]}}}`) //nolint:errcheck
	}))
	defer srv.Close()
	client := appie.New(appie.WithBaseURL(srv.URL))

	failed := errors.New("redacted")
	if err := receiptError(t.Context(), client, "known", failed); err != failed {
		t.Errorf("known receipt: got %v", err)
	}
	if err := receiptError(t.Context(), client, "nope", failed); exitCode(err) != 3 {
		t.Errorf("unknown receipt: got %v", err)
	}
	srv.Close()
	if err := receiptError(t.Context(), client, "nope", failed); err != failed {
		t.Errorf("list unavailable: got %v", err)
	}
}
