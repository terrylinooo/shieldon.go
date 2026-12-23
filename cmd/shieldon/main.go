// Command shieldon is Shieldon's command line. Its one command so far,
// "admin", manages the admin panel's accounts in the account file the
// panel reads (panel.FileAccountStore):
//
//	shieldon admin create alice --accounts /var/lib/shieldon/accounts.json
//	shieldon admin password alice --accounts /var/lib/shieldon/accounts.json
//	shieldon admin reset-2fa alice --accounts /var/lib/shieldon/accounts.json
//	shieldon admin list --accounts /var/lib/shieldon/accounts.json
//
// --accounts defaults to $SHIELDON_PANEL_ACCOUNTS. On a terminal, a
// password is asked for twice with the terminal's echo off ("stty -echo",
// run with the terminal as its input; Ctrl-C or SIGTERM meanwhile turns
// the echo back on before the command exits). When standard input is not
// a terminal (a pipe, a file) the password is its first line, without a
// prompt or a confirmation, and --password-stdin always reads it so:
//
//	printf '%s\n' "$PASSWORD" | shieldon admin create alice --accounts accounts.json
//
// Where stty is missing (Windows), the command refuses to read a password
// that would show: pipe it in.
//
// A program that keeps its accounts elsewhere runs panel.AdminCommand over
// its own store instead: in SQL, over panel.SQLAccountStore, from a
// program that links its database driver (this module takes none, so
// this command cannot open a DSN).
package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"

	"github.com/terrylinooo/shieldon.go/panel"
)

// exit is os.Exit and notify signal.Notify; variables so the tests can
// run main and deliver a signal.
var (
	exit   = os.Exit
	notify = signal.Notify
)

func main() {
	exit(run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

const usage = `Shieldon's command line.

Usage:
  shieldon admin <task> [arguments]   manage the admin panel's accounts
                                      (shieldon admin -h for the tasks)
`

func run(ctx context.Context, args []string, stdin *os.File, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "-h" || args[0] == "--help" || args[0] == "help" {
		fmt.Fprint(stderr, usage)
		if len(args) == 0 {
			return 2
		}
		return 0
	}
	if args[0] != "admin" {
		fmt.Fprintf(stderr, "Error: unknown command %q.\n\n%s", args[0], usage)
		return 2
	}
	var path string
	command := &panel.AdminCommand{
		Name: "shieldon admin",
		Flags: func(fs *flag.FlagSet) {
			fs.StringVar(&path, "accounts", os.Getenv("SHIELDON_PANEL_ACCOUNTS"), "the panel's account file (default $SHIELDON_PANEL_ACCOUNTS)")
		},
		Open: func() (panel.AccountStore, error) {
			if path == "" {
				return nil, errors.New("give the panel's account file: --accounts <file> or SHIELDON_PANEL_ACCOUNTS")
			}
			return panel.NewFileAccountStore(path), nil
		},
		Stdin:  stdin,
		Stdout: stdout,
		Stderr: stderr,
	}
	if isTerminal(stdin) {
		command.Interactive = true
		command.Echo = stty(stdin, stderr)
	}
	return command.Run(ctx, args[1:])
}

// isTerminal reports whether f is a character device, as a terminal is.
func isTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// stty returns a function that turns the echo of the terminal tty off and
// on with the stty command.
func stty(tty *os.File, stderr io.Writer) func(on bool) error {
	return guardEcho(func(mode string) error {
		cmd := exec.Command("stty", mode)
		cmd.Stdin = tty
		return cmd.Run()
	}, stderr)
}

// guardEcho turns the echo off and on with set ("-echo", "echo"). While
// it is off, an interrupt (Ctrl-C) or SIGTERM turns it on again and exits
// with 130, rather than leave the terminal without echo.
func guardEcho(set func(mode string) error, stderr io.Writer) func(on bool) error {
	var done chan struct{}
	return func(on bool) error {
		if on {
			if done != nil {
				close(done)
				done = nil
			}
			return set("echo")
		}
		if err := set("-echo"); err != nil {
			return err
		}
		signals := make(chan os.Signal, 1)
		notify(signals, os.Interrupt, syscall.SIGTERM)
		done = make(chan struct{})
		go func(done <-chan struct{}) {
			defer signal.Stop(signals)
			select {
			case <-signals:
				_ = set("echo")
				fmt.Fprintln(stderr)
				exit(130)
			case <-done:
			}
		}(done)
		return nil
	}
}
