package events

// SettingsUpdated is dispatched after stored settings changed
// (actions.UpdateSettings). Listeners drop cached copies of the settings.
type SettingsUpdated struct {
	// Stored is the keys whose values were stored.
	Stored []string
	// Forgotten is the keys removed, so their static value applies again.
	Forgotten []string
}
