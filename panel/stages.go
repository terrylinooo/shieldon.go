package panel

import (
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/probes"
)

// The Rule components page's scanner probes card: the catalogue the
// probes stage checks, built by the catalog from the settings in force
// (PHP StageFactory), and a path tested against it.

// getProbes answers GET /api/components/probes: whether the stage is on,
// every group with its patterns and switch, and the administrator's own
// patterns and exceptions.
func (p *Panel) getProbes(c *call) reply {
	ctx := c.ctx()
	f := &p.firewall
	s, err := f.settings(ctx)
	var state *pipelineState
	if err == nil {
		state, err = f.pipelineState(ctx, s)
	}
	if err != nil {
		return p.failure(c.r, "the pipeline cannot be read", err)
	}
	off := pipeline.OffProbeGroups(s)
	groups := []map[string]any{}
	for _, group := range f.catalog.ProbeGroups() {
		patterns := make([]string, len(group.Patterns))
		for i, pattern := range group.Patterns {
			patterns[i] = strings.ToLower(pattern)
		}
		groups = append(groups, map[string]any{"name": group.Name, "patterns": patterns, "enabled": !slices.Contains(off, group.Name)})
	}
	custom, _ := s.Strings("probes.patterns")
	exceptions, _ := s.Strings("probes.exceptions")
	return jsonReply(http.StatusOK, map[string]any{
		"enabled":    state.layout.IsEnabled(pipeline.IDProbes),
		"groups":     groups,
		"custom":     custom,
		"exceptions": exceptions,
	})
}

// methodSyntax is what a probe test's method may be: 1 to 16 ASCII
// letters.
var methodSyntax = regexp.MustCompile(`^[A-Za-z]{1,16}$`)

// testProbe answers POST /api/components/probes/test: what the probes
// stage makes of a path with the settings in force. Nothing is counted or
// stored.
func (p *Panel) testProbe(c *call) reply {
	in := readInput(c.r)
	errs := validate(in, field{name: "path", required: true, maxLength: probes.MaxPath}, field{name: "method"})
	path, method := inputText(in, "path"), inputText(in, "method")
	if path != "" && !strings.HasPrefix(path, "/") {
		errs.add("path", "The path field must start with one of the following: /.")
	}
	if method != "" && !methodSyntax.MatchString(method) {
		errs.add("method", "The method field format is invalid.")
	}
	if !errs.empty() {
		return invalid(errs)
	}
	if method == "" {
		method = http.MethodGet
	}
	ctx := c.ctx()
	f := &p.firewall
	s, err := f.settings(ctx)
	var state *pipelineState
	var catalogue *probes.ProbeCatalogue
	if err == nil {
		state, err = f.pipelineState(ctx, s)
	}
	if err == nil {
		catalogue, err = f.catalog.ProbeCatalogue(s)
	}
	if err != nil {
		return p.failure(c.r, "the probes cannot be read", err)
	}
	host := c.r.Host
	// A fixed address: only the path, the method and the host matter.
	visitor, _ := inspection.NewVisitor(inspection.VisitorParams{
		IP: "192.0.2.1", Headers: map[string]string{"host": host}, Method: strings.ToUpper(method), Path: path,
		Host: hostOnly(host), Scheme: scheme(c.r),
	})
	match, found := catalogue.Find(visitor.NormalizedPath())
	var route *string
	if routes := f.catalog.Routes(); found && routes != nil {
		if name, answered := routes.Answering(visitor); answered {
			route = &name
		}
	}
	body := map[string]any{
		"match": nil, "exception": nil, "route": route, "lookup": false,
		"probe":   found && match.IsProbe() && route == nil,
		"enabled": state.layout.IsEnabled(pipeline.IDProbes),
	}
	if found {
		body["path"] = match.Path
		body["match"] = map[string]string{"group": match.Group, "pattern": match.Pattern}
		body["exception"] = text(match.Exception)
	} else {
		segments, _ := probes.Segments(visitor.NormalizedPath())
		body["path"] = "/" + strings.Join(segments, "/")
	}
	return jsonReply(http.StatusOK, body)
}

// hostOnly is a Host header without its port.
func hostOnly(host string) string {
	if i := strings.LastIndexByte(host, ':'); i >= 0 && !strings.HasSuffix(host, "]") {
		return host[:i]
	}
	return host
}

// scheme is the request's scheme as the panel is served.
func scheme(r *http.Request) string {
	if r.TLS != nil {
		return "https"
	}
	return "http"
}
