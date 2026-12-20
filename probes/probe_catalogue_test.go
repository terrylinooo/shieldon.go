package probes_test

import (
	"errors"
	"fmt"
	"reflect"
	"strings"
	"testing"
	"time"

	"github.com/terrylinooo/shieldon.go/httpx"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/probes"
)

func catalogue(t *testing.T, groups []probes.ProbeGroup, exceptions []string) *probes.ProbeCatalogue {
	t.Helper()
	c, err := probes.NewProbeCatalogue(groups, exceptions)
	if err != nil {
		t.Fatal(err)
	}
	return c
}

func probeAt(c *probes.ProbeCatalogue, raw string) (probes.ProbeMatch, bool) {
	return c.Find(httpx.NormalizePath(raw))
}

// PHP ProbeCatalogueTest: "finds the group and the pattern of a path, and the exception that lets it through"
func TestProbeCatalogueFindsTheGroupAndThePatternOfAPath(t *testing.T) {
	c := catalogue(t, []probes.ProbeGroup{
		{Name: "custom", Patterns: []string{"/old-admin/"}},
		{Name: "dotfiles", Patterns: []string{"**/.env", "**/.git/"}},
		{Name: "wordpress", Patterns: []string{"**/wp-login.php"}},
	}, []string{"/blog/wp-login.php"})
	for path, want := range map[string]probes.ProbeMatch{
		"/api/.env":          {Path: "/api/.env", Group: "dotfiles", Pattern: "**/.env"},
		"/old-admin/users":   {Path: "/old-admin/users", Group: "custom", Pattern: "/old-admin/"},
		"/blog/wp-login.php": {Path: "/blog/wp-login.php", Group: "wordpress", Pattern: "**/wp-login.php", Exception: "/blog/wp-login.php"},
	} {
		if got, ok := c.Find(path); !ok || got != want {
			t.Errorf("%s: %+v", path, got)
		}
	}
	if match, _ := c.Find("/blog/wp-login.php"); match.IsProbe() || c.IsProbe("/blog/wp-login.php") || !c.IsProbe("/wp-login.php") {
		t.Fatal("exception")
	}
	for _, path := range []string{"/", "/about"} {
		if _, ok := c.Find(path); ok {
			t.Errorf("%s found", path)
		}
	}
	if c.Count() != 4 {
		t.Fatal(c.Count())
	}
}

// PHP ProbeCatalogueTest: "tries the groups in their order, so the first that matches names the path"
func TestProbeCatalogueTriesTheGroupsInTheirOrder(t *testing.T) {
	c := catalogue(t, []probes.ProbeGroup{{Name: "first", Patterns: []string{"/*.php"}}, {Name: "second", Patterns: []string{"/info.php"}}}, nil)
	if match, _ := c.Find("/info.php"); match.Group != "first" {
		t.Fatal(match.Group)
	}
}

// PHP ProbeCatalogueTest: "reads every spelling of a probe as the probe"
func TestProbeCatalogueReadsEverySpellingOfAProbeAsTheProbe(t *testing.T) {
	c := catalogue(t, []probes.ProbeGroup{{Name: "dotfiles", Patterns: []string{"**/.env"}}}, nil)
	for _, raw := range []string{
		"/.env", "/%2eenv", "/%2Eenv", "//.env", "/./.env", "/x/../.env", "/.ENV", "/.env.", "/.env%20", "/.env..",
		"/.env%00.txt", `/x\..\.env`, "/.env/",
	} {
		if match, ok := probeAt(c, raw); !ok || match.Path != "/.env" {
			t.Errorf("%s: %+v", raw, match)
		}
	}
}

