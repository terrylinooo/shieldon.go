package shieldon

// Architecture rules, the Go counterpart of tests/ArchTest.php in the PHP
// project. They read the source tree rather than run it, so they hold for
// packages that do not exist yet.
//
// Every rule is a checker that takes a source tree and returns its
// violations. The TestArch* tests run each checker on this module (they must
// find nothing) and on the fixtures under testdata/arch (they must find the
// planted violations), so a rule that silently stops firing fails too.
// scripts/check.sh runs them with -run '^TestArch'.

import (
	"bufio"
	"bytes"
	"fmt"
	"go/ast"
	"go/parser"
	"go/token"
	"io/fs"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"
)

const modulePath = "github.com/terrylinooo/shieldon.go"

// sourceFile is one parsed .go file of a source tree.
type sourceFile struct {
	path string // slash-separated, relative to the tree root
	dir  string // package directory, relative to the tree root ("." for root)
	file *ast.File
	src  []byte
	test bool
}

type tree struct {
	fset  *token.FileSet
	files []sourceFile
}

func (tr tree) pos(p token.Pos) string {
	position := tr.fset.Position(p)
	return fmt.Sprintf("%s:%d", filepath.ToSlash(position.Filename), position.Line)
}

// parseTree parses every .go file under root, skipping hidden, "_"-prefixed
// and testdata directories below it, and nested modules (a directory with a
// go.mod of its own, such as integration/), which are not part of this one.
func parseTree(root string) (tree, error) {
	tr := tree{fset: token.NewFileSet()}
	err := filepath.WalkDir(root, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.IsDir() {
			name := d.Name()
			if p != root && (strings.HasPrefix(name, ".") || strings.HasPrefix(name, "_") || name == "testdata") {
				return filepath.SkipDir
			}
			if _, err := os.Stat(filepath.Join(p, "go.mod")); p != root && err == nil {
				return filepath.SkipDir
			}
			return nil
		}
		if !strings.HasSuffix(p, ".go") {
			return nil
		}
		src, err := os.ReadFile(p)
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(root, p)
		if err != nil {
			return err
		}
		f, err := parser.ParseFile(tr.fset, filepath.ToSlash(rel), src, parser.ParseComments)
		if err != nil {
			return err
		}
		rel = filepath.ToSlash(rel)
		tr.files = append(tr.files, sourceFile{
			path: rel,
			dir:  path.Dir(rel),
			file: f,
			src:  src,
			test: strings.HasSuffix(rel, "_test.go"),
		})
		return nil
	})
	return tr, err
}

func mustParse(t *testing.T, root string) tree {
	t.Helper()
	tr, err := parseTree(root)
	if err != nil {
		t.Fatalf("parsing %s: %v", root, err)
	}
	if len(tr.files) == 0 {
		t.Fatalf("no Go files under %s", root)
	}
	return tr
}

// isStdlib reports whether an import path belongs to the standard library:
// its first element has no dot (the rule the go command itself uses).
func isStdlib(importPath string) bool {
	first, _, _ := strings.Cut(importPath, "/")
	return !strings.Contains(first, ".")
}

func isModule(importPath string) bool {
	return importPath == modulePath || strings.HasPrefix(importPath, modulePath+"/")
}

func importPath(imp *ast.ImportSpec) string {
	return strings.Trim(imp.Path.Value, `"`)
}

var majorVersion = regexp.MustCompile(`^v[0-9]+$`)

// importNames maps the local name of each import of f to its path
// (math/rand/v2 is "rand", an aliased import goes by its alias).
func importNames(f *ast.File) map[string]string {
	names := map[string]string{}
	for _, imp := range f.Imports {
		p := importPath(imp)
		name := path.Base(p)
		if majorVersion.MatchString(name) {
			name = path.Base(path.Dir(p))
		}
		if imp.Name != nil {
			name = imp.Name.Name
		}
		names[name] = p
	}
	return names
}

// libraryFiles are the non-test files outside scripts/ (dev-only commands).
func (tr tree) libraryFiles() []sourceFile {
	var out []sourceFile
	for _, f := range tr.files {
		if !f.test && f.dir != "scripts" && !strings.HasPrefix(f.dir, "scripts/") {
			out = append(out, f)
		}
	}
	return out
}

// ---- checkers ------------------------------------------------------------

