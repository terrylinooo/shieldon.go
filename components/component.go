package components

import (
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
)

const (
	// MaxName is the longest name, in characters.
	MaxName = 100
	// MaxDescription is the longest description, in characters.
	MaxDescription = 500
	// MaxConditions is the most conditions a component may hold.
	MaxConditions = 20
	// MaxComponents is how many components a site may build.
	MaxComponents = 100
	// IDPrefix starts the stage id of a component: "component:<id>".
	IDPrefix = "component:"
)

// stageIDNumber is the id part of a component's stage id.
var stageIDNumber = regexp.MustCompile(`^[1-9][0-9]{0,17}$`)

// Component is a component built in the panel without code: conditions on
// the request, whether all or any of them must hold, and what to do with a
// request that matches (allow, deny or challenge). Stage runs it
// as a stage of its own, at its own place in the pipeline, as
// "component:<id>".
//
// The name and the description are plain text, shown escaped; neither may
// hold control characters (the description may hold tabs and line feeds).
//
// A Component is immutable; WithID returns a copy.
type Component struct {
	id          int64
	name        string
	description string
	match       enums.ComponentMatch
	action      enums.ComponentAction
	conditions  []*Condition
}

// Definition is a component as it is stored: without its id, in the order
// and under the names PHP's toArray() gives.
type Definition struct {
	Name        string          `json:"name"`
	Description string          `json:"description"`
	Match       string          `json:"match"`
	Action      string          `json:"action"`
	Conditions  []ConditionData `json:"conditions"`
}

// NewComponent checks a component that is not stored yet (it has no id;
// WithID gives it one). It returns an *InvalidComponentError when a field
// does not fit.
func NewComponent(name, description string, match enums.ComponentMatch, action enums.ComponentAction, conditions []*Condition) (*Component, error) {
	if phpstr.Trim(name) == "" || utf8.RuneCountInString(name) > MaxName || hasControl(name, false) {
		return nil, invalid("name", "The name must be 1 to %d characters on one line.", MaxName)
	}
	if utf8.RuneCountInString(description) > MaxDescription || hasControl(description, true) {
		return nil, invalid("description", "The description must be at most %d characters.", MaxDescription)
	}
	if _, ok := enums.ParseComponentMatch(string(match)); !ok {
		return nil, invalid("match", "Choose whether all conditions must hold, or any.")
	}
	if _, ok := enums.ParseComponentAction(string(action)); !ok {
		return nil, invalid("action", "Choose what to do: allow, deny or challenge.")
	}
	if len(conditions) == 0 || len(conditions) > MaxConditions {
		return nil, invalid("conditions", "A component needs 1 to %d conditions.", MaxConditions)
	}
	return &Component{
		name:        name,
		description: description,
		match:       match,
		action:      action,
		conditions:  append([]*Condition(nil), conditions...),
	}, nil
}

// FromValues reads a component that is not stored yet from decoded values
// ({name, description?, match, action, conditions: [{field, operator,
// value?, header?, negate?}]}, as json.Unmarshal into map[string]any gives
// them). The name and the description are trimmed. A nil value counts as
// missing, as PHP's "??" does.
//
// It returns an *InvalidComponentError naming the field at fault
// ("conditions.2.value") when it does not fit. PHP's fromArray($data, $id)
// is FromValues(data) followed by WithID(id).
func FromValues(data map[string]any) (*Component, error) {
	name, nameOK := data["name"].(string)
	description, descriptionOK := orDefault(data, "description", "").(string)
	matchText, _ := data["match"].(string)
	match, matchOK := enums.ParseComponentMatch(matchText)
	actionText, _ := data["action"].(string)
	action, actionOK := enums.ParseComponentAction(actionText)
	list, listOK := data["conditions"].([]any)
	switch {
	case !nameOK:
		return nil, invalid("name", "The name must be text.")
	case !descriptionOK:
		return nil, invalid("description", "The description must be text.")
	case !matchOK:
		return nil, invalid("match", "Choose whether all conditions must hold, or any.")
	case !actionOK:
		return nil, invalid("action", "Choose what to do: allow, deny or challenge.")
	case !listOK || len(list) > MaxConditions:
		return nil, invalid("conditions", "A component needs 1 to %d conditions.", MaxConditions)
	}
	conditions := make([]*Condition, 0, len(list))
	for index, item := range list {
		values, _ := item.(map[string]any)
		condition, err := conditionFromValues(values)
		if err != nil {
			return nil, err.Under("conditions." + strconv.Itoa(index))
		}
		conditions = append(conditions, condition)
	}
	return NewComponent(phpstr.Trim(name), phpstr.Trim(description), match, action, conditions)
}

