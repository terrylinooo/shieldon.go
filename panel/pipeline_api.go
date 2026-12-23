package panel

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"maps"
	"net/http"
	"regexp"
	"slices"
	"strings"
	"unicode/utf8"

	"github.com/terrylinooo/shieldon.go/components"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/ipnet"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/rules"
	"github.com/terrylinooo/shieldon.go/settings"
)

// The Rule components page, read only (PHP ComponentController's index,
// check and trial, PipelineCatalog, PipelineChanges): the inspection
// pipeline with the components built in the panel and what the order
// judge finds, the findings for an order being edited, and a dry run of a
// sample request.

// pipelineKeys are the settings the Rule components page stores over the
// configuration.
var pipelineKeys = []string{pipeline.SettingOrder, pipeline.SettingEnabled, pipeline.SettingDisabled}

// maxArrangement is the most ids an order or its switches may list.
const maxArrangement = 500

// pipelineState is the pipeline as the panel shows it, under one read of
// the settings.
type pipelineState struct {
	layout *pipeline.Layout
	// broken is why each stored component that does not fit is left out,
	// by id.
	broken map[int64]string
}

// pipelineState returns the pipeline as it stands (PipelineChanges::current):
// the configured stages of Firewall.Pipeline (its layout with nothing
// stored, the panel's components left out), every built-in stage, the
// components that fit, and the order and switches stored in the settings
// over them (PipelineCatalog::layout).
func (f *firewall) pipelineState(ctx context.Context, s *settings.Settings) (*pipelineState, error) {
	var configured []pipeline.Entry
	if f.Pipeline != nil {
		base, err := f.Pipeline(ctx)
		if err != nil {
			return nil, err
		}
		for _, entry := range base.Reset().Enabled() {
			if entry.Source != enums.StageSourcePanel {
				configured = append(configured, entry)
			}
		}
	}
	fit, broken, err := f.Components.Survey(ctx)
	if err != nil {
		return nil, err
	}
	var built []pipeline.Entry
	for _, c := range fit {
		// A stored component has an id.
		described, _ := c.Describe()
		built = append(built, pipeline.Entry{Stage: described, Source: enums.StageSourcePanel, Component: c})
	}
	stored := pipeline.Stored{}
	if s.IsStored(pipeline.SettingOrder) {
		stored.Order, _ = s.Strings(pipeline.SettingOrder)
	}
	stored.Enabled, _ = s.Strings(pipeline.SettingEnabled)
	stored.Disabled, _ = s.Strings(pipeline.SettingDisabled)
	// Every entry comes from a layout, a built-in stage or a stored
	// component, so each fits.
	layout, _ := pipeline.Arrange(configured, builtinEntries(), built, stored)
	return &pipelineState{layout: layout, broken: broken}, nil
}

// builtinEntries are Shieldon's own stages, as pipeline.LayoutOf lists
// them.
func builtinEntries() []pipeline.Entry {
	var entries []pipeline.Entry
	for _, stage := range pipeline.BuiltinStages() {
		entries = append(entries, pipeline.Entry{Stage: stage.Describe(), Source: enums.StageSourceBuiltin, TypeName: inspection.TypeName(stage)})
	}
	return entries
}

// running returns the layout of the pipeline as it runs, nil when the app
// gives none (Firewall.Pipeline).
func (f *firewall) running(ctx context.Context) (*pipeline.Layout, error) {
	if f.Pipeline == nil {
		return nil, nil
	}
	s, err := f.settings(ctx)
	if err != nil {
		return nil, err
	}
	state, err := f.pipelineState(ctx, s)
	if err != nil {
		return nil, err
	}
	return state.layout, nil
}

// temporaryBans reports whether temporary bans are on, which the order
// judge weighs (PipelineChanges::temporaryBans).
func temporaryBans(s *settings.Settings) bool {
	def := 3600
	seconds, _ := s.NullableInt("bans.temporary_seconds", &def)
	return seconds != nil
}

// version is a hash of what the Rule components page can change: the
// settings it stores and every stored component (PipelineChanges::version).
func (f *firewall) version(ctx context.Context, s *settings.Settings) (string, error) {
	stored := map[string]any{}
	for _, key := range pipelineKeys {
		stored[key] = nil
		if s.IsStored(key) {
			stored[key], _ = s.Strings(key)
		}
	}
	components, err := f.Components.Version(ctx)
	if err != nil {
		return "", err
	}
	// Lists of strings always encode.
	data, _ := json.Marshal(stored)
	sum := sha256.Sum256(append(append(data, '|'), components...))
	return hex.EncodeToString(sum[:16]), nil
}

