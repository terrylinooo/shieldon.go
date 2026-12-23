package setup

import (
	"context"
	"fmt"
	"strconv"

	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/panel"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

// ConfigSource is what the panel's System page names as the file its
// environment variables are read from: this package's reader of them.
const ConfigSource = "setup.ConfigFromEnv"

// environment is what the panel's System page says of the configuration:
// where each value comes from, every SHIELDON_* variable with the value
// in force, where each kind of data is kept, and whether the database
// answers.
func (s *Shieldon) environment() panel.Environment {
	return panel.Environment{
		Sources: map[string]panel.Source{
			"panel_path":      {Config: keyPanelPath, Env: EnvPanelPath},
			"session_minutes": {Config: keyPanelSessionMinutes, Env: EnvPanelSessionMinutes},
			"secret_key":      {Config: keyPanelSecretKey, Env: EnvPanelSecretKey},
			"secure_cookie":   {Config: "panel.secure_cookie"},
			"database":        {Config: keyDatabaseDriver, Env: EnvDatabaseDriver},
			"trusted_proxy":   {Config: keyTrustedPreset, Env: EnvTrustedProxyPreset},
		},
		Variables:  s.variables(),
		Storage:    s.storage(),
		ConfigFile: ConfigSource,
		Database:   string(s.Driver),
		Checks:     s.checks,
	}
}

// under returns app's environment with each field it leaves empty
// filled from the configuration's; the app's health checks, if any, run
// after the configuration's (the database answers).
func (s *Shieldon) under(app panel.Environment) panel.Environment {
	own := s.environment()
	if app.Sources == nil {
		app.Sources = own.Sources
	}
	if app.Variables == nil {
		app.Variables = own.Variables
	}
	if app.Storage == nil {
		app.Storage = own.Storage
	}
	if app.ConfigFile == "" {
		app.ConfigFile = own.ConfigFile
	}
	if app.Database == "" {
		app.Database = own.Database
	}
	if checks := app.Checks; checks == nil {
		app.Checks = own.Checks
	} else {
		app.Checks = func(ctx context.Context) []panel.HealthCheck {
			return append(own.Checks(ctx), checks(ctx)...)
		}
	}
	return app
}

// variables are the SHIELDON_* variables, each with the value in force
// (whether the configuration or the variable gave it); the secret key
// only set or not.
func (s *Shieldon) variables() []panel.SystemRow {
	cfg := s.cfg
	prefix := sqlstore.DefaultPrefix
	if cfg.Database.Prefix != nil {
		prefix = *cfg.Database.Prefix
	}
	var minutes any
	if cfg.Panel.SessionMinutes > 0 {
		minutes = cfg.Panel.SessionMinutes
	}
	rows := []struct {
		name, key string
		value     any
	}{
		{EnvDatabaseDriver, keyDatabaseDriver, string(s.Driver)},
		{EnvDatabasePath, keyDatabasePath, orNil(cfg.Database.Path)},
		{EnvDatabasePrefix, keyDatabasePrefix, prefix},
		{EnvCountersDriver, keyCountersDriver, string(s.counters)},
		{EnvPanelSessionsDriver, keySessionsDriver, string(s.sessions)},
		{EnvPanelPath, keyPanelPath, orNil(cfg.Panel.Path)},
		{EnvPanelSecretKey, keyPanelSecretKey, cfg.Panel.SecretKey != ""},
		{EnvPanelSessionMinutes, keyPanelSessionMinutes, minutes},
		{EnvTrustedProxyPreset, keyTrustedPreset, orNil(string(s.Visitors.Edge()))},
	}
	out := make([]panel.SystemRow, len(rows))
	for i, r := range rows {
		kind := "text"
		switch r.value.(type) {
		case bool:
			kind = "secret"
		case int:
			kind = "number"
		}
		key, name := r.key, r.name
		out[i] = panel.SystemRow{ID: name, Value: r.value, Kind: kind, Config: &key, Env: &name}
	}
	return out
}

func orNil(s string) any {
	if s == "" {
		return nil
	}
	return s
}

// storage is where each kind of data is kept.
func (s *Shieldon) storage() []panel.StorageEntry {
	database := func(id, table string) panel.StorageEntry {
		entry := panel.StorageEntry{ID: id, Type: "database", Store: text(string(s.Driver)), Config: keyDatabaseDriver}
		switch s.Driver {
		case enums.DatabaseDriverMemory, enums.DatabaseDriverFile:
			entry.Driver, entry.Status = text("memory"), enums.StorageStatusSingleServer
		default:
			entry.Driver, entry.Table = text(string(s.Driver)), text(s.Database.Prefix()+table)
			entry.Status = s.databaseStatus()
		}
		return entry
	}
	counters := panel.StorageEntry{ID: "counters", Type: "cache", Store: text(string(s.counters)), Config: keyCountersDriver}
	switch {
	case s.counters == enums.StoreDriverMemory:
		counters.Driver, counters.Status = text("memory"), enums.StorageStatusSingleServer
	case s.counters == enums.StoreDriverCache:
		counters.Class, counters.Status = text(fmt.Sprintf("%T", s.cfg.Counters.Cache)), enums.StorageStatusCustom
	case s.Driver == enums.DatabaseDriverFile:
		counters.Driver, counters.Status = text("file"), enums.StorageStatusSingleServer
	default:
		counters.Driver, counters.Table = text("database"), text(s.Database.Prefix()+"counters")
		counters.Status = s.databaseStatus()
		if counters.Status == enums.StorageStatusDatabase {
			counters.Status = enums.StorageStatusShared
		}
	}
	return []panel.StorageEntry{
		counters,
		database("rules", "rules"),
		database("logs", "logs"),
		database("settings", "settings"),
	}
}

// databaseStatus is what the SQL database means for the data: a file on
// this server for sqlite, shared by every server otherwise.
func (s *Shieldon) databaseStatus() enums.StorageStatus {
	if s.Driver == enums.DatabaseDriverSQLite {
		return enums.StorageStatusSingleServer
	}
	return enums.StorageStatusDatabase
}

// checks are the configuration's health checks: whether the database
// answers.
func (s *Shieldon) checks(ctx context.Context) []panel.HealthCheck {
	if s.Database == nil {
		detail := "driver memory: everything is kept in this process and lost at a restart"
		if s.Driver == enums.DatabaseDriverFile {
			detail = "driver file: the panel's accounts in " + strconv.Quote(s.Dir) + "; the rules, logs, settings and edge state in memory, lost at a restart"
		}
		return []panel.HealthCheck{{Label: "Database", Status: enums.HealthStatusWarn, Detail: detail}}
	}
	if err := s.Database.DB().PingContext(ctx); err != nil {
		return []panel.HealthCheck{{Label: "Database", Status: enums.HealthStatusFail, Detail: string(s.Driver) + " does not answer"}}
	}
	return []panel.HealthCheck{{Label: "Database", Status: enums.HealthStatusOK, Detail: string(s.Driver) + " answers"}}
}

func text(s string) *string { return &s }
