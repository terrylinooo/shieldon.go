package panel

import (
	"bufio"
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"
	"text/tabwriter"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
	"github.com/terrylinooo/shieldon.go/internal/terminal"
)

// AdminCommand manages the panel's accounts from the command line (PHP
// "artisan shieldon:admin"): the only way to create the first Owner, and
// the way back in after a lost password or phone. cmd/shieldon runs it as
// "shieldon admin" over a FileAccountStore; a program of your own can run
// it over any AccountStore.
//
//	create <username> [--name <name>] [--role owner|admin|operator|viewer] [--password-stdin]
//	password <username> [--password-stdin]
//	reset-2fa <username>
//	list
//
// A password is asked for twice without echo when Echo is set, or when
// neither Echo nor Interactive is and Stdin is an *os.File that is a
// terminal (os.Stdin at a prompt: the echo is turned off with "stty
// -echo"); otherwise, or with --password-stdin (for scripts), it is read
// as one line of standard input, without a prompt. It is never shown or
// logged.
type AdminCommand struct {
	// Accounts is the store, unless Open gives one.
	Accounts AccountStore
	// Flags, when set, adds flags of the caller's own (cmd/shieldon's
	// --accounts), and Open, called once they are parsed, gives the store.
	Flags func(*flag.FlagSet)
	Open  func() (AccountStore, error)
	// Hasher hashes the passwords: the panel's Options.Hasher (nil:
	// auth.PasswordHasher).
	Hasher PasswordHasher
	// Clock is the time. nil: clock.System.
	Clock contracts.Clock
	// Location is the zone the list shows times in. nil: UTC.
	Location *time.Location
	// Name is the command as the usage shows it. "": "shieldon admin".
	Name string
	// Stdin, Stdout and Stderr are the streams. A password is read from
	// Stdin, prompts go to Stderr.
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	// Interactive asks for a missing username. With Echo, set by Run when
	// neither is and Stdin is a terminal.
	Interactive bool
	// Echo turns the terminal's echo off (false) and on again (true)
	// while a password is typed. nil: Stdin is not a terminal, and the
	// password is read as one line, without a prompt or a confirmation,
	// as with --password-stdin. When it fails to turn echo off, the
	// command refuses to read a password that would show, and asks for
	// --password-stdin.
	Echo func(on bool) error

	in *bufio.Reader
}

// errRefused is an error the command has already told the user about.
var errRefused = errors.New("refused")

// Run runs the command with args (the task and its arguments, after
// "admin") and returns the exit status: 0, 1 when the command fails, 2
// for a usage error.
func (c *AdminCommand) Run(ctx context.Context, args []string) int {
	if tty, ok := c.Stdin.(*os.File); ok && !c.Interactive && c.Echo == nil && terminal.IsTerminal(tty) {
		on := *c
		on.Interactive, on.Echo = true, terminal.Echo(tty, c.Stderr)
		return on.Run(ctx, args)
	}
	name := or(c.Name, "shieldon admin")
	fs := flag.NewFlagSet(name, flag.ContinueOnError)
	fs.SetOutput(c.Stderr)
	displayName := fs.String("name", "", "the display name (create)")
	role := fs.String("role", "owner", "owner, admin, operator or viewer (create)")
	stdin := fs.Bool("password-stdin", false, "read the password from standard input instead of asking")
	if c.Flags != nil {
		c.Flags(fs)
	}
	fs.Usage = func() {
		fmt.Fprintf(c.Stderr, "Manage the admin panel's accounts.\n\nUsage:\n"+
			"  %[1]s create <username> [--name <name>] [--role <role>] [--password-stdin]\n"+
			"  %[1]s password <username> [--password-stdin]\n"+
			"  %[1]s reset-2fa <username>\n"+
			"  %[1]s list\n\nFlags:\n", name)
		fs.PrintDefaults()
	}
	positional, err := parseInterspersed(fs, args)
	if errors.Is(err, flag.ErrHelp) {
		return 0
	}
	if err != nil {
		return 2
	}
	if len(positional) == 0 {
		fs.Usage()
		return 2
	}
	if len(positional) > 2 {
		return c.refuse("Too many arguments: %s.", strings.Join(positional[2:], " "))
	}
	store := c.Accounts
	if c.Open != nil {
		if store, err = c.Open(); err != nil {
			return c.refuse("%v", err)
		}
	}
	if store == nil {
		return c.refuse("No account store.")
	}
	when := c.Clock
	if when == nil {
		when = clock.System{}
	}
	c.in = bufio.NewReader(c.Stdin)
	accounts := NewAccounts(store, c.Hasher, when)
	username := ""
	if len(positional) > 1 {
		username = positional[1]
	}
	switch task := positional[0]; task {
	case "create":
		err = c.create(ctx, accounts, username, *displayName, *role, *stdin)
	case "password":
		err = c.password(ctx, accounts, username, *stdin)
	case "reset-2fa":
		err = c.resetTwoFactor(ctx, accounts, username)
	case "list":
		err = c.list(ctx, accounts)
	default:
		return c.refuse("Unknown task %q: use create, password, list or reset-2fa.", task)
	}
	var refusal *AccountError
	switch {
	case err == nil:
		return 0
	case errors.Is(err, errRefused):
	case errors.As(err, &refusal):
		c.error("%s", refusal.Message)
	default:
		c.error("%v", err)
	}
	return 1
}

