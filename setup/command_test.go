package setup

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/auth"
	"github.com/terrylinooo/shieldon.go/enums"
)

// runCommand runs c with args, the password on standard input.
func runCommand(t *testing.T, c Command, stdin string, args ...string) (int, string, string) {
	t.Helper()
	var stdout, stderr bytes.Buffer
	c.Stdin, c.Stdout, c.Stderr = strings.NewReader(stdin), &stdout, &stderr
	if c.Getenv == nil {
		c.Getenv = env(nil)
	}
	status := c.Run(context.Background(), args)
	return status, stdout.String(), stderr.String()
}

func TestTheCommandsUsage(t *testing.T) {
	for _, c := range []struct {
		args   []string
		status int
		want   string
	}{
		{nil, 2, "  myapp migrate [--config <file.json>]   create the tables the configured stores need\n"},
		{[]string{"help"}, 0, "myapp admin -h for the tasks"},
		{[]string{"--help"}, 0, "Usage:"},
		{[]string{"serve"}, 2, "Error: unknown command \"serve\".\n\nShieldon's command line."},
		{[]string{"migrate", "-h"}, 0, "Idempotent: run it on each deploy."},
		{[]string{"migrate", "--nope"}, 2, "flag provided but not defined: -nope"},
		{[]string{"migrate", "now"}, 2, "Error: unexpected arguments: now."},
		{[]string{"admin"}, 2, "myapp admin create <username>"},
	} {
		status, _, stderr := runCommand(t, Command{Name: "myapp"}, "", c.args...)
		if status != c.status || !strings.Contains(stderr, c.want) {
			t.Errorf("%v: got %d %q", c.args, status, stderr)
		}
	}
	if _, _, stderr := runCommand(t, Command{}, ""); !strings.Contains(stderr, "shieldon migrate") {
		t.Errorf("got %q", stderr)
	}
}

// fileNote is what migrate says of driver file's volatile stores.
const fileNote = "Note: driver file keeps the panel's accounts, the counters and the sessions there; the rules, logs, settings, edge state and the panel's audit log stay in memory, so the bans are lost at a restart (give them a SQL database where that matters).\n"

func TestMigratesTheConfiguredDatabase(t *testing.T) {
	// The memory driver: nothing to do.
	status, stdout, _ := runCommand(t, Command{Getenv: env(map[string]string{EnvDatabaseDriver: "memory"})}, "", "migrate")
	if status != 0 || stdout != "Nothing to create: driver memory keeps everything in this process.\n" {
		t.Fatalf("got %d %q", status, stdout)
	}
	// A file driver from the --config file, the environment beneath it.
	dir := filepath.Join(t.TempDir(), "shieldon")
	config := filepath.Join(t.TempDir(), "shieldon.json")
	_ = os.WriteFile(config, []byte(`{"database": {"driver": "file"}}`), 0o600)
	status, stdout, stderr := runCommand(t, Command{Getenv: env(map[string]string{EnvDatabaseDriver: "memory", EnvDatabasePath: dir})}, "",
		"migrate", "--config", config)
	if status != 0 || stdout != "The directory is ready (file): "+dir+".\n"+fileNote || stderr != "" {
		t.Fatalf("got %d %q %q", status, stdout, stderr)
	}
	// The app's configuration, with its connection.
	app := sqliteConfig(t)
	status, stdout, _ = runCommand(t, Command{Config: &app}, "", "migrate")
	if status != 0 || stdout != "The tables are ready (sqlite): "+strings.Join(prefixed("shieldon_"), ", ")+".\n" {
		t.Fatalf("got %d %q", status, stdout)
	}
	// os.Getenv without Getenv.
	t.Setenv(EnvDatabaseDriver, "memory")
	var out bytes.Buffer
	if status := (&Command{Stdout: &out, Stderr: &out}).Run(context.Background(), []string{"migrate"}); status != 0 || !strings.Contains(out.String(), "Nothing to create") {
		t.Fatalf("got %d %q", status, out.String())
	}
}

func TestTheMigrationsRefusals(t *testing.T) {
	app := sqliteConfig(t)
	broken := filepath.Join(t.TempDir(), "broken.json")
	_ = os.WriteFile(broken, []byte(`{"database": {"dsn": "x"}}`), 0o600)
	blocker := filepath.Join(t.TempDir(), "file")
	_ = os.WriteFile(blocker, nil, 0o600)
	for _, c := range []struct {
		name    string
		command Command
		args    []string
		want    string
	}{
		{"no driver", Command{}, nil, "Error: database.driver is required"},
		{"a --config the app gives", Command{Config: &app}, []string{"--config", broken}, "Error: The app gives this command its configuration: leave out --config."},
		{"an unreadable file", Command{}, []string{"--config", filepath.Join(blocker, "x.json")}, "Error: open "},
		{"a refused file", Command{}, []string{"--config", broken}, "Error: " + broken + `: Unknown configuration key "database.dsn".`},
		{"a refused variable", Command{Getenv: env(map[string]string{EnvPanelSessionMinutes: "x"})}, nil, "SHIELDON_PANEL_SESSION_MINUTES"},
		{"no connection", Command{Getenv: env(map[string]string{EnvDatabaseDriver: "pgsql"})}, nil,
			"Error: database.connection is required for driver pgsql (SHIELDON_DB_DRIVER): the app's *sql.DB, opened with the database/sql driver it imports (this module ships none). " +
				"The shieldon command links no SQL driver: run setup.Command from a program of the app's, which gives it the connection (README, \"Choosing the storage\")."},
		{"a directory that cannot be made", Command{Getenv: env(map[string]string{EnvDatabaseDriver: "file", EnvDatabasePath: filepath.Join(blocker, "d"),
			EnvCountersDriver: "memory", EnvPanelSessionsDriver: "memory"})}, nil, "Error: mkdir "},
	} {
		t.Run(c.name, func(t *testing.T) {
			status, stdout, stderr := runCommand(t, c.command, "", append([]string{"migrate"}, c.args...)...)
			if status != 1 || stdout != "" || !strings.Contains(stderr, c.want) {
				t.Fatalf("got %d %q %q", status, stdout, stderr)
			}
		})
	}
}

