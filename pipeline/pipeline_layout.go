package pipeline

import (
	"slices"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/inspection"
)

// The settings a layout is stored under, over the configuration.
const (
	SettingOrder    = "pipeline.order"
	SettingEnabled  = "pipeline.enabled"
	SettingDisabled = "pipeline.disabled"
)

// Layout (PHP PipelineLayout) is the stages of the pipeline in the order
// they run, each switched on or off: what the configuration gives (the
// default), with what was stored at run time over it (the settings
// SettingOrder, SettingEnabled and SettingDisabled, which the Rule
// components page saves).
//
// The stored settings hold only what differs from the configuration, so a
// later change to the configuration still takes effect:
//
//   - The default order is the configured stages, in their order and
//     switched on; then each built-in stage the configuration leaves out,
//     switched off, right after the built-in that comes before it in
//     BuiltinStages; then the components built in the panel, switched off,
//     before the first filter.
//   - Switches: a stage in SettingEnabled is on, one in SettingDisabled is
//     off (it wins should a stage be in both), and any other follows the
//     configuration. Adding a built-in to the configured stages switches it
//     on, removing one switches it off, unless the page switched it the
//     other way.
//   - Order: SettingOrder holds positions only, and is stored only when it
//     differs from the default. A stage it does not name (a type added to
//     the configuration, a new component) is put right after the stage that
//     comes before it in the default order.
//   - An id the stored settings name that no stage has (a type removed from
//     the configuration, a deleted component) is left out and listed in
//     Unknown.
//
// A Layout is immutable.
type Layout struct {
	entries []Entry
	// index is each id's position in entries.
	index           map[string]int
	defaults        []string
	defaultSwitches map[string]bool
	stored          bool
	unknown         []string
}

// Overrides are the stages switched the other way than the configuration
// has them, in pipeline order.
type Overrides struct {
	Enabled  []string
	Disabled []string
}

// Settings are the settings that store a layout over the configuration:
// the values to store, by key, and the keys to forget.
type Settings struct {
	Values map[string][]string
	Forget []string
}

// Stored is what is stored over the configuration: the order (nil when
// none is stored; an empty, non-nil order is a stored one) and the ids
// switched on and off (the settings SettingOrder, SettingEnabled and
// SettingDisabled). The zero Stored is nothing stored.
type Stored struct {
	Order    []string
	Enabled  []string
	Disabled []string
}

// Arrange builds the layout from the configured stages in their order (on;
// their Enabled is ignored), every built-in stage in the order of
// BuiltinStages (those configured already are skipped), the components
// built in the panel, and what is stored over them.
//
// It returns an error wrapping inspection.ErrInvalidArgument when an
// entry's description does not fit (inspection.NewStageDescription): a
// configured stage of the app whose type name is not a valid id (generic,
// or over 191 characters) fails the whole layout rather than drop a stage
// the configuration asks for.
func Arrange(configured, builtins, components []Entry, stored Stored) (*Layout, error) {
	byID := map[string]Entry{}
	add := func(entry Entry, on bool) (string, bool, error) {
		stage, err := inspection.NewStageDescription(entry.Stage)
		if err != nil {
			return "", false, err
		}
		entry.Stage = stage
		if _, ok := byID[stage.ID]; ok {
			return stage.ID, false, nil
		}
		byID[stage.ID] = entry.Switched(on)
		return stage.ID, true, nil
	}

	var configuredIDs []string
	for _, entry := range configured {
		id, added, err := add(entry, true)
		if err != nil {
			return nil, err
		}
		if added {
			configuredIDs = append(configuredIDs, id)
		}
	}

	// Each left-out built-in goes right after the built-in before it.
	after := map[string][]string{}
	previous := ""
	for _, entry := range builtins {
		id, added, err := add(entry, false)
		if err != nil {
			return nil, err
		}
		if added {
			after[previous] = append(after[previous], id)
		}
		previous = id
	}

	defaults := followers(after, "")
	for _, id := range configuredIDs {
		defaults = append(defaults, id)
		defaults = append(defaults, followers(after, id)...)
	}

	firstFilter := len(defaults)
	for position, id := range defaults {
		if byID[id].Stage.Kind == enums.StageKindFilter {
			firstFilter = position
			break
		}
	}

	var fresh []string
	for _, entry := range components {
		id, added, err := add(entry, false)
		if err != nil {
			return nil, err
		}
		if added {
			fresh = append(fresh, id)
		}
	}
	defaults = slices.Insert(defaults, firstFilter, fresh...)

	switches := make(map[string]bool, len(byID))
	for id, entry := range byID {
		switches[id] = entry.Enabled
	}
	return merge(byID, defaults, switches, stored.Order, stored.Enabled, stored.Disabled), nil
}

