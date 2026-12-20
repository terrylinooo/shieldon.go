package debug

import (
	"fmt"
	pf "fmt"
	stdlog "log"
	"os"
)

var _ = pf.Sprint

func Leftovers() {
	println("x")
	fmt.Println("x")
	pf.Printf("x")
	fmt.Fprintln(os.Stderr, "x")
	fmt.Fprintf(os.Stdout, "x")
	stdlog.Printf("x")
	stdlog.Fatal("x")
	os.Exit(1)
	fmt.Fprintln(nil, "allowed: not a standard stream")
	panic("no justification")
}

func Justified() {
	// unreachable: crypto/rand never fails on supported platforms.
	panic("ok")
}