// PHP ProbeCatalogueTest: "takes no legitimate path for a probe"
func TestProbeCatalogueTakesNoLegitimatePathForAProbe(t *testing.T) {
	c := catalogue(t, probes.Groups(probes.DefaultOff()), nil)
	for _, raw := range []string{
		"/", "/robots.txt", "/favicon.ico", "/sitemap.xml", "/ads.txt", "/manifest.json", "/apple-touch-icon.png",
		"/.well-known/security.txt", "/.well-known/acme-challenge/abc", "/.well-known/appspecific/com.chrome.devtools.json",
		"/login", "/admin", "/admin/users", "/dashboard", "/api/users", "/api/v1/orders", "/blog/how-to-use-dotenv",
		"/docs/environment", "/wp-content/uploads/2019/05/photo.jpg", "/shop/backup-plans", "/settings", "/config",
		"/assets/app.js", "/build/assets/app-4f3a.css", "/storage/avatars/a.png", "/livewire/update", "/sanctum/csrf-cookie",
		"/up", "/shieldon", "/shieldon/challenge", "/index.php", "/downloads/report.zip", "/files/archive.tar.gz",
		// Ordinary words a site may use below its root.
		"/settings/backups", "/account/backup", "/tools/adminer", "/team/pma", "/products/actuator", "/docs/horizon",
	} {
		if match, ok := probeAt(c, raw); ok {
			t.Errorf("%s: %+v", raw, match)
		}
	}
}

// PHP ProbeCatalogueTest: "takes the paths scanners try for probes, in their groups"
func TestProbeCatalogueTakesThePathsScannersTryForProbesInTheirGroups(t *testing.T) {
	c := catalogue(t, probes.DefaultGroups(), nil)
	for _, pair := range [][2]string{
		{"/.env", "dotfiles"}, {"/laravel/.env.production", "dotfiles"}, {"/.git/config", "dotfiles"}, {"/.aws/credentials", "dotfiles"},
		{"/.DS_Store", "dotfiles"}, {"/.svn/entries", "dotfiles"}, {"/.htpasswd", "dotfiles"},
		{"/wp-login.php", "wordpress"}, {"/blog/xmlrpc.php", "wordpress"}, {"/wp-admin/setup-config.php", "wordpress"},
		{"/wp-config.php.bak", "wordpress"}, {"/wp-includes/wlwmanifest.xml", "wordpress"}, {"/wp-content/plugins/revslider/x", "wordpress"},
		{"/phpMyAdmin/index.php", "db_admin"}, {"/pma/", "db_admin"}, {"/adminer-4.8.1.php", "db_admin"},
		{"/phpinfo.php", "server_info"}, {"/info.php", "server_info"}, {"/server-status", "server_info"},
		{"/core/install.php", "cms"}, {"/administrator/manifests/files/joomla.xml", "cms"}, {"/app/etc/env.php", "cms"},
		{"/_ignition/execute-solution", "frameworks"}, {"/telescope/requests", "frameworks"}, {"/actuator/env", "frameworks"},
		{"/vendor/phpunit/phpunit/src/Util/PHP/eval-stdin.php", "frameworks"}, {"/lib/phpunit/src/Util/PHP/eval-stdin.php", "frameworks"},
		{"/config.json", "config_files"}, {"/config.php.bak", "config_files"}, {"/web.config", "config_files"}, {"/docker-compose.yml", "config_files"},
		{"/backup.sql", "backups"}, {"/backups/db.tar", "backups"}, {"/backup", "backups"}, {"/db/dump.sql.gz", "backups"}, {"/backup.zip", "backups"}, {"/site.tar.gz", "backups"}, {"/index.php.bak", "backups"},
		{"/shell.php", "webshells"}, {"/wp-content/uploads/shell1.php", "webshells"}, {"/uploads/c99.php", "webshells"}, {"/alfa-rex.php", "webshells"},
		{"/boaform/admin/formLogin", "devices"}, {"/cgi-bin/luci", "devices"}, {"/HNAP1/", "devices"}, {"/+CSCOE+/logon.html", "devices"}, {"/owa/auth/logon.aspx", "devices"},
		{"/random.php", "php_files"}, {"/default.aspx", "php_files"},
	} {
		if match, ok := probeAt(c, pair[0]); !ok || match.Group != pair[1] {
			t.Errorf("%s: %+v", pair[0], match)
		}
	}
}

