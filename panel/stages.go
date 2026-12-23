package panel

import (
	"fmt"
	"net/http"
	"regexp"
	"slices"
	"strings"

	"github.com/terrylinooo/shieldon.go/components"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/honeypot"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/inspection/checks"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/probes"
	"github.com/terrylinooo/shieldon.go/settings"
)

// The stages the panel builds itself from the settings in force (PHP
// StageFactory): those checked in memory, which the Rule components page's
// dry run runs, and the scanner probes' catalogue, which its card shows
// and tests a path against.

// stageFactory builds the stages of a layout under one read of the
// settings.
type stageFactory struct {
	f        *firewall
	settings *settings.Settings
	layout   *pipeline.Layout
}

// build returns the stage of an entry the dry run runs (one checked in
// memory): a component, a built-in from the settings, or the app's own
// stage (Firewall.AppStage).
func (sf *stageFactory) build(entry pipeline.Entry) (inspection.Stage, error) {
	s := sf.settings
	if entry.Component != nil {
		return components.NewStage(entry.Component), nil
	}
	if entry.Source == enums.StageSourceBuiltin {
		switch entry.ID() {
		case "ip":
			allow, _ := s.Strings("rules.ip.allow")
			deny, _ := s.Strings("rules.ip.deny")
			denyAll, _ := s.Bool("rules.ip.deny_all", false)
			return checks.NewIPRule(allow, deny, denyAll)
		case "user_agent":
			deny, _ := s.Strings("rules.user_agent.deny")
			denyEmpty, _ := s.Bool("rules.user_agent.deny_empty", false)
			return checks.NewUserAgentRule(deny, denyEmpty)
		case "header":
			require, _ := s.Strings("rules.header.require")
			return checks.NewHeaderRule(sf.f.HeaderDeny, require)
		case pipeline.IDHoneypot:
			traps := sf.f.Traps
			if traps == nil {
				traps = noTraps{}
			}
			crossSite, _ := s.Bool("honeypot.ban_cross_site", false)
			return checks.NewHoneypotRule(traps, checks.HoneypotConfig{
				BanSeconds: banSeconds(s, "honeypot.ban_seconds"), Crawlers: sf.crawlers(pipeline.IDHoneypot), BanCrossSite: crossSite,
			})
		case pipeline.IDProbes:
			catalogue, err := sf.f.probeCatalogue(s)
			if err != nil {
				return nil, err
			}
			after, _ := s.Int("probes.ban_after", 3)
			window, _ := s.Int("probes.ban_window", 600)
			crossSite, _ := s.Bool("probes.ban_cross_site", false)
			return checks.NewProbeRule(catalogue, checks.ProbeConfig{
				BanSeconds: banSeconds(s, "probes.ban_seconds"), BanAfter: after, BanWindow: window,
				Crawlers: sf.crawlers(pipeline.IDProbes), BanCrossSite: crossSite, Routes: sf.f.Routes,
			})
		}
	}
	if sf.f.AppStage != nil {
		if stage := sf.f.AppStage(entry.ID()); stage != nil {
			return stage, nil
		}
	}
	return nil, fmt.Errorf("the app gives the panel no stage %s to try (panel.Firewall.AppStage)", entry.ID())
}

// banSeconds reads a ban's length: 0 or null bans for good (nil).
func banSeconds(s *settings.Settings, key string) *int64 {
	def := 86400
	seconds, _ := s.NullableInt(key, &def)
	if seconds == nil || *seconds == 0 {
		return nil
	}
	n := int64(*seconds)
	return &n
}

// crawlers returns the crawlers a stage that bans spares a long ban: those
// of Firewall.Crawlers while the trusted crawlers' stage runs before it and
// denies impostors, none otherwise.
func (sf *stageFactory) crawlers(id string) []checks.TrustedBot {
	impostors, _ := sf.settings.Bool("rules.trusted_bots.deny_impostors", true)
	if !impostors || !checkedBefore(sf.layout, pipeline.IDTrustedBots, id) {
		return nil
	}
	if sf.f.Crawlers != nil {
		return sf.f.Crawlers
	}
	return checks.DefaultTrustedBots()
}

// checkedBefore reports whether the stage first is on and runs before id.
func checkedBefore(layout *pipeline.Layout, first, id string) bool {
	for _, entry := range layout.Enabled() {
		switch entry.ID() {
		case first:
			return true
		case id:
			return false
		}
	}
	return false
}

// probeGroups returns every group of the catalogue, by name: the
// configuration's (Firewall.ProbeGroups, probes.DefaultGroups() when
// nil).
func (f *firewall) probeGroups() []probes.ProbeGroup {
	if f.ProbeGroups != nil {
		return f.ProbeGroups
	}
	return probes.DefaultGroups()
}

// offProbeGroups returns the groups switched off: probes.DefaultOff() less
// probes.enabled_groups, and probes.disabled_groups.
func offProbeGroups(s *settings.Settings) []string {
	enabled, _ := s.Strings("probes.enabled_groups")
	disabled, _ := s.Strings("probes.disabled_groups")
	var off []string
	for _, name := range probes.DefaultOff() {
		if !slices.Contains(enabled, name) {
			off = append(off, name)
		}
	}
	for _, name := range disabled {
		if !slices.Contains(off, name) {
			off = append(off, name)
		}
	}
	return off
}

// probeCatalogue returns what the probes stage checks: the
// administrator's own patterns first, then the groups not switched off,
// and the exceptions.
func (f *firewall) probeCatalogue(s *settings.Settings) (*probes.ProbeCatalogue, error) {
	custom, _ := s.Strings("probes.patterns")
	exceptions, _ := s.Strings("probes.exceptions")
	groups := []probes.ProbeGroup{{Name: probes.CustomGroup, Patterns: custom}}
	off := offProbeGroups(s)
	for _, group := range f.probeGroups() {
		if !slices.Contains(off, group.Name) {
			groups = append(groups, group)
		}
	}
	return probes.NewProbeCatalogue(groups, exceptions)
}

// noTraps is a honeypot without its trap file: it denies nothing.
type noTraps struct{}

func (noTraps) Load() *honeypot.TrapSet { return nil }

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
	off := offProbeGroups(s)
	groups := []map[string]any{}
	for _, group := range f.probeGroups() {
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
		catalogue, err = f.probeCatalogue(s)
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
	if found && f.Routes != nil {
		if name, answered := f.Routes.Answering(visitor); answered {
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