// Every import in the tree, tests included, is the standard library or the
// module itself: no runtime and no test dependencies.
func checkImports(tr tree) []string {
	var v []string
	for _, f := range tr.files {
		for _, imp := range f.file.Imports {
			if p := importPath(imp); !isStdlib(p) && !isModule(p) {
				v = append(v, fmt.Sprintf("%s imports %s, which is neither stdlib nor this module", tr.pos(imp.Pos()), p))
			}
		}
	}
	return v
}

// Package names must not shadow the standard library packages the port leans
// on (PORTING.md: ipnet not net, httpx not http).
func checkPackageNames(tr tree) []string {
	shadowed := map[string]bool{
		"net": true, "http": true, "netip": true, "time": true, "log": true,
		"sql": true, "crypto": true, "image": true, "png": true, "context": true,
		"errors": true, "strings": true, "bytes": true, "json": true, "url": true,
		"rand": true, "hash": true, "io": true, "os": true, "sync": true, "fmt": true,
		"slog": true, "errgroup": true, "template": true, "embed": true,
	}
	var v []string
	for _, f := range tr.files {
		if name := strings.TrimSuffix(f.file.Name.Name, "_test"); shadowed[name] {
			v = append(v, fmt.Sprintf("%s: package %s shadows a standard library package", f.path, name))
		}
	}
	return v
}

// Library code reports through return values and the EventDispatcher (or an
// injected *slog.Logger), never by printing or exiting: the PHP "no debugging
// leftovers" rule (dd, dump, var_dump, print_r, ray). Package names are
// resolved through the file's imports, so an aliased fmt is caught too.
func checkDebugging(tr tree) []string {
	var v []string
	for _, f := range tr.libraryFiles() {
		names := importNames(f.file)
		ast.Inspect(f.file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			switch fn := call.Fun.(type) {
			case *ast.Ident:
				if (fn.Name == "print" || fn.Name == "println") && fn.Obj == nil {
					v = append(v, fmt.Sprintf("%s: call to builtin %s", tr.pos(call.Pos()), fn.Name))
				}
			case *ast.SelectorExpr:
				pkg, ok := fn.X.(*ast.Ident)
				if !ok || pkg.Obj != nil {
					return true
				}
				name := fn.Sel.Name
				switch names[pkg.Name] {
				case "fmt":
					if strings.HasPrefix(name, "Print") {
						v = append(v, fmt.Sprintf("%s: call to fmt.%s", tr.pos(call.Pos()), name))
					}
					if strings.HasPrefix(name, "Fprint") && len(call.Args) > 0 && isStdStream(call.Args[0], names) {
						v = append(v, fmt.Sprintf("%s: call to fmt.%s on a standard stream", tr.pos(call.Pos()), name))
					}
				case "log":
					v = append(v, fmt.Sprintf("%s: call to log.%s (use an injected *slog.Logger)", tr.pos(call.Pos()), name))
				case "os":
					if name == "Exit" {
						v = append(v, fmt.Sprintf("%s: call to os.Exit", tr.pos(call.Pos())))
					}
				}
			}
			return true
		})
	}
	return v
}

func isStdStream(e ast.Expr, names map[string]string) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && names[pkg.Name] == "os" && (sel.Sel.Name == "Stdout" || sel.Sel.Name == "Stderr")
}

// The enums package (the PHP "enums folder holds only enums" rule) declares
// no package-level variables; types, constants, functions and methods are
// allowed (cases() and tryFrom() become functions, see PORTING.md).
func checkEnums(tr tree) []string {
	var v []string
	for _, f := range tr.libraryFiles() {
		if f.dir != "enums" {
			continue
		}
		for _, decl := range f.file.Decls {
			if gd, ok := decl.(*ast.GenDecl); ok && gd.Tok == token.VAR {
				v = append(v, fmt.Sprintf("%s: the enums package must not declare variables", tr.pos(gd.Pos())))
			}
		}
	}
	return v
}

// enumKinds are the underlying types a Go enum is declared with.
var enumKinds = map[string]bool{
	"string": true, "int": true, "int8": true, "int16": true, "int32": true, "int64": true,
	"uint": true, "uint8": true, "uint16": true, "uint32": true, "uint64": true,
}