// PHP ProbeCatalogueTest: "compiles the shipped catalogue, with groups named as the settings take them"
func TestProbeCatalogueCompilesTheShippedCatalogue(t *testing.T) {
	groups := probes.DefaultGroups()
	var names []string
	total := 0
	for _, g := range groups {
		names = append(names, g.Name)
		total += len(g.Patterns)
	}
	if !reflect.DeepEqual(names, []string{"dotfiles", "wordpress", "db_admin", "server_info", "cms", "frameworks", "config_files", "backups", "webshells", "devices", "php_files"}) {
		t.Fatal(names)
	}
	if catalogue(t, groups, nil).Count() != total {
		t.Fatal("count")
	}
	if !reflect.DeepEqual(probes.DefaultOff(), []string{probes.PHPFilesGroup}) {
		t.Fatal("off")
	}
	has := func(groups []probes.ProbeGroup, name string) bool {
		for _, g := range groups {
			if g.Name == name {
				return true
			}
		}
		return false
	}
	if has(probes.Groups(probes.DefaultOff()), "php_files") {
		t.Fatal("php_files on by default")
	}
	if some := probes.Groups([]string{"dotfiles", "wordpress"}); !has(some, "php_files") || has(some, "dotfiles") {
		t.Fatal("groups off")
	}
	groups[0].Patterns[0] = "changed"
	if probes.DefaultGroups()[0].Patterns[0] != "**/.env" {
		t.Fatal("DefaultGroups is not a fresh copy")
	}
}

// PHP ProbeCatalogueTest: "compares paths by segment, a NUL ending one, trailing dots and spaces dropped, a backslash read as a slash"
func TestProbeCatalogueComparesPathsBySegment(t *testing.T) {
	for path, want := range map[string][]string{
		"/A/./b//c/../D.. /e%00f": {"a", "b", "d", "e%00f"},
		"/a/b\x00c/...":           {"a", "b"},
		`/a\b/../c`:               {"a", "c"},
		"/../..":                  {},
	} {
		if got, ok := probes.Segments(path); !ok || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %q", path, got)
		}
	}
	long := "/" + strings.Repeat("a", probes.MaxPath)
	if _, ok := probes.Segments(long); ok {
		t.Fatal("long path read")
	}
	if _, ok := catalogue(t, []probes.ProbeGroup{{Name: "g", Patterns: []string{"/aaa/"}}}, nil).Find(long); ok {
		t.Fatal("long path found")
	}
}

// PHP ProbeCatalogueTest: "refuses a group name, a pattern or a catalogue that does not fit"
func TestProbeCatalogueRefusesAGroupNameAPatternOrACatalogueThatDoesNotFit(t *testing.T) {
	many := func(pattern string) []string {
		list := make([]string, probes.MaxPatterns+1)
		for i := range list {
			list[i] = pattern
		}
		return list
	}
	for name, c := range map[string]struct {
		groups     []probes.ProbeGroup
		exceptions []string
		message    string
	}{
		"a name in capitals":  {[]probes.ProbeGroup{{Name: "Dotfiles", Patterns: []string{"/.env"}}}, nil, `"Dotfiles" is not a probe group name`},
		"a number for a name": {[]probes.ProbeGroup{{Name: "3", Patterns: []string{"/.env"}}}, nil, `"3" is not a probe group name`},
		"a bad pattern":       {[]probes.ProbeGroup{{Name: "g", Patterns: []string{".env"}}}, nil, `Probe pattern ".env" must start with`},
		"a bad exception":     {[]probes.ProbeGroup{{Name: "g", Patterns: []string{"/.env"}}}, []string{"/a/../b"}, `may not hold a "." or ".." segment`},
		"too many patterns":   {[]probes.ProbeGroup{{Name: "g", Patterns: many("/.env")}}, nil, "at most 5000 patterns, 5001 given"},
		"too many exceptions": {[]probes.ProbeGroup{{Name: "g", Patterns: []string{"/.env"}}}, many("/.env"), "at most 5000 exceptions, 5001 given"},
	} {
		_, err := probes.NewProbeCatalogue(c.groups, c.exceptions)
		if !errors.Is(err, probes.ErrInvalidProbePattern) || !strings.Contains(err.Error(), c.message) {
			t.Errorf("%s: %v", name, err)
		}
	}
	// PHP's "a pattern that is not a string" cannot be written in Go.
}

