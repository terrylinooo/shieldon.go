package main

import (
	"bytes"
	"context"
	"errors"
	"io"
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

func TestNeedsTheAccountFile(t *testing.T) {
	t.Setenv("SHIELDON_PANEL_ACCOUNTS", "")
	status, _, stderr := runWith(t, input(t, ""), "admin", "list")
	if status != 1 || !strings.Contains(stderr, "give the panel's account file: --accounts <file> or SHIELDON_PANEL_ACCOUNTS") {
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
	if !isTerminal(null) || isTerminal(input(t, "")) {
		t.Fatal("isTerminal")
	}
	accounts := filepath.Join(t.TempDir(), "accounts.json")
	status, _, stderr := runWith(t, null, "admin", "create", "alice", "--accounts", accounts)
	if status != 1 || !strings.Contains(stderr, "The terminal's echo cannot be turned off") {
		t.Fatalf("got %d %q", status, stderr)
	}
	if err := stty(null, io.Discard)(true); err == nil {
		t.Fatal("stty turned the echo of /dev/null on")
	}
	closed := input(t, "")
	_ = closed.Close()
	if isTerminal(closed) {
		t.Fatal("a closed file is a terminal")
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

// Ctrl-C while the echo is off turns it on again before the command
// exits; once the echo is on, a signal is no longer the command's.
func TestASignalTurnsTheEchoBackOn(t *testing.T) {
	savedExit, savedNotify := exit, notify
	t.Cleanup(func() { exit, notify = savedExit, savedNotify })
	var signals chan<- os.Signal
	notify = func(c chan<- os.Signal, _ ...os.Signal) { signals = c }
	exited := make(chan int, 1)
	exit = func(status int) { exited <- status }
	modes := make(chan string, 8)
	var stderr bytes.Buffer
	echo := guardEcho(func(mode string) error { modes <- mode; return nil }, &stderr)

	if err := echo(true); err != nil || <-modes != "echo" {
		t.Fatal("echo on")
	}
	if err := echo(false); err != nil || <-modes != "-echo" {
		t.Fatal("echo off")
	}
	signals <- os.Interrupt
	if status := <-exited; status != 130 || <-modes != "echo" || stderr.String() != "\n" {
		t.Fatalf("exited %d, stderr %q", status, stderr.String())
	}
	// Off and on again: no exit.
	if err := echo(false); err != nil || <-modes != "-echo" {
		t.Fatal("echo off")
	}
	if err := echo(true); err != nil || <-modes != "echo" {
		t.Fatal("echo on")
	}
	select {
	case status := <-exited:
		t.Fatalf("exited %d", status)
	default:
	}
	failing := guardEcho(func(string) error { return errors.New("not a tty") }, &stderr)
	if err := failing(false); err == nil {
		t.Fatal("no error")
	}
}