// Enums live only in package enums (the PHP "enums live only in the enums
// folder" rule): outside it, no package declares a type over a string or
// integer together with constants of that type.
func checkStrayEnums(tr tree) []string {
	type declared struct {
		pos  token.Pos
		file string
	}
	types := map[string]map[string]declared{} // dir -> type name -> declaration
	consts := map[string]map[string]bool{}    // dir -> type names with constants
	for _, f := range tr.libraryFiles() {
		if f.dir == "enums" {
			continue
		}
		for _, decl := range f.file.Decls {
			gd, ok := decl.(*ast.GenDecl)
			if !ok {
				continue
			}
			switch gd.Tok {
			case token.TYPE:
				for _, spec := range gd.Specs {
					ts := spec.(*ast.TypeSpec)
					if id, ok := ts.Type.(*ast.Ident); ok && enumKinds[id.Name] && ts.Assign == 0 {
						if types[f.dir] == nil {
							types[f.dir] = map[string]declared{}
						}
						types[f.dir][ts.Name.Name] = declared{ts.Pos(), f.path}
					}
				}
			case token.CONST:
				// A spec without a type or value repeats the one before it.
				var last string
				for _, spec := range gd.Specs {
					vs := spec.(*ast.ValueSpec)
					if vs.Type != nil || len(vs.Values) > 0 {
						last = ""
						if id, ok := vs.Type.(*ast.Ident); ok {
							last = id.Name
						} else if vs.Type == nil {
							// A conversion, Level(1), gives the constant its type.
							if call, ok := vs.Values[0].(*ast.CallExpr); ok {
								if id, ok := call.Fun.(*ast.Ident); ok {
									last = id.Name
								}
							}
						}
					}
					if last != "" {
						if consts[f.dir] == nil {
							consts[f.dir] = map[string]bool{}
						}
						consts[f.dir][last] = true
					}
				}
			}
		}
	}
	var v []string
	for dir, names := range types {
		for name, d := range names {
			if consts[dir][name] {
				v = append(v, fmt.Sprintf("%s: type %s has constants; enums belong in package enums", tr.pos(d.pos), name))
			}
		}
	}
	return v
}

// The contracts package holds only interfaces (the PHP "contracts are
// interfaces" rule): no structs, functions, variables or constants.
func checkContracts(tr tree) []string {
	var v []string
	for _, f := range tr.libraryFiles() {
		if f.dir != "contracts" {
			continue
		}
		for _, decl := range f.file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				v = append(v, fmt.Sprintf("%s: the contracts package must declare only interfaces, found func %s", tr.pos(d.Pos()), d.Name.Name))
			case *ast.GenDecl:
				switch d.Tok {
				case token.IMPORT:
				case token.TYPE:
					for _, spec := range d.Specs {
						ts := spec.(*ast.TypeSpec)
						if _, ok := ts.Type.(*ast.InterfaceType); !ok {
							v = append(v, fmt.Sprintf("%s: the contracts package must declare only interfaces, found type %s", tr.pos(ts.Pos()), ts.Name.Name))
						}
					}
				default:
					v = append(v, fmt.Sprintf("%s: the contracts package must declare only interfaces, found %s", tr.pos(d.Pos()), d.Tok))
				}
			}
		}
	}
	return v
}

