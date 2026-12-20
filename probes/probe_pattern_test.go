package probes_test

import (
	"errors"
	"reflect"
	"strings"
	"testing"

	"github.com/terrylinooo/shieldon.go/probes"
)

func probeSegments(path string) []string {
	segments, _ := probes.Segments(path)
	return segments
}

func parse(t *testing.T, pattern string) probes.ProbePattern {
	t.Helper()
	p, err := probes.ParsePattern(pattern)
	if err != nil {
		t.Fatal(err)
	}
	return p
}

// PHP ProbePatternTest: "reads a pattern from the root, at any depth, as a directory, in lower case"
func TestProbePatternReadsAPatternFromTheRootAtAnyDepthAsADirectoryInLowerCase(t *testing.T) {
	exact := parse(t, "/WP-Login.php")
	literal, ok := exact.Literal()
	if exact.Pattern() != "/wp-login.php" || exact.Anywhere() || exact.Directory() || !reflect.DeepEqual(exact.Segments(), []string{"wp-login.php"}) || !ok || literal != "wp-login.php" {
		t.Fatalf("%+v", exact)
	}
	if anywhere := parse(t, "**/.env"); !anywhere.Anywhere() || !reflect.DeepEqual(anywhere.Segments(), []string{".env"}) {
		t.Fatalf("%+v", anywhere)
	}
	if directory := parse(t, "/wp-admin/"); !directory.Directory() || !reflect.DeepEqual(directory.Segments(), []string{"wp-admin"}) {
		t.Fatalf("%+v", directory)
	}
	if literal, _ := parse(t, "**/*/vendor/phpunit/").Literal(); literal != "vendor" {
		t.Fatal(literal)
	}
	if _, ok := parse(t, "/*.sql").Literal(); ok {
		t.Fatal("literal of /*.sql")
	}
}

// PHP ProbePatternTest: "matches the path it names, and no other"
func TestProbePatternMatchesThePathItNamesAndNoOther(t *testing.T) {
	for name, c := range map[string]struct {
		pattern string
		yes, no []string
	}{
		"exact, from the root":          {"/wp-login.php", []string{"/wp-login.php", "/WP-LOGIN.PHP"}, []string{"/blog/wp-login.php", "/wp-login.php/x", "/wp-login.phps", "/"}},
		"at any depth":                  {"**/.env", []string{"/.env", "/api/.env", "/a/b/c/.env"}, []string{"/.env/x", "/.envy", "/x.env", "/.environment"}},
		"a directory":                   {"/wp-admin/", []string{"/wp-admin", "/wp-admin/", "/wp-admin/install.php"}, []string{"/blog/wp-admin", "/wp-administrator"}},
		"a directory at any depth":      {"**/.git/", []string{"/.git", "/.git/config", "/app/.git/HEAD"}, []string{"/.gitignore", "/git/config"}},
		"a star in a segment":           {"/*.sql", []string{"/dump.sql", "/.sql"}, []string{"/db/dump.sql", "/dump.sql.gz", "/dump.sqlite"}},
		"a star at any depth":           {"**/phpmyadmin*/", []string{"/phpmyadmin", "/phpMyAdmin-5.2.1/index.php", "/tools/phpmyadmin2/"}, []string{"/my-phpmyadmin", "/php/myadmin"}},
		"several segments at any depth": {"**/vendor/phpunit/", []string{"/vendor/phpunit/phpunit/src/Util/PHP/eval-stdin.php", "/laravel/vendor/phpunit"}, []string{"/vendor/phpunitx", "/phpunit/vendor"}},
		"several segments, a file":      {"**/sites/default/settings.php", []string{"/sites/default/settings.php", "/drupal/sites/default/settings.php"}, []string{"/sites/default/settings.php/x", "/default/settings.php"}},
	} {
		parsed := parse(t, c.pattern)
		for _, path := range c.yes {
			if !parsed.Matches(probeSegments(path)) {
				t.Errorf("%s: %s should match %s", name, c.pattern, path)
			}
		}
		for _, path := range c.no {
			if parsed.Matches(probeSegments(path)) {
				t.Errorf("%s: %s should not match %s", name, c.pattern, path)
			}
		}
	}
}

// PHP ProbePatternTest: "refuses a pattern that does not fit"
func TestProbePatternRefusesAPatternThatDoesNotFit(t *testing.T) {
	for name, c := range map[string][2]string{
		"no leading slash":  {".env", `must start with "/" or "**/"`},
		"empty":             {"", "must start with"},
		"the root alone":    {"/", "must start with"},
		"a space":           {"/wp admin", "must start with"},
		"a percent sign":    {"/%2eenv", "must start with"},
		"a query":           {"/index.php?x", "must start with"},
		"an empty segment":  {"/a//b", "must start with"},
		"too long":          {"/" + strings.Repeat("a", 200), "at most 200 characters"},
		"a dot segment":     {"/a/./b", `may not hold a "." or ".." segment`},
		"a dot-dot segment": {"**/../etc", `may not hold a "." or ".." segment`},
		"stars inside":      {"/a/**/b", `nor "**" but at its start`},
		"every path":        {"/*", "at least 3 characters besides"},
		"almost every path": {"**/*.a/", "at least 3 characters besides"},
		"too many stars":    {"/a*b*c*d*e*f*g*h*i*j", "at most 8 stars"},
		// Paths are compared without trailing dots: it would never match.
		"a trailing dot":   {"/files/report.", "may not end a segment with a dot"},
		"dots alone":       {"/files/.../x", "may not end a segment with a dot"},
		"a star and a dot": {"**/backup*.", "may not end a segment with a dot"},
	} {
		_, err := probes.ParsePattern(c[0])
		var invalid *probes.InvalidProbePatternError
		if !errors.As(err, &invalid) || !errors.Is(err, probes.ErrInvalidProbePattern) || !strings.Contains(err.Error(), c[1]) || invalid.InExceptions {
			t.Errorf("%s: %v", name, err)
		}
	}
	// The longest pattern that fits.
	parse(t, "/"+strings.Repeat("a", 199))
	// Eight stars besides the leading "**".
	parse(t, "**/a*b*c*d*e*f*g*h*i")
}

// PHP ProbePatternTest: "quotes a pattern it refuses without its control characters, cut short"
func TestProbePatternQuotesAPatternItRefusesWithoutItsControlCharactersCutShort(t *testing.T) {
	if _, err := probes.ParsePattern("/a\nb"); err == nil || !strings.Contains(err.Error(), `Probe pattern "/a?b"`) {
		t.Fatal(err)
	}
	if _, err := probes.ParsePattern(strings.Repeat(" x", 60)); err == nil || !strings.Contains(err.Error(), `..." must start`) {
		t.Fatal(err)
	}
}
