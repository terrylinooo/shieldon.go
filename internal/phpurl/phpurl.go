// Package phpurl reads a URL as PHP's parse_url() does. It follows
// php_url_parse_ex2() of PHP's ext/standard/url.c step by step (the C
// labels and comments are named below), so a malformed URL comes out as
// PHP reads it, not as net/url would: net/url rejects bad percent-escapes
// that PHP keeps, and reads authorities, ports and schemes differently.
// Nothing is decoded; like PHP, control characters in a part are replaced
// with "_".
package phpurl

import (
	"strconv"
	"strings"

	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

// URL holds the parts of a URL that parse_url() returns. A part PHP leaves
// out is "" (PHP's null and "" are not told apart, as no caller needs it),
// except that HasUser says whether a user name was given, even an empty
// one ("https://@host/"; PHP sets "pass" only along with "user"), and
// HasPort whether a port was, even 0.
type URL struct {
	Scheme  string
	User    string
	Pass    string
	Host    string
	Port    int
	Path    string
	Query   string
	HasUser bool
	HasPort bool
}

// Parse returns the parts of s, and false where parse_url() returns false.
func Parse(s string) (URL, bool) {
	var u URL
	if !u.parse(s) {
		return URL{}, false
	}
	return u, true
}

func (u *URL) parse(s string) bool {
	colon := strings.IndexByte(s, ':')
	switch {
	case colon < 0:
		return u.relative(s)
	case colon == 0: // "no scheme; starts with colon: look for port"
		return u.parsePort(s, colon)
	case !isScheme(s[:colon]):
		if colon+1 < len(s) && colon < cspn(s, "?#") {
			return u.parsePort(s, colon)
		}
		return u.relative(s)
	}
	scheme, after := control(s[:colon]), s[colon+1:]
	switch {
	case after == "": // "only scheme is available"
		u.Scheme = scheme
		return true
	case after[0] != '/':
		// "certain schemas like mailto: and zlib: may not have any / after
		// them"; one to five digits then the end or a "/" are a port
		// ("a.com:80"), not a scheme.
		if digits, tail := leadingDigits(after); len(digits) <= 5 && (tail == "" || tail[0] == '/') {
			return u.parsePort(s, colon)
		}
		u.Scheme = scheme
		return u.justPath(after)
	case len(after) < 2 || after[1] != '/': // "http:/x"
		u.Scheme = scheme
		return u.justPath(after)
	}
	u.Scheme = scheme
	rest := after[2:]
	if phpstr.Lower(scheme) == "file" && strings.HasPrefix(rest, "/") {
		// "support windows drive letters as in: file:///c:/somedir/file.txt"
		if len(rest) > 2 && rest[2] == ':' {
			rest = rest[1:]
		}
		return u.justPath(rest)
	}
	return u.parseHost(rest)
}

// relative reads s as a "relative-scheme URL" ("//host/path") or a path.
func (u *URL) relative(s string) bool {
	if strings.HasPrefix(s, "//") {
		return u.parseHost(s[2:])
	}
	return u.justPath(s)
}

// parsePort is the parse_port label: one to five digits after the ":" at
// colon, then the end or a "/", are the port (above 65535 fails) and s is
// read as a host; a ":" ending s fails; anything else is a relative URL.
func (u *URL) parsePort(s string, colon int) bool {
	digits, tail := leadingDigits(s[colon+1:])
	switch {
	case digits != "" && len(digits) <= 5 && (tail == "" || tail[0] == '/'):
		port, _ := strconv.Atoi(digits)
		if port > 65535 {
			return false
		}
		u.Port, u.HasPort = port, true
		return u.parseHost(strings.TrimPrefix(s, "//"))
	case colon+1 == len(s):
		return false
	}
	return u.relative(s)
}

// parseHost is the parse_host label: the authority runs to the first "/",
// "?" or "#"; a user (and a password after its first ":") ends at its last
// "@"; the port follows the last ":" unless the host is a bracketed
// "[...]", and is read again only when none was read before (or it was
// 0); the host must not be empty.
func (u *URL) parseHost(s string) bool {
	end := cspn(s, "/?#")
	authority := s[:end]
	if at := strings.LastIndexByte(authority, '@'); at >= 0 {
		user, pass, found := strings.Cut(authority[:at], ":")
		u.User, u.HasUser = control(user), true
		if found {
			u.Pass = control(pass)
		}
		authority = authority[at+1:]
	}
	host := authority
	if !strings.HasPrefix(authority, "[") || !strings.HasSuffix(authority, "]") {
		if colon := strings.LastIndexByte(authority, ':'); colon >= 0 {
			if u.Port == 0 {
				port := authority[colon+1:]
				if len(port) > 5 {
					return false // "port cannot be longer then 5 characters"
				}
				if port != "" {
					n, ok := strtol(port)
					if !ok || n < 0 || n > 65535 {
						return false
					}
					u.Port, u.HasPort = n, true
				}
			}
			host = authority[:colon]
		}
	}
	if host == "" {
		return false // "check if we have a valid host"
	}
	u.Host = control(host)
	if end == len(s) {
		return true
	}
	return u.justPath(s[end:])
}

// justPath is the just_path label: the fragment after the first "#", the
// query after the first "?" before it, the path before both.
func (u *URL) justPath(s string) bool {
	s, _, _ = strings.Cut(s, "#")
	path, query, _ := strings.Cut(s, "?")
	u.Path, u.Query = control(path), control(query)
	return true
}

// isScheme reports whether s is a scheme as PHP checks one: letters,
// digits, "+", "-" or "." (a leading digit included).
func isScheme(s string) bool {
	for i := 0; i < len(s); i++ {
		c := s[i]
		if !('a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' || '0' <= c && c <= '9' || c == '+' || c == '-' || c == '.') {
			return false
		}
	}
	return true
}

// cspn returns the index of the first byte of s in chars, or len(s)
// (binary_strcspn).
func cspn(s, chars string) int {
	if i := strings.IndexAny(s, chars); i >= 0 {
		return i
	}
	return len(s)
}

// leadingDigits splits s after its leading ASCII digits.
func leadingDigits(s string) (string, string) {
	i := 0
	for i < len(s) && '0' <= s[i] && s[i] <= '9' {
		i++
	}
	return s[:i], s[i:]
}

// strtol reads s as C's strtol(s, &end, 10) does for the at most five
// bytes of a port: leading white space, a sign, then digits, anything
// after them ignored; ok is false when there are no digits.
func strtol(s string) (int, bool) {
	s = strings.TrimLeft(s, " \t\n\v\f\r")
	negative := strings.HasPrefix(s, "-")
	if negative || strings.HasPrefix(s, "+") {
		s = s[1:]
	}
	digits, _ := leadingDigits(s)
	if digits == "" {
		return 0, false
	}
	n, _ := strconv.Atoi(digits)
	if negative {
		n = -n
	}
	return n, true
}

// control replaces the control characters of s (0x00-0x1F and 0x7F) with
// "_" (php_replace_controlchars).
func control(s string) string {
	if strings.IndexFunc(s, isControl) < 0 {
		return s
	}
	b := []byte(s)
	for i, c := range b {
		if isControl(rune(c)) {
			b[i] = '_'
		}
	}
	return string(b)
}

func isControl(r rune) bool {
	return r < 0x20 || r == 0x7f
}