// moduleImportsAllowed lists, for every library package, which module
// packages it may import (stdlib is always allowed); "" is the module's
// root. A package missing from it fails the gate, so a new package is
// placed in the dependency order deliberately. This keeps the leaves
// leaves, so later stages cannot create a cycle through them.
var moduleImportsAllowed = map[string][]string{
	"internal/phpstr": {},
	"enums":           {"internal/phpstr"},
	"contracts":       {},
	"ipnet":           {"enums", "internal/phpstr"},
	"clock":           {},
	"auth":            {"internal/phpstr"},
	"access":          {"enums"},
	"branding":        {"enums"},
	"dispatch":        {"contracts"},
	"dns":             {"contracts", "ipnet"},
	// events carries rules, visitors and verdicts since stage 3 (the
	// Firewall's events), and edge sync results since stage 8
	// (EdgeSynced, through the leaf edge/edgeresult, not edge itself, so
	// the Firewall does not compile in the edge providers); widen it again
	// only deliberately.
	"events":         {"edge/edgeresult", "enums", "inspection", "rules"},
	"internal/fakes": {"alerts", "contracts", "edge", "settings"},
	// FakeCaptcha sits apart: captcha's own tests import internal/fakes.
	"internal/fakes/fakecaptcha": {"captcha", "inspection"},
	// Stage 2: the detection stages and what they stand on.
	"internal/glob":        {},
	"internal/requestpath": {},
	"internal/atomicfile":  {},
	// terminal turns a terminal's echo off for panel.AdminCommand's passwords.
	"internal/terminal":  {},
	"inspection":         {"enums", "internal/phpstr", "internal/requestpath", "ipnet"},
	"inspection/filters": {"contracts", "enums", "inspection", "internal/phpstr", "ipnet"},
	"rules":              {"clock", "contracts", "enums", "inspection", "ipnet"},
	"probes":             {"inspection", "internal/glob", "internal/phpstr"},
	"honeypot":           {"inspection", "internal/atomicfile", "internal/phpstr"},
	"httpx":              {"enums", "inspection", "internal/atomicfile", "internal/phpstr", "internal/phpurl", "internal/requestpath", "ipnet"},
	"inspection/checks":  {"contracts", "dns", "enums", "honeypot", "inspection", "inspection/filters", "internal/phpstr", "ipnet", "probes", "rules"},
	// Stage 3: the components, the pipeline and the Firewall's events.
	"components": {"enums", "inspection", "internal/glob", "internal/phpstr", "internal/requestpath", "ipnet"},
	// The catalog (PHP PipelineCatalog, StageFactory) builds the built-in
	// stages from the settings in force and the stores they need.
	"pipeline": {"clock", "components", "contracts", "dns", "enums", "honeypot", "inspection", "inspection/checks", "inspection/filters", "ipnet",
		"probes", "rules", "settings", "storage"},
	// Stage 4: storage, logs and the dashboard's queries. edge holds the
	// edge values ported early for the edge state stores, and since stage
	// 7 the providers and the sync; it must not import alerts or events,
	// so that events.EdgeSynced can name edge.SyncResult.
	"internal/paging":    {},
	"internal/storeerr":  {},
	"logs":               {"clock", "enums", "inspection", "internal/paging", "internal/phpstr", "ipnet"},
	"edge":               {"clock", "contracts", "edge/edgeresult", "enums", "internal/errname", "internal/phpstr", "internal/phpurl", "internal/textlimit", "internal/vault", "ipnet", "rules"},
	"edge/edgeresult":    {"clock", "enums", "ipnet", "rules"},
	"internal/edgestate": {"edge", "internal/phpstr", "ipnet"},
	"storage":            {"clock", "components", "contracts", "edge", "enums", "internal/edgestate", "internal/paging", "internal/storeerr", "logs", "rules"},
	"storage/cachestore": {"clock", "contracts", "internal/storeerr", "storage"},
	"storage/filecache":  {"clock", "contracts", "internal/atomicfile"},
	"storage/sqlstore":   {"clock", "contracts", "edge", "enums", "internal/edgestate", "internal/storeerr", "logs", "rules", "storage"},
	"queries":            {"clock", "contracts", "enums", "logs", "rules"},
	"internal/storetest": {"alerts", "clock", "contracts", "edge", "enums", "logs", "rules"},
	// The SQL drivers of the SQL stores' tests (storage/sqlstore, panel).
	"internal/sqltest": {},
	// Stage 5: the CAPTCHAs. They read the visitor and the shared counter
	// store, nothing of the firewall.
	"captcha": {"contracts", "inspection", "internal/phpstr", "ipnet"},
	// Stage 6: the alerts. They read the ban events and the shared counter
	// store, and post through contracts.HTTPClient.
	"alerts": {"clock", "contracts", "dispatch", "enums", "events", "internal/errname", "internal/phpstr", "internal/phpurl", "internal/textlimit", "internal/vault"},
	// Stage 7: what the alerts and the edge drivers share (the secret
	// holder, the truncation and the safe naming of errors), moved out of
	// alerts so that edge needs nothing of it.
	"internal/vault":     {},
	"internal/textlimit": {},
	"internal/errname":   {},
	// PHP's parse_url(), which the visitor factory (the request path),
	// the alerts (the pieces of a URL to redact) and the AWS signer read
	// URLs with.
	"internal/phpurl": {"internal/phpstr"},
	// Stage 8: the run-time settings and the actions. settings reads the
	// stores' key rules and the stages' limits; the actions sit on top of
	// everything but the Firewall and the middleware.
	"settings": {"enums", "inspection", "internal/phpstr", "internal/vault", "ipnet", "probes", "storage"},
	"actions":  {"captcha", "clock", "contracts", "edge", "enums", "events", "inspection", "ipnet", "logs", "pipeline", "rules", "settings"},
	// The middleware sits on top: the Firewall (the module's root, ""),
	// the visitor factory, the CAPTCHA, the challenge action and the
	// deferred alerts; no library package imports it
	// (checkMiddlewareIsTop).
	"middleware": {"", "actions", "alerts", "captcha", "enums", "httpx", "inspection"},
	// The admin panel (P1) sits beside the middleware: the accounts' rules
	// and the second factor, the logo and the stores' helpers, the client
	// address as the middleware reads it (httpx), the in-memory counter
	// store (storage) and the SQL database its SQL stores share with the
	// firewall's (storage/sqlstore); it imports not the middleware. Its
	// pages (P2) read the firewall's stores and settings as they are
	// (edge, logs, rules, settings, pipeline, probes, queries), and the
	// module's version (""), but it builds no Firewall; it builds the
	// stages checked in memory (components, inspection/checks, honeypot)
	// for the Rule components page's dry run. It runs the edge sync
	// (actions.SyncEdge) as the settings in force set it up, and hears
	// the events that start one (events).
	"panel": {"", "access", "actions", "auth", "branding", "clock", "components", "contracts", "edge", "enums", "events", "honeypot", "httpx", "inspection", "inspection/checks",
		"internal/atomicfile", "internal/edgestate", "internal/phpstr", "internal/terminal", "ipnet", "logs", "pipeline", "probes", "queries", "rules",
		"settings", "storage", "storage/sqlstore"},
	// setup builds every store from a configuration (PHP's
	// config/shieldon.php), the catalog of the stages (pipeline), and the
	// Firewall, the challenge action and the panel's options over them;
	// the middleware stays the app's to build (checkMiddlewareIsTop).
	// cmd/shieldon, the command line, runs its command.
	"setup": {"", "actions", "clock", "components", "contracts", "edge", "enums", "httpx", "inspection", "inspection/checks", "ipnet", "logs",
		"panel", "pipeline", "probes", "rules", "settings", "storage", "storage/cachestore", "storage/filecache", "storage/sqlstore"},
	"cmd/shieldon": {"setup"},
	// The Firewall (stage 3): the pipeline runs through inspection, the
	// rules are its bans and allows, and it dispatches its events. It
	// compiles in neither the stores, the edge providers nor the alerts.
	"": {"clock", "contracts", "events", "inspection", "rules"},
}

