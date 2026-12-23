package main

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// input returns a file holding text, as a piped standard input is.
func input(t *testing.T, text string) *os.File {
	t.Helper()
	path := filepath.Join(t.TempDir(), "stdin")
	if err := os.WriteFile(path, []byte(text), 0o600); err != nil {
		t.Fatal(err)
	}
	f, err := os.Open(path)
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = f.Close() })
	return f
}

func runWith(t *testing.T, stdin *os.File, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	status := run(context.Background(), args, stdin, &stdout, &stderr)
	return status, stdout.String(), stderr.String()
}

func TestCreatesTheFirstOwnerInTheAccountFile(t *testing.T) {
	accounts := filepath.Join(t.TempDir(), "panel", "accounts.json")
	// A piped standard input: the password is its one line, without a
	// prompt.
	status, stdout, stderr := runWith(t, input(t, "a long sample password\n"), "admin", "create", "alice", "--accounts", accounts)
	if status != 0 || !strings.Contains(stdout, `The Owner "alice" is created.`) || stderr != "" {
		t.Fatalf("got %d %q %q", status, stdout, stderr)
	}
	t.Setenv("SHIELDON_PANEL_ACCOUNTS", accounts)
	status, stdout, _ = runWith(t, input(t, ""), "admin", "list")
	if status != 0 || !strings.Contains(stdout, "alice     alice  Owner  off  never") {
		t.Fatalf("got %d %q", status, stdout)
	}
	data, _ := os.ReadFile(accounts)
	if !strings.Contains(string(data), `"password": "$pbkdf2-sha256$i=600000$`) || strings.Contains(string(data), "sample password") {
		t.Fatalf("the file holds %s", data)
	}
}

func TestNeedsToKnowWhereTheAccountsAre(t *testing.T) {
	t.Setenv("SHIELDON_PANEL_ACCOUNTS", "")
	t.Setenv("SHIELDON_DB_DRIVER", "")
	t.Setenv("SHIELDON_DB_PATH", "")
	status, _, stderr := runWith(t, input(t, ""), "admin", "list")
	if status != 1 || !strings.Contains(stderr, "Say where the accounts are: --config <file.json>, the SHIELDON_DB_* variables, or --accounts <file> (SHIELDON_PANEL_ACCOUNTS).") {
		t.Fatalf("got %d %q", status, stderr)
	}
}

func TestUsage(t *testing.T) {
	for _, c := range []struct {
		args   []string
		status int
		want   string
	}{
		{nil, 2, "shieldon admin <task>"},
		{nil, 2, "shieldon migrate [--config <file.json>]"},
		{[]string{"help"}, 0, "shieldon admin <task>"},
		{[]string{"-h"}, 0, "Usage:"},
		{[]string{"--help"}, 0, "Usage:"},
		{[]string{"serve"}, 2, `Error: unknown command "serve".`},
		{[]string{"admin"}, 2, "shieldon admin create <username>"},
	} {
		status, _, stderr := runWith(t, input(t, ""), c.args...)
		if status != c.status || !strings.Contains(stderr, c.want) {
			t.Errorf("%v: got %d %q", c.args, status, stderr)
		}
	}
}

// A terminal is a character device; /dev/null is one too, which stty
// refuses as it is no terminal: the command then refuses to ask.
func TestTurnsTheTerminalsEchoOff(t *testing.T) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Skip("no", os.DevNull)
	}
	defer null.Close()
	accounts := filepath.Join(t.TempDir(), "accounts.json")
	status, _, stderr := runWith(t, null, "admin", "create", "alice", "--accounts", accounts)
	if status != 1 || !strings.Contains(stderr, "The terminal's echo cannot be turned off") {
		t.Fatalf("got %d %q", status, stderr)
	}
}

func TestMainExitsWithTheStatus(t *testing.T) {
	saved, args := exit, os.Args
	t.Cleanup(func() { exit, os.Args = saved, args })
	got := -1
	exit = func(status int) { got = status }
	os.Args = []string{"shieldon", "help"}
	main()
	if got != 0 {
		t.Fatalf("got %d", got)
	}
}

// The configuration comes from --config and the environment: the file
// driver's directory, its accounts made by admin and read by the panel's
// store.
func TestMigratesAndManagesTheConfiguredStores(t *testing.T) {
	dir := filepath.Join(t.TempDir(), "shieldon")
	t.Setenv("SHIELDON_PANEL_ACCOUNTS", "")
	t.Setenv("SHIELDON_DB_DRIVER", "file")
	t.Setenv("SHIELDON_DB_PATH", dir)
	status, stdout, stderr := runWith(t, input(t, ""), "migrate")
	if status != 0 || !strings.HasPrefix(stdout, "The directory is ready (file): "+dir+".\nNote: driver file keeps") || stderr != "" {
		t.Fatalf("got %d %q %q", status, stdout, stderr)
	}
	status, stdout, stderr = runWith(t, input(t, "a long sample password\n"), "admin", "create", "alice")
	if status != 0 || !strings.Contains(stdout, `The Owner "alice" is created.`) {
		t.Fatalf("got %d %q %q", status, stdout, stderr)
	}
	if _, err := os.Stat(filepath.Join(dir, "panel-accounts.json")); err != nil {
		t.Fatal(err)
	}
	config := filepath.Join(t.TempDir(), "shieldon.json")
	_ = os.WriteFile(config, []byte(`{"database": {"driver": "mysql"}}`), 0o600)
	status, _, stderr = runWith(t, input(t, ""), "migrate", "--config", config)
	if status != 1 || !strings.Contains(stderr, "database.connection is required for driver mysql") ||
		!strings.Contains(stderr, "The shieldon command links no SQL driver: run setup.Command") {
		t.Fatalf("got %d %q", status, stderr)
	}
}
