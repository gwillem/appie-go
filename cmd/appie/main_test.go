package main

import (
	"bytes"
	"path/filepath"
	"strings"
	"testing"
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
		{"order list --json", 1, "", notRun},
		{"order show 1 --json", 1, "", notRun},
		{"receipt list --json", 1, "", notRun},
		{"receipt show x --json", 1, "", notRun},
		{"shoplist list --json", 1, "", notRun},
		{"shoplist show a --json", 1, "", notRun},
		{"product search kaas --json", 1, "", notRun},
		{"koopje list --postcode 3521GZ --json", 1, "", notRun},
		{"order add 1 2 --json", 1, "", "unknown flag `json'"},

		// Valid commands reach their handler.
		{"order list -n 3", 1, "", notRun},
		{"order list --limit 3", 1, "", notRun},
		{"receipt list --limit 3", 1, "", notRun},
		{"receipt download x", 1, "", notRun},
		{"koopje list --postcode 3521GZ", 1, "", notRun},
		{"product search kaas", 1, "", notRun},
		{"shoplist list", 1, "", notRun},
		{"shoplist show a", 1, "", notRun},
		{"shoplist remove a 1", 1, "", notRun},
	}
	for _, tt := range tests {
		t.Run(tt.args, func(t *testing.T) {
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
