package terminal

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"syscall"
	"testing"
)

// A terminal is a character device; /dev/null is one too, which stty
// refuses as it is no terminal.
func TestIsTerminal(t *testing.T) {
	null, err := os.Open(os.DevNull)
	if err != nil {
		t.Skip("no", os.DevNull)
	}
	defer null.Close()
	path := filepath.Join(t.TempDir(), "stdin")
	_ = os.WriteFile(path, nil, 0o600)
	file, _ := os.Open(path)
	defer file.Close()
	if !IsTerminal(null) || IsTerminal(file) {
		t.Fatal("IsTerminal")
	}
	if err := Echo(null, io.Discard)(true); err == nil {
		t.Fatal("stty turned the echo of /dev/null on")
	}
	_ = file.Close()
	if IsTerminal(file) {
		t.Fatal("a closed file is a terminal")
	}
}

// Ctrl-C while the echo is off turns it on again, then goes on to the
// process; once the echo is on, a signal is no longer the guard's.
func TestASignalTurnsTheEchoBackOn(t *testing.T) {
	savedNotify, savedStop, savedRaise := notify, stop, raise
	t.Cleanup(func() { notify, stop, raise = savedNotify, savedStop, savedRaise })
	var signals chan<- os.Signal
	notify = func(c chan<- os.Signal, _ ...os.Signal) { signals = c }
	stop = func(chan<- os.Signal) {}
	raised := make(chan os.Signal, 1)
	raise = func(sig os.Signal) error { raised <- sig; return nil }
	modes := make(chan string, 8)
	var stderr bytes.Buffer
	echo := guard(func(mode string) error { modes <- mode; return nil }, &stderr)

	if err := echo(true); err != nil || <-modes != "echo" {
		t.Fatal("echo on")
	}
	if err := echo(false); err != nil || <-modes != "-echo" {
		t.Fatal("echo off")
	}
	signals <- os.Interrupt
	if sig := <-raised; sig != os.Interrupt || <-modes != "echo" || stderr.String() != "\n" {
		t.Fatalf("raised %v, stderr %q", sig, stderr.String())
	}
	// Off and on again: nothing raised.
	if err := echo(false); err != nil || <-modes != "-echo" {
		t.Fatal("echo off")
	}
	if err := echo(true); err != nil || <-modes != "echo" {
		t.Fatal("echo on")
	}
	select {
	case sig := <-raised:
		t.Fatalf("raised %v", sig)
	default:
	}
	failing := guard(func(string) error { return errors.New("not a tty") }, &stderr)
	if err := failing(false); err == nil {
		t.Fatal("no error")
	}
}

// raise sends the signal to this process: signal 0 only checks it is
// there.
func TestRaise(t *testing.T) {
	if err := raise(syscall.Signal(0)); err != nil {
		t.Fatal(err)
	}
}
