package honeypot

import (
	"regexp"

	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

// MaxTrapPath is the longest trap path, in bytes.
const MaxTrapPath = 200

var (
	trapPath   = regexp.MustCompile(`^(?:/[A-Za-z0-9_][A-Za-z0-9._~-]*){2,12}$`)
	trapFamily = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{0,31}$`)
	trapName   = regexp.MustCompile(`^[A-Za-z_$][A-Za-z0-9_$]{0,63}$`)
)

// Trap is one decoy URL: a path no person ever asks for, which only the
// site's scripts mention.
//
// A path is two to twelve segments of letters, digits, ".", "_", "~" and
// "-", each starting with a letter, a digit or "_": no "." or ".." segment,
// no "//", no trailing "/", no query and nothing to decode, so it reads the
// same to every router. Letter case does not count when a request is
// matched (TrapSet.Match).
type Trap struct {
	// Path is the path as the scripts carry it, from the site's root.
	Path string `json:"path"`
	// Family is the keyword it was made for ("paypal", "invoice").
	Family string `json:"family"`
	// Name is a JavaScript identifier the build may give it
	// ("paypalCaptureUrl").
	Name string `json:"name"`
}

// NewTrap returns a trap. It returns an *InvalidTrapFileError when the
// path, the family or the name does not fit.
func NewTrap(path, family, name string) (Trap, error) {
	if len(path) > MaxTrapPath || !trapPath.MatchString(path) {
		return Trap{}, invalidTrapFile(`"%s" is not a trap path: give two to twelve segments of letters, digits, ".", "_", "~" and "-", each starting with a letter, a digit or "_", at most %d characters in all.`, path, MaxTrapPath)
	}
	if !trapFamily.MatchString(family) {
		return Trap{}, invalidTrapFile(`The trap "%s" has the family "%s"; use lower case letters, digits and "-".`, path, family)
	}
	if !trapName.MatchString(name) {
		return Trap{}, invalidTrapFile(`The trap "%s" has the name "%s", which is not a JavaScript identifier.`, path, name)
	}
	return Trap{Path: path, Family: family, Name: name}, nil
}

// Key returns the key requests are matched by: the path in lower case.
func (t Trap) Key() string { return phpstr.Lower(t.Path) }