// Rearranged returns this layout in another order and with other switches,
// as the Rule components page saves it: order must name every stage once,
// and disabled only stages there are. Every stage not in disabled is on.
//
// It returns an error wrapping ErrInvalidArgument when order is not every
// stage once, or disabled names a stage there is not.
func (l *Layout) Rearranged(order, disabled []string) (*Layout, error) {
	given := map[string]bool{}
	for _, id := range order {
		given[id] = true
	}
	if len(given) != len(order) || len(given) != len(l.index) || !l.knowsAll(order) {
		return nil, invalid("The order must name every stage of the pipeline once.")
	}
	if !l.knowsAll(disabled) {
		return nil, invalid("Only a stage of the pipeline can be switched off.")
	}

	off := map[string]bool{}
	for _, id := range disabled {
		off[id] = true
	}
	var on, offOverrides []string
	for _, id := range l.defaults {
		wanted, byDefault := !off[id], l.defaultSwitches[id]
		if wanted && !byDefault {
			on = append(on, id)
		} else if !wanted && byDefault {
			offOverrides = append(offOverrides, id)
		}
	}

	stored := slices.Clone(order)
	if slices.Equal(order, l.defaults) {
		stored = nil
	}
	return merge(l.byID(), l.defaults, l.defaultSwitches, stored, on, offOverrides), nil
}

// Reset returns the layout the configuration gives on its own, with
// nothing stored.
func (l *Layout) Reset() *Layout {
	return merge(l.byID(), l.defaults, l.defaultSwitches, nil, nil, nil)
}

func (l *Layout) knowsAll(ids []string) bool {
	for _, id := range ids {
		if _, ok := l.index[id]; !ok {
			return false
		}
	}
	return true
}

func (l *Layout) byID() map[string]Entry {
	byID := make(map[string]Entry, len(l.entries))
	for _, entry := range l.entries {
		byID[entry.ID()] = entry
	}
	return byID
}

// followers returns the built-ins that go after id, each followed by its
// own.
func followers(after map[string][]string, id string) []string {
	var ids []string
	for _, next := range after[id] {
		ids = append(ids, next)
		ids = append(ids, followers(after, next)...)
	}
	return ids
}

func merge(byID map[string]Entry, defaults []string, switches map[string]bool, order, enabled, disabled []string) *Layout {
	var ids, unknown []string
	seen := map[string]bool{}
	noteUnknown := func(id string) {
		if !slices.Contains(unknown, id) {
			unknown = append(unknown, id)
		}
	}
	for _, id := range order {
		if _, ok := byID[id]; !ok {
			noteUnknown(id)
		} else if !seen[id] {
			seen[id] = true
			ids = append(ids, id)
		}
	}

	// A stage the stored order does not name goes right after the stage
	// before it in the default order (first when none is).
	follow := map[string][]string{}
	anchor := ""
	for _, id := range defaults {
		if seen[id] {
			anchor = id
		} else {
			follow[anchor] = append(follow[anchor], id)
		}
	}
	merged := slices.Clone(follow[""])
	for _, id := range ids {
		merged = append(merged, id)
		merged = append(merged, follow[id]...)
	}

	on := map[string]bool{}
	off := map[string]bool{}
	for _, id := range enabled {
		on[id] = true
	}
	for _, id := range disabled {
		off[id] = true
	}
	for _, id := range slices.Concat(enabled, disabled) {
		if _, ok := byID[id]; !ok {
			noteUnknown(id)
		}
	}

	l := &Layout{
		entries:         make([]Entry, len(merged)),
		index:           make(map[string]int, len(merged)),
		defaults:        defaults,
		defaultSwitches: switches,
		stored:          order != nil || len(enabled) > 0 || len(disabled) > 0,
		unknown:         unknown,
	}
	for position, id := range merged {
		switched := switches[id]
		if off[id] {
			switched = false
		} else if on[id] {
			switched = true
		}
		l.entries[position] = byID[id].Switched(switched)
		l.index[id] = position
	}
	return l
}

