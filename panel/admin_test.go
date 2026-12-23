package panel

import (
	"bytes"
	"context"
	"errors"
	"flag"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
)

type adminRun struct {
	status         int
	stdout, stderr string
}

// admin runs the command over store with input on standard input.
func admin(store AccountStore, input string, change func(*AdminCommand), args ...string) adminRun {
	var stdout, stderr bytes.Buffer
	c := &AdminCommand{
		Accounts: store,
		Hasher:   testHasher,
		Clock:    clock.NewFrozen(seedNow),
		Stdin:    strings.NewReader(input),
		Stdout:   &stdout,
		Stderr:   &stderr,
	}
	if change != nil {
		change(c)
	}
	status := c.Run(context.Background(), args)
	return adminRun{status, stdout.String(), stderr.String()}
}

const pw = "a long sample password"

func TestAdminCreatesTheFirstOwner(t *testing.T) {
	store := NewMemoryAccountStore()
	// Standard input is not a terminal (no Echo): one line, no prompt.
	got := admin(store, pw+"\n", nil, "create", "Ada", "--name", "Ada Lovelace")
	if got.status != 0 || got.stdout != "The Owner \"ada\" is created. Sign in at the panel's /login page.\n" ||
		got.stderr != "" {
		t.Fatalf("got %+v", got)
	}
	ada, found, _ := store.FindByUsername(context.Background(), "ada")
	if !found || ada.Name != "Ada Lovelace" || ada.Role != enums.RoleOwner || !testHasher.Verify(pw, ada.PasswordHash) {
		t.Fatalf("got %+v", ada)
	}
	// Flags before the task, a role, the password from standard input.
	got = admin(store, pw+"\r\n", nil, "--role=viewer", "create", "--password-stdin", "--", "vera")
	if got.status != 0 || !strings.Contains(got.stdout, `The Viewer "vera" is created.`) || got.stderr != "" {
		t.Fatalf("got %+v", got)
	}
}

func TestAdminRefusesWhatItCannotCreate(t *testing.T) {
	store := NewMemoryAccountStore()
	admin(store, pw+"\n", nil, "create", "ada", "--password-stdin")
	terminal := func(c *AdminCommand) { c.Echo = func(bool) error { return nil } }
	for _, c := range []struct {
		input string
		args  []string
		err   string
	}{
		{pw + "\n", []string{"create", "ADA", "--password-stdin"}, "This username is taken."},
		{pw + "\n", []string{"create", "ada", "--role", "root"}, "--role must be owner, admin, operator or viewer."},
		{pw + "\n", []string{"create", "--password-stdin"}, "Give a username."},
		{"short\n", []string{"create", "bob", "--password-stdin"}, "A password has at least 12 characters."},
		{"", []string{"create", "bob", "--password-stdin"}, "A password has at least 12 characters."},
		{"", []string{"create", "bob"}, "A password has at least 12 characters."},
		{pw + "\nanother long password\n", []string{"create", "bob", "--terminal"}, "The two passwords differ."},
		{pw + "\n", []string{"create", "b b", "--password-stdin"}, "A username has 2 to 64"},
		{"", []string{"create", "a", "b", "c"}, "Too many arguments: b c."},
		{"", []string{"remove", "ada"}, `Unknown task "remove": use create, password, list or reset-2fa.`},
	} {
		var change func(*AdminCommand)
		args := c.args
		if args[len(args)-1] == "--terminal" {
			change, args = terminal, args[:len(args)-1]
		}
		got := admin(store, c.input, change, args...)
		if got.status != 1 || !strings.Contains(got.stderr, "Error: "+c.err) {
			t.Errorf("%v: got %+v", c.args, got)
		}
	}
	if all, _ := store.All(context.Background()); len(all) != 1 {
		t.Fatalf("created %v", all)
	}
}