func TestManagesTheConfiguredAccounts(t *testing.T) {
	// The app's SQLite database, and its own hasher.
	app := sqliteConfig(t)
	app.Panel.Hasher = &auth.PasswordHasher{Iterations: 1000}
	if status, _, stderr := runCommand(t, Command{Config: &app}, "", "migrate"); status != 0 {
		t.Fatal(stderr)
	}
	status, stdout, stderr := runCommand(t, Command{Config: &app, Name: "myapp"}, "a long sample password\n", "admin", "create", "alice")
	if status != 0 || !strings.Contains(stdout, `The Owner "alice" is created.`) {
		t.Fatalf("got %d %q %q", status, stdout, stderr)
	}
	s := build(t, app)
	alice, found, _ := s.Accounts.FindByUsername(t.Context(), "alice")
	if !found || alice.Role != enums.RoleOwner || !strings.HasPrefix(alice.PasswordHash, "$pbkdf2-sha256$i=1000$") {
		t.Fatalf("got %+v", alice)
	}
	// The file driver from the environment.
	dir := t.TempDir()
	vars := env(map[string]string{EnvDatabaseDriver: "file", EnvDatabasePath: dir})
	if status, _, stderr := runCommand(t, Command{Getenv: vars}, "a long sample password\n", "admin", "create", "bob", "--role", "admin"); status != 0 {
		t.Fatal(stderr)
	}
	if status, stdout, _ := runCommand(t, Command{Getenv: vars}, "", "admin", "list"); status != 0 || !strings.Contains(stdout, "bob") {
		t.Fatalf("got %d %q", status, stdout)
	}
	// An account file of its own: --accounts, or SHIELDON_PANEL_ACCOUNTS
	// alone.
	file := filepath.Join(t.TempDir(), "accounts.json")
	if status, _, stderr := runCommand(t, Command{Getenv: vars}, "a long sample password\n", "admin", "create", "carol", "--accounts", file); status != 0 {
		t.Fatal(stderr)
	}
	if status, stdout, _ := runCommand(t, Command{Getenv: env(map[string]string{"SHIELDON_PANEL_ACCOUNTS": file})}, "", "admin", "list"); status != 0 ||
		!strings.Contains(stdout, "carol") || strings.Contains(stdout, "bob") {
		t.Fatalf("got %d %q", status, stdout)
	}
	// Beside SHIELDON_DB_DRIVER, which names the accounts the app's panel
	// reads, it is refused rather than chosen.
	vars = env(map[string]string{EnvDatabaseDriver: "file", EnvDatabasePath: dir, "SHIELDON_PANEL_ACCOUNTS": file})
	if status, _, stderr := runCommand(t, Command{Getenv: vars}, "a long sample password\n", "admin", "create", "dave"); status != 1 ||
		!strings.Contains(stderr, "Error: Both SHIELDON_PANEL_ACCOUNTS and SHIELDON_DB_DRIVER are set, which name different accounts: unset one") {
		t.Fatalf("got %d %q", status, stderr)
	}
	// --accounts says which.
	if status, stdout, _ := runCommand(t, Command{Getenv: vars}, "", "admin", "list", "--accounts", file); status != 0 || !strings.Contains(stdout, "carol") {
		t.Fatalf("got %d %q", status, stdout)
	}
	// --config wins over SHIELDON_PANEL_ACCOUNTS.
	config := filepath.Join(t.TempDir(), "shieldon.json")
	_ = os.WriteFile(config, []byte(`{"database": {"driver": "file", "path": "`+dir+`"}}`), 0o600)
	if status, stdout, _ := runCommand(t, Command{Getenv: vars}, "", "admin", "list", "--config", config); status != 0 || !strings.Contains(stdout, "bob") {
		t.Fatalf("got %d %q", status, stdout)
	}
}

func TestTheAdminCommandsRefusals(t *testing.T) {
	app := sqliteConfig(t)
	memory := Config{Database: DatabaseConfig{Driver: enums.DatabaseDriverMemory}}
	for _, c := range []struct {
		name    string
		command Command
		args    []string
		want    string
	}{
		{"nothing said", Command{}, nil,
			"Error: Say where the accounts are: --config <file.json>, the SHIELDON_DB_* variables, or --accounts <file> (SHIELDON_PANEL_ACCOUNTS)."},
		{"an unknown driver", Command{Getenv: env(map[string]string{EnvDatabaseDriver: "oracle"})}, nil,
			`SHIELDON_DB_DRIVER (database.driver) must be one of`},
		{"accounts the app gives", Command{Config: &app}, []string{"--accounts", "a.json"},
			"Error: The app gives this command its configuration: leave out --accounts."},
		{"both", Command{}, []string{"--accounts", "a.json", "--config", "c.json"}, "Error: Give --config or --accounts, not both."},
		{"memory", Command{Config: &memory}, nil,
			"Error: Driver memory keeps the accounts in this process only: give the command the database the app uses."},
	} {
		t.Run(c.name, func(t *testing.T) {
			status, _, stderr := runCommand(t, c.command, "", append([]string{"admin", "list"}, c.args...)...)
			if status != 1 || !strings.Contains(stderr, c.want) {
				t.Fatalf("got %d %q", status, stderr)
			}
		})
	}
}