// The middleware is the top of the module: no library package imports it,
// listed in moduleImportsAllowed or not, so it can never be pulled into
// the Firewall or a store. Its own package is the only importer (tests and
// examples of other packages may use it).
func checkMiddlewareIsTop(tr tree) []string {
	var v []string
	for _, f := range tr.libraryFiles() {
		if f.dir == "middleware" {
			continue
		}
		for _, imp := range f.file.Imports {
			if p := importPath(imp); p == modulePath+"/middleware" {
				v = append(v, fmt.Sprintf("%s: package %s must not import %s; nothing in the library sits above the middleware", tr.pos(imp.Pos()), f.dir, p))
			}
		}
	}
	return v
}

func checkDependencyDirection(tr tree) []string {
	var v []string
	unlisted := map[string]bool{}
	for _, f := range tr.libraryFiles() {
		dir := strings.TrimPrefix(f.dir, ".") // the root is "" in the map
		allowed, listed := moduleImportsAllowed[dir]
		if !listed {
			if !unlisted[f.dir] {
				unlisted[f.dir] = true
				v = append(v, fmt.Sprintf("package %s is not listed in moduleImportsAllowed; add it with the module packages it may import", f.dir))
			}
			continue
		}
		for _, imp := range f.file.Imports {
			p := importPath(imp)
			if !isModule(p) {
				continue
			}
			rel := strings.TrimPrefix(strings.TrimPrefix(p, modulePath), "/")
			if !slices.Contains(allowed, rel) {
				v = append(v, fmt.Sprintf("%s: package %s must not import %s", tr.pos(imp.Pos()), f.dir, p))
			}
		}
	}
	return v
}

// stagePackages are the packages whose types with an Inspect method are
// pipeline stages (PHP ArchTest: "rules are stages", "filters are stages";
// components.Stage too). A later package that declares stages joins it.
var stagePackages = []string{"components", "inspection/checks", "inspection/filters"}