func TestAdminUsage(t *testing.T) {
	store := NewMemoryAccountStore()
	if got := admin(store, "", nil); got.status != 2 || !strings.Contains(got.stderr, "shieldon admin create <username>") || !strings.Contains(got.stderr, "-password-stdin") {
		t.Fatalf("got %+v", got)
	}
	if got := admin(store, "", nil, "-h"); got.status != 0 || !strings.Contains(got.stderr, "Usage:") {
		t.Fatalf("got %+v", got)
	}
	if got := admin(store, "", nil, "list", "--nope"); got.status != 2 || !strings.Contains(got.stderr, "flag provided but not defined") {
		t.Fatalf("got %+v", got)
	}
	if got := admin(nil, "", nil, "list"); got.status != 1 || !strings.Contains(got.stderr, "No account store.") {
		t.Fatalf("got %+v", got)
	}
	named := admin(store, "", func(c *AdminCommand) { c.Name, c.Clock = "myapp admin", nil }, "list")
	if named.status != 0 || named.stdout != "No accounts yet. Create the first Owner: myapp admin create <username>\n" {
		t.Fatalf("got %+v", named)
	}
}

func TestAdminOpensTheStoreFromItsOwnFlags(t *testing.T) {
	store := NewMemoryAccountStore()
	var name string
	flags := func(c *AdminCommand) {
		c.Accounts = nil
		c.Flags = func(fs *flag.FlagSet) { fs.StringVar(&name, "accounts", "", "") }
		c.Open = func() (AccountStore, error) {
			if name != "here" {
				return nil, errors.New("no file named")
			}
			return store, nil
		}
	}
	if got := admin(nil, pw+"\n", flags, "create", "ada", "--password-stdin", "--accounts", "here"); got.status != 0 {
		t.Fatalf("got %+v", got)
	}
	if got := admin(nil, "", flags, "list"); got.status != 1 || got.stderr != "Error: no file named\n" {
		t.Fatalf("got %+v", got)
	}
}

func TestAdminSetsAPassword(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryAccountStore()
	admin(store, pw+"\n", nil, "create", "ada", "--password-stdin")
	got := admin(store, "another long password\nanother long password\n", nil, "password", "ADA")
	if got.status != 0 || got.stdout != "The password of \"ada\" is changed; its sessions have ended.\n" {
		t.Fatalf("got %+v", got)
	}
	ada, _, _ := store.FindByUsername(ctx, "ada")
	if !testHasher.Verify("another long password", ada.PasswordHash) {
		t.Fatal("the password did not change")
	}
	for args, want := range map[string]string{
		"password nobody": `There is no account "nobody".`,
		"password":        "Give a username.",
		"password ada":    "A password has at least 12 characters.",
	} {
		if got := admin(store, "short\n", nil, append(strings.Fields(args), "--password-stdin")...); got.status != 1 || !strings.Contains(got.stderr, want) {
			t.Errorf("%s: got %+v", args, got)
		}
	}
	if got := admin(brokenAccounts{AccountStore: store, setter: true}, pw+"\n", nil, "password", "ada", "--password-stdin"); got.status != 1 || got.stderr != "Error: broken store\n" {
		t.Fatalf("got %+v", got)
	}
	if got := admin(brokenAccounts{AccountStore: store, byUsername: true}, "", nil, "password", "ada"); got.status != 1 || got.stderr != "Error: broken store\n" {
		t.Fatalf("got %+v", got)
	}
}

func TestAdminResetsTheSecondFactor(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryAccountStore()
	admin(store, pw+"\n", nil, "create", "ada", "--password-stdin")
	_ = store.SetTwoFactor(ctx, 1, TwoFactor{Secret: "s", ConfirmedAt: seedNow}, seedNow)
	got := admin(store, "", nil, "reset-2fa", "ada")
	if got.status != 0 || !strings.Contains(got.stdout, `Two-factor authentication of "ada" is off`) {
		t.Fatalf("got %+v", got)
	}
	if ada, _, _ := store.Find(ctx, 1); ada.TwoFactor.Enabled() {
		t.Fatal("still on")
	}
	if got := admin(store, "", nil, "reset-2fa", "nobody"); got.status != 1 {
		t.Fatalf("got %+v", got)
	}
	if got := admin(brokenAccounts{AccountStore: store, setter: true}, "", nil, "reset-2fa", "ada"); got.status != 1 {
		t.Fatalf("got %+v", got)
	}
}

