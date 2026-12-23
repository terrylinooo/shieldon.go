package setup

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/panel"
)

// envPanelAccounts names the account file of "admin" without --accounts:
// the stock command's, before the configuration.
const envPanelAccounts = "SHIELDON_PANEL_ACCOUNTS"

// Command is Shieldon's command line (cmd/shieldon), as a library: run it
// from a program of the app's to give it a configuration with the app's
// connection, which the stock command cannot open (it links no SQL
// driver):
//
//	migrate [--config <file.json>]         create the tables (Shieldon.Migrate)
//	admin <task> [--config <file.json>]    manage the panel's accounts (panel.AdminCommand)
//
// Without Config, the configuration is the --config file's with the
// SHIELDON_* environment variables (Config.WithEnv), as the stock
// command reads it; "admin" also takes --accounts <file> (or
// SHIELDON_PANEL_ACCOUNTS, refused beside SHIELDON_DB_DRIVER, which
// would name other accounts), an account file of its own. With Config,
// it is the app's as given, and --config and --accounts are refused: no
// environment variable is read, so give the command what the app's
// server builds from, cfg.WithEnv(os.Getenv) where the server reads the
// environment (the README's example).
type Command struct {
	// Config is the app's configuration. nil: --config and the
	// environment.
	Config *Config
	// Getenv reads the environment variables. nil: os.Getenv.
	Getenv func(string) string
	// Name is the command as the usage shows it. "": "shieldon".
	Name string
	// Stdin, Stdout and Stderr are the streams; a password is read from
	// Stdin.
	Stdin          io.Reader
	Stdout, Stderr io.Writer
	// Interactive and Echo are panel.AdminCommand's: whether Stdin is a
	// terminal, and how to turn its echo off while a password is typed.
	// When neither is set and Stdin is an *os.File that is a terminal
	// (os.Stdin at a prompt), both are set for it: the password is asked for
	// twice with the echo off ("stty -echo"; Ctrl-C meanwhile turns it
	// back on), as the stock command does. A pipe or a file gives the
	// password as its first line.
	Interactive bool
	Echo        func(on bool) error
}

const usage = `Shieldon's command line.

Usage:
  %[1]s migrate [--config <file.json>]   create the tables the configured stores need
  %[1]s admin <task> [arguments]         manage the admin panel's accounts
                                         (%[1]s admin -h for the tasks)

The configuration is --config <file.json> with the SHIELDON_* environment
variables (SHIELDON_DB_DRIVER, SHIELDON_DB_PATH, SHIELDON_DB_PREFIX, ...);
a key the file sets wins over its variable.
`

// Run runs the command with args (after the program's name) and returns
// the exit status: 0, 1 when the command fails, 2 for a usage error.
func (c *Command) Run(ctx context.Context, args []string) int {
	name := c.Name
	if name == "" {
		name = "shieldon"
	}
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprintf(c.Stderr, usage, name)
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	switch args[0] {
	case "migrate":
		return c.migrate(ctx, name, args[1:])
	case "admin":
		return c.admin(ctx, name, args[1:])
	}
	fmt.Fprintf(c.Stderr, "Error: unknown command %q.\n\n"+usage, args[0], name)
	return 2
}

func (c *Command) getenv(name string) string {
	if c.Getenv == nil {
		return os.Getenv(name)
	}
	return c.Getenv(name)
}

func (c *Command) migrate(ctx context.Context, name string, args []string) int {
	fs := flag.NewFlagSet(name+" migrate", flag.ContinueOnError)
	fs.SetOutput(c.Stderr)
	path := fs.String("config", "", "the configuration, a JSON file (with the SHIELDON_* variables)")
	fs.Usage = func() {
		fmt.Fprintf(c.Stderr, "Create every table the configured stores need: the firewall's rules, logs,\n"+
			"settings, counters and edge state, and the admin panel's accounts, sessions,\n"+
			"files and audit log. Idempotent: run it on each deploy.\n\nUsage:\n  %s migrate [--config <file.json>]\n\nFlags:\n", name)
		fs.PrintDefaults()
	}
	if err := fs.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() > 0 {
		fmt.Fprintf(c.Stderr, "Error: unexpected arguments: %s.\n", strings.Join(fs.Args(), " "))
		return 2
	}
	s, err := c.open(*path)
	if err == nil {
		err = s.Migrate(ctx)
	}
	if err != nil {
		fmt.Fprintf(c.Stderr, "Error: %v\n", err)
		return 1
	}
	switch s.Driver {
	case enums.DatabaseDriverMemory:
		fmt.Fprintln(c.Stdout, "Nothing to create: driver memory keeps everything in this process.")
	case enums.DatabaseDriverFile:
		fmt.Fprintf(c.Stdout, "The directory is ready (file): %s.\n", s.Dir)
		fmt.Fprintln(c.Stdout, "Note: driver file keeps the panel's accounts, the counters and the sessions there; the rules, logs, settings, edge state and the panel's audit log stay in memory, so the bans are lost at a restart (give them a SQL database where that matters).")
	default:
		fmt.Fprintf(c.Stdout, "The tables are ready (%s): %s.\n", s.Driver, strings.Join(s.Tables(), ", "))
	}
	return 0
}