// Every exported type of a stage package with an Inspect method asserts at
// compile time that it is a stage: var _ inspection.Stage = (*T)(nil), or
// inspection.DescribedStage. A type that drifts from the interface then
// fails to build instead of being skipped by the pipeline.
func checkStagesAreStages(tr tree) []string {
	type site struct {
		pos  token.Pos
		name string
	}
	inspects := map[string][]site{} // package dir -> types with Inspect
	asserted := map[string]map[string]bool{}
	for _, f := range tr.libraryFiles() {
		if !slices.Contains(stagePackages, f.dir) {
			continue
		}
		if asserted[f.dir] == nil {
			asserted[f.dir] = map[string]bool{}
		}
		for _, decl := range f.file.Decls {
			switch d := decl.(type) {
			case *ast.FuncDecl:
				if d.Recv == nil || d.Name.Name != "Inspect" || len(d.Recv.List) != 1 {
					continue
				}
				if name := receiverName(d.Recv.List[0].Type); ast.IsExported(name) {
					inspects[f.dir] = append(inspects[f.dir], site{d.Pos(), name})
				}
			case *ast.GenDecl:
				for _, spec := range d.Specs {
					vs, ok := spec.(*ast.ValueSpec)
					if !ok || len(vs.Names) != 1 || vs.Names[0].Name != "_" || !isStageInterface(vs.Type) || len(vs.Values) != 1 {
						continue
					}
					if name := assertedType(vs.Values[0]); name != "" {
						asserted[f.dir][name] = true
					}
				}
			}
		}
	}
	var v []string
	for dir, sites := range inspects {
		for _, s := range sites {
			if !asserted[dir][s.name] {
				v = append(v, fmt.Sprintf("%s: type %s has Inspect but no var _ inspection.Stage (or DescribedStage) assertion", tr.pos(s.pos), s.name))
			}
		}
	}
	return v
}

// receiverName returns T for a receiver of type T or *T.
func receiverName(e ast.Expr) string {
	if star, ok := e.(*ast.StarExpr); ok {
		e = star.X
	}
	if id, ok := e.(*ast.Ident); ok {
		return id.Name
	}
	return ""
}

// isStageInterface reports whether e is inspection.Stage or
// inspection.DescribedStage.
func isStageInterface(e ast.Expr) bool {
	sel, ok := e.(*ast.SelectorExpr)
	if !ok {
		return false
	}
	pkg, ok := sel.X.(*ast.Ident)
	return ok && pkg.Name == "inspection" && (sel.Sel.Name == "Stage" || sel.Sel.Name == "DescribedStage")
}

// assertedType returns T for (*T)(nil), T{} or &T{}.
func assertedType(e ast.Expr) string {
	if u, ok := e.(*ast.UnaryExpr); ok && u.Op == token.AND {
		e = u.X
	}
	switch x := e.(type) {
	case *ast.CallExpr:
		if paren, ok := x.Fun.(*ast.ParenExpr); ok {
			return receiverName(paren.X)
		}
	case *ast.CompositeLit:
		return receiverName(x.Type)
	}
	return ""
}

// Library code never panics for expected failures: a panic call outside
// tests needs a "// unreachable:" justification on the line above.
func checkPanics(tr tree) []string {
	var v []string
	for _, f := range tr.files {
		if f.test {
			continue
		}
		lines := strings.Split(string(f.src), "\n")
		ast.Inspect(f.file, func(n ast.Node) bool {
			call, ok := n.(*ast.CallExpr)
			if !ok {
				return true
			}
			if id, ok := call.Fun.(*ast.Ident); ok && id.Name == "panic" && id.Obj == nil {
				line := tr.fset.Position(call.Pos()).Line
				if line < 2 || !strings.Contains(lines[line-2], "// unreachable:") {
					v = append(v, fmt.Sprintf("%s: panic without an \"// unreachable:\" justification", tr.pos(call.Pos())))
				}
			}
			return true
		})
	}
	return v
}

// coverageMarker is the one escape hatch of the coverage gate; it must match
// scripts/coverage.go.
var coverageMarker = regexp.MustCompile(`^//\s*coverage:ignore(\s|$)`)

// Every file that uses "// coverage:ignore <reason>" is named in the
// Deviations section of PORTING.md, as the policy requires.
func checkCoverageMarkers(tr tree, porting string) []string {
	_, deviations, _ := strings.Cut(porting, "## Deviations from PHP")
	var v []string
	for _, f := range tr.libraryFiles() {
		for _, group := range f.file.Comments {
			for _, c := range group.List {
				if coverageMarker.MatchString(strings.TrimSpace(c.Text)) && !strings.Contains(deviations, "`"+f.path+"`") {
					v = append(v, fmt.Sprintf("%s: coverage:ignore in a file not listed under Deviations in PORTING.md", tr.pos(c.Pos())))
				}
			}
		}
	}
	return v
}

