// Package terminal turns a terminal's echo off while a password is typed:
// panel.AdminCommand (and so setup.Command and cmd/shieldon) uses it when
// its standard input is a terminal, so an app's own command line asks for
// a password as the stock one does.
package terminal

import (
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"syscall"
)

// notify, stop and raise are signal.Notify, signal.Stop and sending a
// signal to this process; variables so the tests can deliver a signal
// without receiving it.
var (
	notify = signal.Notify
	stop   = signal.Stop
	raise  = func(sig os.Signal) error {
		// FindProcess always succeeds on Unix, where stty is.
		p, _ := os.FindProcess(os.Getpid())
		return p.Signal(sig)
	}
)

// IsTerminal reports whether f is a character device, as a terminal is.
func IsTerminal(f *os.File) bool {
	info, err := f.Stat()
	return err == nil && info.Mode()&os.ModeCharDevice != 0
}

// Echo returns a function that turns the echo of the terminal tty off and
// on with the stty command (run with tty as its input; where stty is
// missing, as on Windows, it fails and the password is not asked for).
// While the echo is off, an interrupt (Ctrl-C) or SIGTERM turns it on
// again and is then sent on to the process, which ends as it would have,
// or goes to the app's own handler: the terminal is never left without
// echo.
func Echo(tty *os.File, stderr io.Writer) func(on bool) error {
	return guard(func(mode string) error {
		cmd := exec.Command("stty", mode) // NOSONAR: the operator's own PATH, in their own terminal
		cmd.Stdin = tty
		return cmd.Run()
	}, stderr)
}

// guard turns the echo off and on with set ("-echo", "echo"), and on
// again at a signal while it is off.
func guard(set func(mode string) error, stderr io.Writer) func(on bool) error {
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
		go func(done <-chan struct{}, stop func(chan<- os.Signal), raise func(os.Signal) error) {
			defer stop(signals)
			select {
			case sig := <-signals:
				_ = set("echo")
				fmt.Fprintln(stderr)
				stop(signals)
				_ = raise(sig)
			case <-done:
			}
		}(done, stop, raise)
		return nil
	}
}
