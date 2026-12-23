package setup_test

// The examples of README.md, "Choosing the storage", compiled with the
// tests so the README cannot drift from the API. They are not run (no
// Output comment): they need a database driver, a server and secrets.

import (
	"context"
	"database/sql"
	"log"
	"net/http"
	"os"
	"slices"

	"github.com/terrylinooo/shieldon.go/contracts"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/honeypot"
	"github.com/terrylinooo/shieldon.go/inspection"
	"github.com/terrylinooo/shieldon.go/middleware"
	"github.com/terrylinooo/shieldon.go/pipeline"
	"github.com/terrylinooo/shieldon.go/setup"
)

// The file driver, from shieldon.json and the environment: the panel's
// accounts, its sessions and the counters in a directory, no SQL driver.
func Example_file() {
	ctx := context.Background()
	// {"database": {"driver": "file", "path": "/var/lib/myapp/shieldon"},
	//  "panel": {"secure_cookie": true}}
	data, err := os.ReadFile("/etc/myapp/shieldon.json")
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := setup.LoadConfig(data)
	if err != nil {
		log.Fatal(err)
	}
	// SHIELDON_PANEL_SECRET_KEY, and whatever else the file leaves out.
	if cfg, err = cfg.WithEnv(os.Getenv); err != nil {
		log.Fatal(err)
	}
	s, err := setup.Build(cfg)
	if err != nil {
		log.Fatal(err) // "database.path is required for driver file: ..."
	}
	if err := s.Migrate(ctx); err != nil {
		log.Fatal(err)
	}
}

// SQLite: the app opens the file with the driver it imports
// (modernc.org/sqlite, mattn/go-sqlite3) and gives the connection; the
// panel's secret key comes from SHIELDON_PANEL_SECRET_KEY. The README's
// example.
func Example_sqlite() {
	conn, err := sql.Open("sqlite", "/var/lib/myapp/shieldon.sqlite")
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := setup.Config{
		Database: setup.DatabaseConfig{Driver: "sqlite", Connection: conn},
		Panel:    setup.PanelConfig{SecureCookie: true},
	}.WithEnv(os.Getenv) // SHIELDON_PANEL_SECRET_KEY
	if err != nil {
		log.Fatal(err)
	}
	s, err := setup.Build(cfg)
	if err != nil {
		log.Fatal(err)
	}
	if err := s.Migrate(context.Background()); err != nil {
		log.Fatal(err)
	}

	// The stages of the PHP package's config/shieldon.php (cfg.Firewall.Stages
	// nil), as the panel's Rule components page orders and switches them:
	// read for every request, so a change there is in force at once.
	shield, err := middleware.New(s.Firewall(), middleware.Options{})
	if err != nil {
		log.Fatal(err)
	}
	admin, err := s.Panel() // the configured accounts, sessions, policy and counters
	if err != nil {
		log.Fatal(err)
	}
	mux := http.NewServeMux()
	mux.Handle(admin.Path()+"/", admin)
	mux.Handle(admin.Path(), admin)
	mux.Handle("/", shield(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { _, _ = w.Write([]byte("Hello")) })))
	log.Fatal(http.ListenAndServe(":8080", mux))
}

// MySQL with the app's own connection (go-sql-driver/mysql), the rest
// from shieldon.json and the environment.
func Example_mysql() {
	conn, err := sql.Open("mysql", os.Getenv("DATABASE_DSN"))
	if err != nil {
		log.Fatal(err)
	}
	data, err := os.ReadFile("/etc/myapp/shieldon.json") // {"database": {"driver": "mysql"}}
	if err != nil {
		log.Fatal(err)
	}
	cfg, err := setup.LoadConfig(data)
	if err != nil {
		log.Fatal(err)
	}
	cfg.Database.Connection = conn
	if cfg, err = cfg.WithEnv(os.Getenv); err != nil {
		log.Fatal(err)
	}
	if _, err := setup.Build(cfg); err != nil {
		log.Fatal(err)
	}
}

// redisCache stands for the app's Redis adapter, a contracts.Cache.
var redisCache contracts.Cache

// The tables in PostgreSQL, the counters and the panel's sessions in a
// Redis every server shares.
func Example_redis() {
	conn, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	s, err := setup.Build(setup.Config{
		Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn},
		Counters: setup.StoreConfig{Driver: "cache", Cache: redisCache},
		Panel: setup.PanelConfig{
			SecretKey: os.Getenv("SHIELDON_PANEL_SECRET_KEY"),
			Sessions:  setup.StoreConfig{Driver: "cache", Cache: redisCache},
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	_ = s
}

// The app's own command line, which links its driver: "myapp-shieldon
// migrate" and "myapp-shieldon admin create alice" on the app's database.
func ExampleCommand() {
	conn, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	// The configuration the app's server builds, the same variables
	// included (SHIELDON_DB_PREFIX names the same tables).
	cfg, err := setup.Config{Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn}}.WithEnv(os.Getenv)
	if err != nil {
		log.Fatal(err)
	}
	command := &setup.Command{
		Config: &cfg,
		Name:   "myapp-shieldon",
		Stdin:  os.Stdin, Stdout: os.Stdout, Stderr: os.Stderr,
	}
	os.Exit(command.Run(context.Background(), os.Args[1:]))
}

// CountryRule is a stage of the app's: it describes itself without
// reading its receiver, so the panel shows it while it is switched off,
// never built.
type CountryRule struct{ denied []string }

func (*CountryRule) Describe() inspection.StageDescription {
	return inspection.StageDescription{
		ID: "country", Name: "Countries", Description: "Denies the countries the app lists.",
		Kind: enums.StageKindRule, Verdicts: []enums.Action{enums.ActionDeny}, Cost: enums.StageCostMemory,
	}
}

func (r *CountryRule) Inspect(_ context.Context, v *inspection.Visitor) (*inspection.Verdict, error) {
	if country, _ := v.Header("cf-ipcountry"); slices.Contains(r.denied, country) {
		return inspection.Deny(enums.ReasonManualBan, "country", nil, nil), nil
	}
	return nil, nil
}

// The stages the firewall runs: Shieldon's own, built from the settings
// in force, and the app's, in the default order the Rule components page
// starts from. A stage switched off there is never built; a change made
// there (by any server sharing the database) is in force from the next
// request on.
func Example_stages() {
	conn, err := sql.Open("pgx", os.Getenv("DATABASE_URL"))
	if err != nil {
		log.Fatal(err)
	}
	s, err := setup.Build(setup.Config{
		Database: setup.DatabaseConfig{Driver: "pgsql", Connection: conn},
		Firewall: setup.FirewallConfig{
			Stages: []pipeline.Spec{
				pipeline.Builtin(pipeline.IDIP),
				pipeline.Builtin(pipeline.IDRuleList),
				// Built only while switched on, again when the settings change.
				pipeline.Lazy((*CountryRule)(nil), func(_ context.Context, b pipeline.Build) (inspection.Stage, error) {
					return &CountryRule{denied: []string{"XX"}}, nil
				}),
				pipeline.Builtin(pipeline.IDFrequency),
			},
			// Switched off unless the panel switches it on.
			Traps: honeypot.NewTrapFile("/var/lib/myapp/traps.json"),
		},
	})
	if err != nil {
		log.Fatal(err)
	}
	shield, err := middleware.New(s.Firewall(), middleware.Options{})
	if err != nil {
		log.Fatal(err)
	}
	_ = shield
}