func TestAdminLists(t *testing.T) {
	ctx := context.Background()
	store := NewMemoryAccountStore()
	admin(store, pw+"\n", nil, "create", "vera", "--password-stdin", "--role", "viewer", "--name", "Vera Viewer")
	admin(store, pw+"\n", nil, "create", "ada", "--password-stdin")
	_ = store.SetTwoFactor(ctx, 2, TwoFactor{Secret: "s", ConfirmedAt: seedNow}, seedNow)
	_ = store.RecordLogin(ctx, 2, seedNow, "198.51.100.7")
	// Custom permissions show.
	store.mu.Lock()
	store.set.accounts[0].Permissions = []string{"rules:view"}
	store.mu.Unlock()
	got := admin(store, "", func(c *AdminCommand) { c.Location = time.FixedZone("TPE", 8*3600) }, "list")
	want := "Username  Name         Role             2FA  Last sign-in\n" +
		"ada       ada          Owner            on   2026-12-01 20:00 TPE from 198.51.100.7\n" +
		"vera      Vera Viewer  Viewer (custom)  off  never\n"
	if got.status != 0 || got.stdout != want {
		t.Fatalf("got %+v\nwant\n%s", got, want)
	}
	if utc := admin(store, "", nil, "list"); !strings.Contains(utc.stdout, "2026-12-01 12:00 UTC") {
		t.Fatalf("got %+v", utc)
	}
	if got := admin(brokenAccounts{AccountStore: store, all: true}, "", nil, "list"); got.status != 1 {
		t.Fatalf("got %+v", got)
	}
}

func TestAdminAsksForTheUsernameAndHidesThePassword(t *testing.T) {
	store := NewMemoryAccountStore()
	var echo []bool
	terminal := func(c *AdminCommand) {
		c.Interactive = true
		c.Echo = func(on bool) error { echo = append(echo, on); return nil }
	}
	got := admin(store, "ada\n"+pw+"\n"+pw+"\n", terminal, "create")
	if got.status != 0 || got.stderr != "Username: Password (at least 12 characters): \nPassword again: \n" || len(echo) != 4 || echo[0] || !echo[1] || echo[2] || !echo[3] {
		t.Fatalf("got %+v, echo %v", got, echo)
	}
	noEcho := func(c *AdminCommand) {
		c.Echo = func(bool) error { return errors.New("stty: not a tty") }
	}
	got = admin(store, pw+"\n", noEcho, "password", "ada")
	if got.status != 1 || !strings.Contains(got.stderr, "The terminal's echo cannot be turned off (stty: not a tty): pipe the password in with --password-stdin.") {
		t.Fatalf("got %+v", got)
	}
	// The second prompt fails too when echo stops working.
	calls := 0
	flaky := func(c *AdminCommand) {
		c.Echo = func(on bool) error {
			calls++
			if calls > 2 {
				return errors.New("gone")
			}
			return nil
		}
	}
	if got := admin(store, pw+"\n"+pw+"\n", flaky, "password", "ada"); got.status != 1 || !strings.Contains(got.stderr, "(gone)") {
		t.Fatalf("got %+v", got)
	}
}

// A terminal on Stdin (an *os.File that is a character device) turns the
// prompts and the echo guard on by itself: an app's own command never
// shows the password. /dev/null is a character device stty refuses, so
// the command asks for --password-stdin; a piped file reads one line.
func TestAdminFindsTheTerminalOnStdin(t *testing.T) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Skip("no", os.DevNull)
	}
	defer null.Close()
	store := NewMemoryAccountStore()
	onNull := func(c *AdminCommand) { c.Stdin = null }
	if got := admin(store, "", onNull, "create", "ada"); got.status != 1 ||
		!strings.Contains(got.stderr, "Password (at least 12 characters): \nError: The terminal's echo cannot be turned off") {
		t.Fatalf("got %+v", got)
	}
	// An Echo of the app's own is kept.
	given := func(c *AdminCommand) { c.Stdin, c.Echo = null, func(bool) error { return errors.New("mine") } }
	if got := admin(store, "", given, "create", "ada"); got.status != 1 || !strings.Contains(got.stderr, "(mine)") {
		t.Fatalf("got %+v", got)
	}
	path := filepath.Join(t.TempDir(), "stdin")
	_ = os.WriteFile(path, []byte(pw+"\n"), 0o600)
	piped, _ := os.Open(path)
	defer piped.Close()
	if got := admin(store, "", func(c *AdminCommand) { c.Stdin = piped }, "create", "ada"); got.status != 0 || got.stderr != "" {
		t.Fatalf("got %+v", got)
	}
}
