//go:build ignore

// Command coverage is the coverage gate of scripts/check.sh: it reads a
// profile written by go test -coverprofile and fails unless every statement
// of the module is covered.
//
// A block may be left out only when the line it starts on ends with a line
// comment "// coverage:ignore <reason>", for a genuinely unreachable platform
// branch; the marker is read from the parsed comments, so text inside a
// string literal does not count. A marker without a reason is an error, every
// ignored block is printed, and a profile with no counted statements fails
// (it measured nothing). Usage:
//
//	go run scripts/coverage.go coverage.out
package main

import (
	"bufio"
	"fmt"
	"go/parser"
	"go/token"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
)

const modulePath = "github.com/terrylinooo/shieldon.go"

// marker matches the whole text of a line comment; group 1 is the reason.
var marker = regexp.MustCompile(`^//\s*coverage:ignore(?:\s+(\S.*))?$`)

type block struct {
	file      string
	startLine int
	endLine   int
	stmts     int
	covered   bool
}

func main() {
	if len(os.Args) != 2 {
		fmt.Fprintln(os.Stderr, "usage: go run scripts/coverage.go <profile>")
		os.Exit(2)
	}
	blocks, err := readProfile(os.Args[1])
	if err != nil {
		fmt.Fprintln(os.Stderr, "coverage:", err)
		os.Exit(2)
	}
	markers := map[string]map[int]string{}
	total, covered, ignored := 0, 0, 0
	var missed []block
	for _, b := range blocks {
		m, ok := markers[b.file]
		if !ok {
			m, err = readMarkers(b.file)
			if err != nil {
				fmt.Fprintln(os.Stderr, "coverage:", err)
				os.Exit(2)
			}
			markers[b.file] = m
		}
		if reason, ok := m[b.startLine]; ok {
			if reason == "" {
				fmt.Fprintf(os.Stderr, "coverage: %s:%d: \"// coverage:ignore\" needs a one-line justification\n", b.file, b.startLine)
				os.Exit(1)
			}
			fmt.Printf("  ignored: %s:%d-%d (%d statements): %s\n", b.file, b.startLine, b.endLine, b.stmts, reason)
			ignored += b.stmts
			continue
		}
		total += b.stmts
		if b.covered {
			covered += b.stmts
		} else {
			missed = append(missed, b)
		}
	}
	if total == 0 {
		fmt.Fprintf(os.Stderr, "coverage: the profile counts no statements (%d blocks, %d ignored statements); nothing was measured\n", len(blocks), ignored)
		os.Exit(1)
	}
	pct := float64(covered) * 100 / float64(total)
	fmt.Printf("total statement coverage: %.1f%% (%d/%d statements, %d ignored)\n", pct, covered, total, ignored)
	if covered == total {
		return
	}
	sort.Slice(missed, func(i, j int) bool {
		if missed[i].file != missed[j].file {
			return missed[i].file < missed[j].file
		}
		return missed[i].startLine < missed[j].startLine
	})
	for _, b := range missed {
		fmt.Fprintf(os.Stderr, "  not covered: %s:%d-%d (%d statements)\n", b.file, b.startLine, b.endLine, b.stmts)
	}
	fmt.Fprintln(os.Stderr, "coverage: total statement coverage must be 100.0%")
	os.Exit(1)
}

// readProfile merges the blocks of a profile; with -race (atomic mode) a
// block may appear once per package that ran it.
func readProfile(path string) ([]block, error) {
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	merged := map[string]*block{}
	var order []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		line := sc.Text()
		if line == "" || strings.HasPrefix(line, "mode:") {
			continue
		}
		// name.go:line.col,line.col numStmts count
		pos, rest, ok := strings.Cut(line, " ")
		if !ok {
			return nil, fmt.Errorf("malformed profile line %q", line)
		}
		fields := strings.Fields(rest)
		if len(fields) != 2 {
			return nil, fmt.Errorf("malformed profile line %q", line)
		}
		stmts, err1 := strconv.Atoi(fields[0])
		count, err2 := strconv.Atoi(fields[1])
		colon := strings.LastIndex(pos, ":")
		if err1 != nil || err2 != nil || colon < 0 {
			return nil, fmt.Errorf("malformed profile line %q", line)
		}
		name, span := pos[:colon], pos[colon+1:]
		start, end, _ := strings.Cut(span, ",")
		startLine, _ := strconv.Atoi(strings.SplitN(start, ".", 2)[0])
		endLine, _ := strconv.Atoi(strings.SplitN(end, ".", 2)[0])
		b, seen := merged[pos]
		if !seen {
			b = &block{file: localPath(name), startLine: startLine, endLine: endLine, stmts: stmts}
			merged[pos] = b
			order = append(order, pos)
		}
		b.covered = b.covered || count > 0
	}
	if err := sc.Err(); err != nil {
		return nil, err
	}
	out := make([]block, 0, len(order))
	for _, k := range order {
		out = append(out, *merged[k])
	}
	return out, nil
}

func localPath(name string) string {
	rel := strings.TrimPrefix(name, modulePath)
	rel = strings.TrimPrefix(rel, "/")
	return filepath.FromSlash(rel)
}

// readMarkers returns, per line of a Go file, the reason given by the
// ignore marker comment on that line ("" when the marker has no reason).
func readMarkers(path string) (map[int]string, error) {
	fset := token.NewFileSet()
	f, err := parser.ParseFile(fset, path, nil, parser.ParseComments)
	if err != nil {
		return nil, err
	}
	out := map[int]string{}
	for _, group := range f.Comments {
		for _, c := range group.List {
			if m := marker.FindStringSubmatch(strings.TrimSpace(c.Text)); m != nil {
				out[fset.Position(c.Pos()).Line] = m[1]
			}
		}
	}
	return out, nil
}