// stageBody is the contract's PipelineStage.
type stageBody struct {
	ID           string                     `json:"id"`
	Name         string                     `json:"name"`
	Description  string                     `json:"description"`
	Kind         string                     `json:"kind"`
	Source       string                     `json:"source"`
	Class        *string                    `json:"class"`
	Component    *int64                     `json:"component"`
	Enabled      bool                       `json:"enabled"`
	Described    bool                       `json:"described"`
	Verdicts     []string                   `json:"verdicts"`
	Cost         *string                    `json:"cost"`
	Settings     []string                   `json:"settings"`
	Translations map[string]translationBody `json:"translations"`
}

type translationBody struct {
	Name        string `json:"name"`
	Description string `json:"description"`
}

// findingBody is the contract's OrderFinding.
type findingBody struct {
	Problem  string  `json:"problem"`
	Severity string  `json:"severity"`
	Stage    *string `json:"stage"`
	Other    *string `json:"other"`
}

func toFindings(findings []pipeline.OrderFinding) []findingBody {
	list := []findingBody{}
	for _, f := range findings {
		list = append(list, findingBody{Problem: string(f.Problem), Severity: string(f.Severity()), Stage: text(f.Stage), Other: text(f.Other)})
	}
	return list
}

// componentBody is the contract's Component.
type componentBody struct {
	ID    int64  `json:"id"`
	Stage string `json:"stage"`
	components.Definition
	Enabled bool `json:"enabled"`
}

// getPipeline answers GET /api/components: every stage in order, the
// components, what the order judge finds, how the order stands against
// the configuration, and the version a change is sent back with.
func (p *Panel) getPipeline(c *call) reply {
	ctx := c.ctx()
	f := &p.firewall
	s, err := f.settings(ctx)
	if err != nil {
		return p.failure(c.r, "the settings cannot be read", err)
	}
	state, err := f.pipelineState(ctx, s)
	var version string
	if err == nil {
		version, err = f.version(ctx, s)
	}
	if err != nil {
		return p.failure(c.r, "the pipeline cannot be read", err)
	}
	layout := state.layout
	keys := make([]string, 0, len(f.Schema.All()))
	for _, setting := range f.Schema.All() {
		keys = append(keys, setting.Key())
	}
	stages := []stageBody{}
	built := []componentBody{}
	for _, entry := range layout.Entries() {
		stages = append(stages, toStage(entry, keys))
		if entry.Component != nil {
			built = append(built, toComponent(entry.Component, entry.Enabled))
		}
	}
	on, _ := s.Strings(pipeline.SettingEnabled)
	off, _ := s.Strings(pipeline.SettingDisabled)
	broken := []map[string]any{}
	var brokenIDs []string
	for _, id := range slices.Sorted(maps.Keys(state.broken)) {
		stage := fmt.Sprintf("%s%d", components.IDPrefix, id)
		brokenIDs = append(brokenIDs, stage)
		broken = append(broken, map[string]any{
			"id": id, "stage": stage, "message": state.broken[id],
			"enabled": slices.Contains(on, stage) && !slices.Contains(off, stage),
		})
	}
	unknown := []string{}
	for _, id := range layout.Unknown() {
		if !slices.Contains(brokenIDs, id) {
			unknown = append(unknown, id)
		}
	}
	overrides := layout.Overrides()
	return jsonReply(http.StatusOK, map[string]any{
		"stages":     stages,
		"components": built,
		"findings":   toFindings(pipeline.Judge(layout, temporaryBans(s))),
		"stored":     layout.Stored(),
		"differs":    layout.DiffersFromDefault(),
		"moved":      layout.Moved(),
		"overrides":  map[string][]string{"enabled": orNone(overrides.Enabled), "disabled": orNone(overrides.Disabled)},
		"unknown":    unknown,
		"broken":     broken,
		"conditions": conditionRules(),
		"version":    version,
	})
}

// orNone is list, or an empty list for nil.
func orNone(list []string) []string {
	if list == nil {
		return []string{}
	}
	return list
}