// WithID returns the component with the id it is stored under. It returns
// an *InvalidComponentError when id is not positive.
func (c *Component) WithID(id int64) (*Component, error) {
	if id < 1 {
		return nil, invalid("id", "A component id is a positive number.")
	}
	w := *c
	w.id = id
	return &w, nil
}

// ID returns the id it is stored under, or 0 when it is not stored yet.
func (c *Component) ID() int64 { return c.id }

// Name returns its name.
func (c *Component) Name() string { return c.name }

// Description returns its description.
func (c *Component) Description() string { return c.description }

// Match returns whether all or any of the conditions must hold.
func (c *Component) Match() enums.ComponentMatch { return c.match }

// Action returns what it does with a request that matches.
func (c *Component) Action() enums.ComponentAction { return c.action }

// Conditions returns its conditions, in order.
func (c *Component) Conditions() []*Condition { return append([]*Condition(nil), c.conditions...) }

// Definition returns the definition without the id, as it is stored.
func (c *Component) Definition() Definition {
	conditions := make([]ConditionData, len(c.conditions))
	for i, condition := range c.conditions {
		conditions[i] = condition.Data()
	}
	return Definition{
		Name:        c.name,
		Description: c.description,
		Match:       string(c.match),
		Action:      string(c.action),
		Conditions:  conditions,
	}
}

// StageID returns its id in the pipeline, "component:<id>", or an error
// wrapping ErrNoStageID when it is not stored yet.
func (c *Component) StageID() (string, error) {
	if c.id == 0 {
		return "", noStageIDError{}
	}
	return IDPrefix + strconv.FormatInt(c.id, 10), nil
}

// IDOf returns the component id a stage id names, and false when it names
// no component.
func IDOf(stageID string) (int64, bool) {
	id, found := strings.CutPrefix(stageID, IDPrefix)
	if !found || !stageIDNumber.MatchString(id) {
		return 0, false
	}
	n, _ := strconv.ParseInt(id, 10, 64) // at most 18 digits: always fits
	return n, true
}

// Describe returns how the pipeline shows and judges it, or an error
// wrapping ErrNoStageID when it is not stored yet. Checking a component
// reads the request alone, in memory.
func (c *Component) Describe() (inspection.StageDescription, error) {
	id, err := c.StageID()
	if err != nil {
		return inspection.StageDescription{}, err
	}
	return inspection.StageDescription{
		ID:          id,
		Name:        c.name,
		Description: c.description,
		Kind:        enums.StageKindCustom,
		Verdicts:    []enums.Action{c.action.Verdict()},
		Cost:        enums.StageCostMemory,
	}, nil
}

// Matches reports whether a request meets the conditions, read the safe
// way for what the component does. A path with "//", "." or ".." inside
// reads two ways (httpx.RoutedPath and httpx.NormalizePath): the router
// may send "/x/../webhooks" to a route of its own, while the resolved path
// is "/webhooks". So:
//
//   - a component that allows lets a request through only when its
//     conditions hold on both readings, so "/x/../webhooks" cannot borrow
//     an allow written for "/webhooks";
//   - one that denies or challenges blocks it when they hold on either, so
//     "/x/../admin" is still blocked by a deny on "/admin".
//
// A negated path condition follows: a deny on "POST and not /api/*" blocks
// "POST /login/../api/x", which reads "/login/../api/x" to the router. A
// path that reads one way is checked once.
func (c *Component) Matches(visitor *inspection.Visitor) bool {
	resolved := c.meets(visitor, visitor.NormalizedPath())
	if visitor.RouterPath() == visitor.NormalizedPath() {
		return resolved
	}
	if c.action == enums.ComponentActionAllow {
		return resolved && c.meets(visitor, visitor.RouterPath())
	}
	return resolved || c.meets(visitor, visitor.RouterPath())
}

func (c *Component) meets(visitor *inspection.Visitor, path string) bool {
	for _, condition := range c.conditions {
		holds := condition.MatchesPath(visitor, path)
		if c.match == enums.ComponentMatchAny && holds {
			return true
		}
		if c.match == enums.ComponentMatchAll && !holds {
			return false
		}
	}
	return c.match == enums.ComponentMatchAll
}