func (c *Command) admin(ctx context.Context, name string, args []string) int {
	var path, accounts string
	command := &panel.AdminCommand{
		Name:        name + " admin",
		Stdin:       c.Stdin,
		Stdout:      c.Stdout,
		Stderr:      c.Stderr,
		Interactive: c.Interactive,
		Echo:        c.Echo,
	}
	command.Flags = func(fs *flag.FlagSet) {
		fs.StringVar(&path, "config", "", "the configuration, a JSON file (with the SHIELDON_* variables)")
		fs.StringVar(&accounts, "accounts", "", "an account file instead (default $SHIELDON_PANEL_ACCOUNTS)")
	}
	command.Open = func() (panel.AccountStore, error) {
		if c.Config != nil && accounts != "" {
			return nil, errors.New("The app gives this command its configuration: leave out --accounts.")
		}
		if path != "" && accounts != "" {
			return nil, errors.New("Give --config or --accounts, not both.")
		}
		if accounts == "" && path == "" && c.Config == nil {
			accounts = c.getenv(envPanelAccounts)
			if accounts != "" && c.getenv(EnvDatabaseDriver) != "" {
				return nil, fmt.Errorf("Both %s and %s are set, which name different accounts: unset one (the app's panel reads %s's), or give --accounts or --config.",
					envPanelAccounts, EnvDatabaseDriver, EnvDatabaseDriver)
			}
		}
		if accounts != "" {
			return panel.NewFileAccountStore(accounts), nil
		}
		s, err := c.open(path)
		var refusal *ConfigError
		if errors.As(err, &refusal) && refusal.Key == keyDatabaseDriver && c.Config == nil && path == "" && c.getenv(EnvDatabaseDriver) == "" {
			return nil, errors.New("Say where the accounts are: --config <file.json>, the SHIELDON_DB_* variables, or --accounts <file> (SHIELDON_PANEL_ACCOUNTS).")
		}
		if err != nil {
			return nil, err
		}
		if s.Driver == enums.DatabaseDriverMemory {
			return nil, errors.New("Driver memory keeps the accounts in this process only: give the command the database the app uses.")
		}
		if c.Config != nil {
			command.Hasher = c.Config.Panel.Hasher
		}
		command.Clock = s.Clock
		return s.Accounts, nil
	}
	return command.Run(ctx, args)
}

// open builds the configured stores: the app's configuration, or the
// --config file's with the environment's.
func (c *Command) open(path string) (*Shieldon, error) {
	if c.Config != nil {
		if path != "" {
			return nil, errors.New("The app gives this command its configuration: leave out --config.")
		}
		return Build(*c.Config)
	}
	var cfg Config
	if path != "" {
		data, err := os.ReadFile(path)
		if err != nil {
			return nil, err
		}
		if cfg, err = LoadConfig(data); err != nil {
			return nil, fmt.Errorf("%s: %w", path, err)
		}
	}
	cfg, err := cfg.WithEnv(c.getenv)
	if err != nil {
		return nil, err
	}
	s, err := Build(cfg)
	var refusal *ConfigError
	if errors.As(err, &refusal) && refusal.Key == keyDatabaseConnection && cfg.Database.Connection == nil {
		return nil, fmt.Errorf("%w The shieldon command links no SQL driver: run setup.Command from a program of the app's, which gives it the connection (README, \"Choosing the storage\").", err)
	}
	return s, err
}