// PHP ProbeCatalogueTest: "stays fast on a long path of many segments"
func TestProbeCatalogueStaysFastOnALongPathOfManySegments(t *testing.T) {
	c := catalogue(t, probes.DefaultGroups(), nil)
	path := strings.Repeat("/phpmyadmin-x", 600)
	start := time.Now()
	for range 20 {
		c.Find(path + "/abc")
	}
	if elapsed := time.Since(start); elapsed > 2*time.Second {
		t.Fatal(elapsed)
	}
}

// PHP ProbeCatalogueTest: "says whether a pattern or an exception it cannot use is at fault"
func TestProbeCatalogueSaysWhetherAPatternOrAnExceptionIsAtFault(t *testing.T) {
	numbered := make([]string, probes.MaxPatterns+1)
	for i := range numbered {
		numbered[i] = fmt.Sprintf("/p%dx", i+1)
	}
	for name, c := range map[string]struct {
		groups       []probes.ProbeGroup
		exceptions   []string
		inExceptions bool
	}{
		"a pattern":           {[]probes.ProbeGroup{{Name: "x", Patterns: []string{"nope"}}}, nil, false},
		"too many patterns":   {[]probes.ProbeGroup{{Name: "x", Patterns: numbered}}, nil, false},
		"an exception":        {nil, []string{"nope"}, true},
		"too many exceptions": {nil, numbered, true},
	} {
		_, err := probes.NewProbeCatalogue(c.groups, c.exceptions)
		var invalid *probes.InvalidProbePatternError
		if !errors.As(err, &invalid) || invalid.InExceptions != c.inExceptions {
			t.Errorf("%s: %v", name, err)
		}
	}
}

// PHP StaticAppRoutesTest: "says which path of the app's list takes a visitor's path, compared as the probes are"
func TestStaticAppRoutesSaysWhichPathOfTheAppsListTakesAVisitorsPath(t *testing.T) {
	routes, err := probes.NewStaticAppRoutes([]string{"/info.php", "/admin/", "**/status.json"})
	if err != nil {
		t.Fatal(err)
	}
	for path, want := range map[string]string{"/%69nfo.PHP": "/info.php", "/admin/backups": "/admin/", "/api/status.json": "**/status.json"} {
		if got, ok := routes.Answering(visitorAt(t, path)); !ok || got != want {
			t.Errorf("%s: %q", path, got)
		}
	}
	if got, ok := routes.Answering(visitorAt(t, "/.env")); ok {
		t.Fatal(got)
	}
}

// PHP StaticAppRoutesTest: "lets the app's paths through the probes stage" is
// in inspection/checks (probe_rule_test.go): checks imports probes.

// PHP StaticAppRoutesTest: "refuses a path that is not a pattern"
func TestStaticAppRoutesRefusesAPathThatIsNotAPattern(t *testing.T) {
	if _, err := probes.NewStaticAppRoutes([]string{"info.php"}); !errors.Is(err, probes.ErrInvalidProbePattern) || !strings.Contains(err.Error(), "must start with") {
		t.Fatal(err)
	}
}

func visitorAt(t *testing.T, path string) *inspection.Visitor {
	t.Helper()
	v, err := inspection.NewVisitor(inspection.VisitorParams{IP: "192.0.2.1", Path: path})
	if err != nil {
		t.Fatal(err)
	}
	return v
}

func TestIsGroupNameAndIsPatternSyntaxCheckWhatTheSettingsStore(t *testing.T) {
	for name, want := range map[string]bool{"dotfiles": true, "php_files": true, "a1": true, "1a": false, "Dotfiles": false, "": false, strings.Repeat("a", 33): false} {
		if got := probes.IsGroupName(name); got != want {
			t.Errorf("IsGroupName(%q) = %v", name, got)
		}
	}
	for pattern, want := range map[string]bool{"/.env": true, "**/.git/": true, "/": false, "/a b": false, "/" + strings.Repeat("a", 200): false} {
		if got := probes.IsPatternSyntax(pattern); got != want {
			t.Errorf("IsPatternSyntax(%q) = %v", pattern, got)
		}
	}
}