func toStage(entry pipeline.Entry, keys []string) stageBody {
	d := entry.Stage
	body := stageBody{
		ID: d.ID, Name: d.Name, Description: d.Description, Kind: string(d.Kind), Source: string(entry.Source),
		Class: text(entry.TypeName), Enabled: entry.Enabled, Described: !d.Plain, Verdicts: values(d.Verdicts),
		Cost: text(string(d.Cost)), Settings: []string{}, Translations: map[string]translationBody{},
	}
	if entry.Component != nil {
		id := entry.Component.ID()
		body.Component = &id
	}
	for _, key := range keys {
		for _, prefix := range d.Settings {
			if strings.HasPrefix(key, prefix) {
				body.Settings = append(body.Settings, key)
				break
			}
		}
	}
	for locale, t := range d.Translations {
		body.Translations[locale] = translationBody{Name: t.Name, Description: t.Description}
	}
	return body
}

func toComponent(c *components.Component, enabled bool) componentBody {
	// A component of the layout is stored, so it has a stage id.
	stage, _ := c.StageID()
	return componentBody{ID: c.ID(), Stage: stage, Definition: c.Definition(), Enabled: enabled}
}

// conditionRules is what a form needs to build conditions: each field's
// operators, the methods, and the limits.
func conditionRules() map[string]any {
	fields := map[string][]string{}
	for _, field := range enums.ConditionFields() {
		fields[string(field)] = values(field.Operators())
	}
	return map[string]any{
		"fields":  fields,
		"methods": components.Methods(),
		"limits": map[string]int{
			"name": components.MaxName, "description": components.MaxDescription, "conditions": components.MaxConditions,
			"value": components.MaxValue, "stars": components.MaxStars, "components": components.MaxComponents,
		},
	}
}

// arrangement reads {order, disabled}, both present and lists of strings
// (of at most maxArrangement), as Laravel's rules for them.
func arrangement(in map[string]any) ([]string, []string, *fieldErrors) {
	errs := &fieldErrors{}
	order := inputList(in, "order", true, maxArrangement, errs)
	disabled := inputList(in, "disabled", true, maxArrangement, errs)
	return order, disabled, errs
}

// inputList reads the list of strings name: required to be present (an
// empty list is), or nil when it is not given.
func inputList(in map[string]any, name string, present bool, most int, errs *fieldErrors) []string {
	value, given := in[name]
	if !given || value == nil {
		if present && !given {
			errs.add(name, fmt.Sprintf("The %s field must be present.", label(name)))
		}
		return nil
	}
	items, ok := value.([]any)
	if !ok {
		errs.add(name, fmt.Sprintf("The %s field must be an array.", label(name)))
		return nil
	}
	if len(items) > most {
		errs.add(name, fmt.Sprintf("The %s field must not have more than %d items.", label(name), most))
		return nil
	}
	list := make([]string, 0, len(items))
	for i, item := range items {
		s, ok := item.(string)
		if !ok {
			errs.add(fmt.Sprintf("%s.%d", name, i), fmt.Sprintf("The %s.%d field must be a string.", name, i))
			continue
		}
		list = append(list, s)
	}
	return list
}

// checkPipeline answers POST /api/components/pipeline/check: the findings
// for an order, nothing stored.
func (p *Panel) checkPipeline(c *call) reply {
	order, disabled, errs := arrangement(readInput(c.r))
	if !errs.empty() {
		return invalid(errs)
	}
	ctx := c.ctx()
	s, err := p.firewall.settings(ctx)
	var state *pipelineState
	if err == nil {
		state, err = p.firewall.pipelineState(ctx, s)
	}
	if err != nil {
		return p.failure(c.r, "the pipeline cannot be read", err)
	}
	layout, err := state.layout.Rearranged(order, disabled)
	if err != nil {
		return invalidField("order", err.Error())
	}
	return jsonReply(http.StatusOK, map[string]any{"findings": toFindings(pipeline.Judge(layout, temporaryBans(s)))})
}

// headerNamePattern is what a header's name may be (Condition::HEADER_NAME).
var headerNamePattern = regexp.MustCompile(`^[A-Za-z0-9-]{1,64}$`)

// The limits of a trial's input.
const (
	maxTrialIP      = 45
	maxTrialPath    = 2048
	maxTrialText    = 1024
	maxTrialHeaders = 30
)

// trialInput is a trial's request, read as Laravel's rules for it.
type trialInput struct {
	visitor         *inspection.Visitor
	order, disabled []string
	rearranged      bool
}