// ---- tests ---------------------------------------------------------------

type checker struct {
	name string
	run  func(tree) []string
}

func checkers(porting string) []checker {
	return []checker{
		{"imports", checkImports},
		{"package names", checkPackageNames},
		{"debugging", checkDebugging},
		{"enums", checkEnums},
		{"stray enums", checkStrayEnums},
		{"contracts", checkContracts},
		{"dependency direction", checkDependencyDirection},
		{"middleware is top", checkMiddlewareIsTop},
		{"stages are stages", checkStagesAreStages},
		{"panics", checkPanics},
		{"coverage markers", func(tr tree) []string { return checkCoverageMarkers(tr, porting) }},
	}
}

func readPorting(t *testing.T) string {
	t.Helper()
	data, err := os.ReadFile("PORTING.md")
	if err != nil {
		t.Fatalf("reading PORTING.md: %v", err)
	}
	return string(data)
}

// TestArchRules runs every rule on the module: none may report anything.
func TestArchRules(t *testing.T) {
	tr := mustParse(t, ".")
	for _, c := range checkers(readPorting(t)) {
		t.Run(c.name, func(t *testing.T) {
			for _, msg := range c.run(tr) {
				t.Error(msg)
			}
		})
	}
}

// TestArchRulesCatchViolations runs every rule on testdata/arch, where each
// violation is planted on purpose, and expects exactly those reports.
func TestArchRulesCatchViolations(t *testing.T) {
	tr := mustParse(t, filepath.Join("testdata", "arch"))
	porting := "## Deviations from PHP\n\n| `listed/ignored.go` | ... |\n"
	want := map[string][]string{
		"imports": {
			"thirdparty/thirdparty.go:3 imports example.com/dep, which is neither stdlib nor this module",
		},
		"package names": {
			"http/http.go: package http shadows a standard library package",
		},
		"debugging": {
			"debug/debug.go:13: call to builtin println",
			"debug/debug.go:14: call to fmt.Println",
			"debug/debug.go:15: call to fmt.Printf",
			"debug/debug.go:16: call to fmt.Fprintln on a standard stream",
			"debug/debug.go:17: call to fmt.Fprintf on a standard stream",
			"debug/debug.go:18: call to log.Printf (use an injected *slog.Logger)",
			"debug/debug.go:19: call to log.Fatal (use an injected *slog.Logger)",
			"debug/debug.go:20: call to os.Exit",
		},
		"enums": {
			"enums/enums.go:13: the enums package must not declare variables",
		},
		"stray enums": {
			"strayenum/size.go:3: type Size has constants; enums belong in package enums",
			"strayenum/strayenum.go:23: type Level has constants; enums belong in package enums",
			"strayenum/strayenum.go:3: type Color has constants; enums belong in package enums",
		},
		"contracts": {
			"contracts/contracts.go:10: the contracts package must declare only interfaces, found type Impl",
			"contracts/contracts.go:13: the contracts package must declare only interfaces, found func New",
			"contracts/contracts.go:15: the contracts package must declare only interfaces, found const",
			"contracts/contracts.go:17: the contracts package must declare only interfaces, found var",
		},
		"dependency direction": {
			"contracts/contracts.go:3: package contracts must not import github.com/terrylinooo/shieldon.go/enums",
			"enums/enums.go:3: package enums must not import github.com/terrylinooo/shieldon.go/ipnet",
			"ipnet/ipnet.go:4: package ipnet must not import github.com/terrylinooo/shieldon.go/contracts",
			"package debug is not listed in moduleImportsAllowed; add it with the module packages it may import",
			"package http is not listed in moduleImportsAllowed; add it with the module packages it may import",
			"package listed is not listed in moduleImportsAllowed; add it with the module packages it may import",
			"package strayenum is not listed in moduleImportsAllowed; add it with the module packages it may import",
			"package thirdparty is not listed in moduleImportsAllowed; add it with the module packages it may import",
			"package topimport is not listed in moduleImportsAllowed; add it with the module packages it may import",
			"package unlisted is not listed in moduleImportsAllowed; add it with the module packages it may import",
		},
		"middleware is top": {
			"topimport/topimport.go:3: package topimport must not import github.com/terrylinooo/shieldon.go/middleware; nothing in the library sits above the middleware",
		},
		"stages are stages": {
			"inspection/filters/filters.go:28: type Unasserted has Inspect but no var _ inspection.Stage (or DescribedStage) assertion",
		},
		"panics": {
			"debug/debug.go:22: panic without an \"// unreachable:\" justification",
		},
		"coverage markers": {
			"unlisted/ignored.go:5: coverage:ignore in a file not listed under Deviations in PORTING.md",
		},
	}
	for _, c := range checkers(porting) {
		t.Run(c.name, func(t *testing.T) {
			got := c.run(tr)
			slices.Sort(got)
			if !slices.Equal(got, want[c.name]) {
				t.Errorf("violations:\n got %q\nwant %q", got, want[c.name])
			}
		})
	}
}