// parseInterspersed parses flags wherever they are among the arguments
// ("create alice --role admin"), as Symfony's console does, and returns
// the others in order. "--" ends the flags.
func parseInterspersed(fs *flag.FlagSet, args []string) ([]string, error) {
	var positional []string
	for {
		if err := fs.Parse(args); err != nil {
			return nil, err
		}
		rest := fs.Args()
		if parsed := args[:len(args)-len(rest)]; len(parsed) > 0 && parsed[len(parsed)-1] == "--" {
			return append(positional, rest...), nil
		}
		if len(rest) == 0 {
			return positional, nil
		}
		positional = append(positional, rest[0])
		args = rest[1:]
	}
}

func (c *AdminCommand) create(ctx context.Context, accounts *Accounts, username, name, roleName string, stdin bool) error {
	role, ok := enums.ParseRole(roleName)
	if !ok {
		return c.refused("--role must be owner, admin, operator or viewer.")
	}
	if username = c.username(username); username == "" {
		return c.refused("Give a username.")
	}
	password, err := c.newPassword(stdin)
	if err != nil {
		return err
	}
	account, err := accounts.Create(ctx, username, name, password, role)
	if err != nil {
		return err
	}
	c.info("The %s %q is created. Sign in at the panel's /login page.", roleTitle(role), account.Username)
	return nil
}

func (c *AdminCommand) password(ctx context.Context, accounts *Accounts, username string, stdin bool) error {
	account, err := c.find(ctx, accounts, username)
	if err != nil {
		return err
	}
	password, err := c.newPassword(stdin)
	if err != nil {
		return err
	}
	if err := accounts.SetPassword(ctx, account, password); err != nil {
		return err
	}
	c.info("The password of %q is changed; its sessions have ended.", account.Username)
	return nil
}

func (c *AdminCommand) resetTwoFactor(ctx context.Context, accounts *Accounts, username string) error {
	account, err := c.find(ctx, accounts, username)
	if err != nil {
		return err
	}
	if err := accounts.ResetTwoFactor(ctx, account); err != nil {
		return err
	}
	c.info("Two-factor authentication of %q is off; it can sign in with its password and set it up again.", account.Username)
	return nil
}