// Entries returns the stages, in the order they run.
func (l *Layout) Entries() []Entry { return slices.Clone(l.entries) }

// Defaults returns the ids in the default order.
func (l *Layout) Defaults() []string { return slices.Clone(l.defaults) }

// Stored reports whether anything is stored over the configuration.
func (l *Layout) Stored() bool { return l.stored }

// Unknown returns the ids the stored settings name that no stage has, in
// the order they were met (the order first, then the switches).
func (l *Layout) Unknown() []string { return slices.Clone(l.unknown) }

// IDs returns the ids, in the order they run.
func (l *Layout) IDs() []string {
	ids := make([]string, len(l.entries))
	for i, entry := range l.entries {
		ids[i] = entry.ID()
	}
	return ids
}

// Enabled returns the stages switched on, in the order they run.
func (l *Layout) Enabled() []Entry {
	var enabled []Entry
	for _, entry := range l.entries {
		if entry.Enabled {
			enabled = append(enabled, entry)
		}
	}
	return enabled
}

// Find returns the stage of an id, and false when there is none.
func (l *Layout) Find(id string) (Entry, bool) {
	position, ok := l.index[id]
	if !ok {
		return Entry{}, false
	}
	return l.entries[position], true
}

// IsEnabled reports whether the stage of an id is there and switched on.
func (l *Layout) IsEnabled(id string) bool {
	entry, _ := l.Find(id)
	return entry.Enabled
}

// Moved reports whether the order differs from the default one.
func (l *Layout) Moved() bool { return !slices.Equal(l.IDs(), l.defaults) }

// Overrides returns the stages switched the other way than the
// configuration has them. Both lists are empty, not nil, when there are
// none.
func (l *Layout) Overrides() Overrides {
	overrides := Overrides{Enabled: []string{}, Disabled: []string{}}
	for _, entry := range l.entries {
		if entry.Enabled == l.defaultSwitches[entry.ID()] {
			continue
		}
		if entry.Enabled {
			overrides.Enabled = append(overrides.Enabled, entry.ID())
		} else {
			overrides.Disabled = append(overrides.Disabled, entry.ID())
		}
	}
	return overrides
}

// DiffersFromDefault reports whether the order or a switch differs from
// what the configuration gives on its own.
func (l *Layout) DiffersFromDefault() bool {
	overrides := l.Overrides()
	return l.Moved() || len(overrides.Enabled) > 0 || len(overrides.Disabled) > 0
}

// ToSettings returns the settings that store this layout over the
// configuration: the order when it differs from the default, and the
// switches that differ. What does not differ is forgotten, so it follows
// the configuration again. Forget lists the keys in the order
// SettingOrder, SettingEnabled, SettingDisabled.
func (l *Layout) ToSettings() Settings {
	overrides := l.Overrides()
	var order []string
	if l.Moved() {
		order = l.IDs()
	}
	settings := Settings{Values: map[string][]string{}, Forget: []string{}}
	for _, setting := range []struct {
		key string
		ids []string
	}{{SettingOrder, order}, {SettingEnabled, overrides.Enabled}, {SettingDisabled, overrides.Disabled}} {
		if len(setting.ids) == 0 {
			settings.Forget = append(settings.Forget, setting.key)
		} else {
			settings.Values[setting.key] = setting.ids
		}
	}
	return settings
}
