// Command shieldon is Shieldon's command line: "migrate" creates the
// tables the configured stores need, "admin" manages the admin panel's
// accounts where the configuration keeps them (setup.Command). Both read
// the configuration from --config <file.json> and the SHIELDON_*
// environment variables (a key the file sets wins over its variable):
//
//	SHIELDON_DB_DRIVER=file SHIELDON_DB_PATH=/var/lib/myapp/shieldon shieldon migrate
//	shieldon admin create alice --config /etc/myapp/shieldon.json
//	shieldon admin password alice --accounts /var/lib/shieldon/accounts.json
//	shieldon admin reset-2fa alice
//	shieldon admin list
//
// "admin" also takes an account file of its own (--accounts, or
// $SHIELDON_PANEL_ACCOUNTS). On a terminal, a password is asked for
// twice with the terminal's echo off ("stty -echo", run with the
// terminal as its input; Ctrl-C or SIGTERM meanwhile turns the echo back
// on before the command ends), as setup.Command does for any program
// that gives it a terminal. When standard input is not a terminal (a
// pipe, a file) the password is its first line, without a prompt or a
// confirmation, and --password-stdin always reads it so:
//
//	printf '%s\n' "$PASSWORD" | shieldon admin create alice --config shieldon.json
//
// Where stty is missing (Windows), the command refuses to read a password
// that would show: pipe it in.
//
// This command links no SQL driver (the module takes none), so it opens
// the memory and file drivers only. An app whose tables are in SQLite,
// MySQL or PostgreSQL runs setup.Command from a program of its own,
// which links its driver and gives the configuration its connection.
package main

import (
	"context"
	"io"
	"os"

	"github.com/terrylinooo/shieldon.go/setup"
)

// exit is os.Exit; a variable so the tests can run main.
var exit = os.Exit

func main() {
	exit(run(context.Background(), os.Args[1:], os.Stdin, os.Stdout, os.Stderr))
}

// run runs the command; setup.Command asks for a password with the echo
// off when stdin is a terminal.
func run(ctx context.Context, args []string, stdin *os.File, stdout, stderr io.Writer) int {
	command := &setup.Command{Name: "shieldon", Getenv: os.Getenv, Stdin: stdin, Stdout: stdout, Stderr: stderr}
	return command.Run(ctx, args)
}