func (c *AdminCommand) list(ctx context.Context, accounts *Accounts) error {
	all, err := accounts.All(ctx)
	if err != nil {
		return err
	}
	if len(all) == 0 {
		fmt.Fprintf(c.Stdout, "No accounts yet. Create the first Owner: %s create <username>\n", or(c.Name, "shieldon admin"))
		return nil
	}
	zone := c.Location
	if zone == nil {
		zone = time.UTC
	}
	table := tabwriter.NewWriter(c.Stdout, 0, 0, 2, ' ', 0)
	fmt.Fprintln(table, "Username\tName\tRole\t2FA\tLast sign-in")
	for _, a := range all {
		role := roleTitle(a.Role)
		if a.IsCustom() {
			role += " (custom)"
		}
		twoFactor, last := "off", "never"
		if a.TwoFactor.Enabled() {
			twoFactor = "on"
		}
		if !a.LastLoginAt.IsZero() {
			last = a.LastLoginAt.In(zone).Format("2006-01-02 15:04 MST") + " from " + a.LastLoginIP
		}
		fmt.Fprintf(table, "%s\t%s\t%s\t%s\t%s\n", a.Username, a.Name, role, twoFactor, last)
	}
	return table.Flush()
}

// roleTitle is the role's name as PHP's Role enum spells its cases.
func roleTitle(role enums.Role) string {
	s := string(role)
	return phpstr.Upper(s[:1]) + s[1:]
}

func (c *AdminCommand) find(ctx context.Context, accounts *Accounts, username string) (Account, error) {
	if username = c.username(username); username == "" {
		return Account{}, c.refused("Give a username.")
	}
	account, found, err := accounts.FindByUsername(ctx, username)
	if err == nil && !found {
		err = c.refused(fmt.Sprintf("There is no account %q.", username))
	}
	return account, err
}

// username is the one given, or asked for when the command is
// interactive.
func (c *AdminCommand) username(given string) string {
	if phpstr.Trim(given) == "" && c.Interactive {
		fmt.Fprint(c.Stderr, "Username: ")
		given = c.line()
	}
	return phpstr.Trim(given)
}

// newPassword reads the new password as one line of standard input (with
// --password-stdin, or when there is no terminal to turn the echo of off),
// or asks for it twice without echo, and holds it to the rules.
func (c *AdminCommand) newPassword(stdin bool) (string, error) {
	var password string
	if stdin || c.Echo == nil {
		// Piped in (a script, or Stdin is not a terminal): one line, no
		// prompts, no confirmation.
		password = c.line()
	} else {
		var err error
		if password, err = c.secret(fmt.Sprintf("Password (at least %d characters): ", MinPassword)); err != nil {
			return "", err
		}
		if password != "" {
			again, err := c.secret("Password again: ")
			if err != nil {
				return "", err
			}
			if again != password {
				return "", c.refused("The two passwords differ.")
			}
		}
	}
	if err := CheckPassword(password); err != nil {
		return "", err
	}
	return password, nil
}

// secret asks for a password with the terminal's echo off.
func (c *AdminCommand) secret(prompt string) (string, error) {
	fmt.Fprint(c.Stderr, prompt)
	if err := c.Echo(false); err != nil {
		fmt.Fprintln(c.Stderr)
		return "", c.refused(fmt.Sprintf("The terminal's echo cannot be turned off (%v): pipe the password in with --password-stdin.", err))
	}
	defer func() {
		_ = c.Echo(true)
		fmt.Fprintln(c.Stderr)
	}()
	return c.line(), nil
}

// line reads one line of standard input, without its line ending ("" at
// the end of the input).
func (c *AdminCommand) line() string {
	line, _ := c.in.ReadString('\n')
	return strings.TrimRight(line, "\r\n")
}

func (c *AdminCommand) info(format string, args ...any) {
	fmt.Fprintf(c.Stdout, format+"\n", args...)
}

func (c *AdminCommand) error(format string, args ...any) {
	fmt.Fprintf(c.Stderr, "Error: "+format+"\n", args...)
}

// refused tells the user message and returns errRefused.
func (c *AdminCommand) refused(message string) error {
	c.error("%s", message)
	return errRefused
}

// refuse tells the user what is wrong and returns the failure status.
func (c *AdminCommand) refuse(format string, args ...any) int {
	c.error(format, args...)
	return 1
}