func readTrial(in map[string]any) (*trialInput, reply) {
	errs := validate(in,
		field{name: "ip", required: true, maxLength: maxTrialIP},
		field{name: "method"},
		field{name: "path", maxLength: maxTrialPath},
		field{name: "user_agent", maxLength: maxTrialText},
	)
	method := inputText(in, "method")
	if method != "" && !slices.Contains(components.Methods(), method) {
		errs.add("method", "The selected method is invalid.")
	}
	path := inputText(in, "path")
	if path != "" && !strings.HasPrefix(path, "/") {
		errs.add("path", "The path field must start with one of the following: /.")
	}
	given := map[string]string{}
	switch headers := in["headers"].(type) {
	case nil:
	case map[string]any:
		if len(headers) > maxTrialHeaders {
			errs.add("headers", fmt.Sprintf("The headers field must not have more than %d items.", maxTrialHeaders))
		}
		for _, name := range slices.Sorted(maps.Keys(headers)) {
			value, ok := headers[name].(string)
			switch {
			case !ok:
				errs.add("headers."+name, fmt.Sprintf("The headers.%s field must be a string.", name))
			case utf8.RuneCountInString(value) > maxTrialText:
				errs.add("headers."+name, fmt.Sprintf("The headers.%s field must not be greater than %d characters.", name, maxTrialText))
			default:
				given[name] = value
			}
		}
	default:
		errs.add("headers", "The headers field must be an array.")
	}
	order := inputList(in, "order", false, maxArrangement, errs)
	disabled := inputList(in, "disabled", false, maxArrangement, errs)
	if !errs.empty() {
		return nil, invalid(errs)
	}
	ip := inputText(in, "ip")
	if _, ok := ipnet.Canonical(ip); !ok {
		return nil, invalidField("ip", fmt.Sprintf(`"%s" is not a valid IP address.`, ip))
	}
	headers := map[string]string{}
	for name, value := range given {
		if !headerNamePattern.MatchString(name) {
			return nil, invalidField("headers", `Header names are letters, digits and "-" (at most 64).`)
		}
		headers[strings.ToLower(name)] = value
	}
	// One user agent, as a request has: the field wins over a User-Agent
	// header, and either fills the other.
	userAgent := inputText(in, "user_agent")
	if userAgent != "" {
		headers["user-agent"] = userAgent
	} else {
		userAgent = headers["user-agent"]
	}
	// The address is valid, so the visitor is.
	visitor, _ := inspection.NewVisitor(inspection.VisitorParams{IP: ip, UserAgent: userAgent, Headers: headers, Method: method, Path: path})
	_, rearranged := in["order"]
	return &trialInput{visitor: visitor, order: order, disabled: disabled, rearranged: rearranged && in["order"] != nil}, nil
}

// trialPipeline answers POST /api/components/trial: which stage would
// decide a request like this, and why; with "order" and "disabled", the
// order being edited is tried. Nothing is counted, stored or looked up.
func (p *Panel) trialPipeline(c *call) reply {
	input, refused := readTrial(readInput(c.r))
	if refused != nil {
		return refused
	}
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
	layout := state.layout
	if input.rearranged {
		if layout, err = layout.Rearranged(input.order, input.disabled); err != nil {
			return invalidField("order", err.Error())
		}
	}
	factory := &stageFactory{f: f, settings: s, layout: layout}
	result, err := pipeline.NewTrial(factory.build).Run(ctx, layout, input.visitor)
	if err != nil {
		return p.failure(c.r, "the trial failed", err)
	}
	verdict := result.Verdict
	var ban map[string]any
	// Only Asks of the ban writer is called, which reads nothing.
	if request := verdict.Ban(); request != nil && rules.NewRequestedBans(nil, p.clock, nil, ipnet.DefaultIPv6Prefix).Asks(input.visitor, verdict) {
		ban = map[string]any{"seconds": nil, "after": request.After(), "within": nil}
		if seconds, ok := request.Seconds(); ok {
			ban["seconds"] = seconds
		}
		if within, ok := request.Within(); ok {
			ban["within"] = within
		}
	}
	steps := []map[string]any{}
	for _, step := range result.Steps {
		body := map[string]any{"stage": step.Stage, "outcome": string(step.Outcome), "action": nil, "reason": nil, "detail": nil}
		if v := step.Verdict; v != nil {
			body["action"], body["reason"], body["detail"] = string(v.Action()), text(string(v.Reason())), text(v.Detail())
		}
		steps = append(steps, body)
	}
	return jsonReply(http.StatusOK, map[string]any{
		"verdict": map[string]any{
			"action": string(verdict.Action()), "reason": text(string(verdict.Reason())), "detail": text(verdict.Detail()), "ban": ban,
		},
		"stage":   text(result.Stage),
		"skipped": orNone(result.Skipped),
		"steps":   steps,
	})
}
