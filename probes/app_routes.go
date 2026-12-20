package probes

import "github.com/terrylinooo/shieldon.go/inspection"

// AppRoutes is the application's own routes, as far as a stage needs to
// know them: so a path the app serves is never taken for a probe
// (checks.ProbeRule), whatever a pattern says. PHP Contracts\AppRoutes; it
// lives here because it names inspection.Visitor.
//
// Implementations answer from the router's own matching, without the
// request in flight, and must not fail: a path they cannot place is not
// the app's.
type AppRoutes interface {
	// Answering returns what of the app answers the visitor's method, host
	// and path: a label for people (a route's name or path), and false when
	// nothing does but a route that answers every path (a fallback, a
	// catch-all).
	Answering(visitor *inspection.Visitor) (string, bool)
}

// StaticAppRoutes is the app's routes as a list of the paths it serves,
// written as patterns ("/info.php", "/admin/", "**/status.json"), for a
// platform without a router to ask: ProbeRule lets a path of the list
// through, whatever a pattern of the catalogue says. It holds a catalogue
// of one group, so a path is compared as the probes are: decoded,
// resolved, in lower case.
type StaticAppRoutes struct {
	paths *ProbeCatalogue
}

var _ AppRoutes = (*StaticAppRoutes)(nil)

// NewStaticAppRoutes returns the routes of paths. It returns an
// *InvalidProbePatternError when a path does not fit the patterns' syntax.
func NewStaticAppRoutes(paths []string) (*StaticAppRoutes, error) {
	catalogue, err := NewProbeCatalogue([]ProbeGroup{{Name: "app", Patterns: paths}}, nil)
	if err != nil {
		return nil, err
	}
	return &StaticAppRoutes{paths: catalogue}, nil
}

// Answering returns the pattern of the list that takes the visitor's path.
func (r *StaticAppRoutes) Answering(visitor *inspection.Visitor) (string, bool) {
	match, ok := r.paths.Find(visitor.NormalizedPath())
	return match.Pattern, ok
}