func TestArchGoModHasNoRequirements(t *testing.T) {
	data, err := os.ReadFile("go.mod")
	if err != nil {
		t.Fatalf("reading go.mod: %v", err)
	}
	sc := bufio.NewScanner(bytes.NewReader(data))
	for sc.Scan() {
		line := strings.TrimSpace(sc.Text())
		if strings.HasPrefix(line, "require") {
			t.Errorf("go.mod must not require modules, found %q", line)
		}
	}
	if !strings.Contains(string(data), "module "+modulePath+"\n") {
		t.Errorf("go.mod must declare module %s", modulePath)
	}
}

// The go command's own view, transitive dependencies included.
func TestArchDependencyGraphIsStdlibOnly(t *testing.T) {
	out, err := exec.Command("go", "list", "-deps", "-test",
		"-f", "{{if not .Standard}}{{.ImportPath}}{{end}}", "./...").Output()
	if err != nil {
		t.Fatalf("go list: %v", err)
	}
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		// -test lists test variants as "pkg [pkg.test]" and "pkg.test", and
		// an external test package as "pkg_test".
		p, _, _ := strings.Cut(strings.TrimSpace(line), " ")
		p = strings.TrimSuffix(strings.TrimSuffix(p, ".test"), "_test")
		if p == "" || isModule(p) {
			continue
		}
		t.Errorf("non-stdlib dependency: %s", line)
	}
}

// TestArchCoverageGate builds scripts/coverage.go and checks that it fails on
// an empty profile, an uncovered block, a marker without a reason and a
// marker inside a string, and passes on a fully covered profile.
func TestArchCoverageGate(t *testing.T) {
	dir := t.TempDir()
	bin := filepath.Join(dir, "coverage")
	if out, err := exec.Command("go", "build", "-o", bin, filepath.Join("scripts", "coverage.go")).CombinedOutput(); err != nil {
		t.Fatalf("building scripts/coverage.go: %v\n%s", err, out)
	}
	src := strings.Join([]string{
		"package p",
		"",
		"func a() {}",
		"func b() {} // coverage:ignore unreachable on this platform",
		"func c() {} // coverage:ignore",
		`func d() { _ = "// coverage:ignore not a comment" }`,
		"",
	}, "\n")
	if err := os.WriteFile(filepath.Join(dir, "p.go"), []byte(src), 0o600); err != nil {
		t.Fatal(err)
	}
	line := func(n, count int) string {
		return fmt.Sprintf("%s/p.go:%d.10,%d.12 1 %d\n", modulePath, n, n, count)
	}
	cases := []struct {
		name    string
		profile string
		pass    bool
	}{
		{"covered", line(3, 1), true},
		{"ignored with a reason", line(3, 1) + line(4, 0), true},
		{"empty profile", "", false},
		{"no statements counted", line(4, 0), false},
		{"uncovered", line(3, 0), false},
		{"marker without a reason", line(3, 1) + line(5, 0), false},
		{"marker inside a string", line(3, 1) + line(6, 0), false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			profile := filepath.Join(dir, "profile.out")
			if err := os.WriteFile(profile, []byte("mode: atomic\n"+tc.profile), 0o600); err != nil {
				t.Fatal(err)
			}
			cmd := exec.Command(bin, profile)
			cmd.Dir = dir
			out, err := cmd.CombinedOutput()
			if pass := err == nil; pass != tc.pass {
				t.Errorf("pass = %v, want %v\n%s", pass, tc.pass, out)
			}
		})
	}
}
