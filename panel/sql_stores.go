package panel

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"slices"
	"sync"
	"time"

	"github.com/terrylinooo/shieldon.go/clock"
	"github.com/terrylinooo/shieldon.go/enums"
	"github.com/terrylinooo/shieldon.go/internal/phpstr"
	"github.com/terrylinooo/shieldon.go/storage/sqlstore"
)

// The panel's tables in a SQL database, with the sqlstore.Database's
// prefix: shieldon_panel_users, shieldon_panel_sessions and
// shieldon_panel_files by default. All three are shieldon.js's
// (PanelSqlSchema), statement for statement.
// panel_users has the columns of the Python port's too, and of the PHP
// package's shieldon_users (Python adds an index on role, which changes
// nothing here); "panel_users", not the PHP package's "users", so an
// app's accounts in shieldon_users (a Laravel migration's, with Laravel's
// password hashes) are never read or written. The Python port's
// panel_sessions has another shape (id, payload, expires_at; no
// account_id, data or last_seen_at): with CREATE TABLE IF NOT EXISTS
// under one name, whichever port creates it first breaks the other's
// sessions, so a database shared with a Python app gives the panel
// another prefix. A session of one port is never another's anyway (the
// keys and the data differ): the ports share the accounts only.
const (
	usersTable    = "panel_users"
	sessionsTable = "panel_sessions"
	filesTable    = "panel_files"
	auditTable    = "panel_audit"
)

// SQLTables returns the tables of SQLSchema, without the prefix, in the
// order it creates them.
func SQLTables() []string { return []string{usersTable, sessionsTable, filesTable, auditTable} }

// SQLSchema returns the schema of the panel's tables in db (Create,
// Drop, Statements), beside the firewall's (sqlstore.NewSchema) and with
// the same prefix. Every statement is idempotent, so Create can run on
// each deploy. Times are Unix seconds in BIGINT columns.
//
//   - panel_users (SQLAccountStore): an account a row, the username
//     unique and in lower case; the password is a PasswordHasher hash,
//     the TOTP secret sealed, the recovery codes SHA-256 hashes (a JSON
//     list), the permissions a JSON list.
//   - panel_sessions (SQLSessionStore): a session a row, keyed by the
//     keyed hash of its id (never the id), the session as JSON in data,
//     the account signed in (NULL for a guest), when it was saved last
//     and when it expires.
//   - panel_files (SQLTwoFactorPolicy): small named documents, as the PHP
//     package's shieldon_files: the name, a media type, the content and
//     when it changed.
//   - panel_audit (SQLAuditStore): the audit log, an entry a row, as the
//     PHP package's shieldon_audit and shieldon.js's panel_audit: the
//     actor's type, id and name, the event and its resource, the target,
//     the details before and after as JSON (before_json, after_json), the
//     address, the User-Agent and when.
func SQLSchema(db *sqlstore.Database) sqlstore.Schema {
	types := sqlstore.NewSchema(db).Types()
	bigint := types.BigInt
	content := "TEXT"
	if db.Dialect() == enums.DialectMySQL {
		content = "MEDIUMTEXT"
	}
	// Errors only for names that are not constants of this file.
	schema, _ := sqlstore.NewSchemaOf(db, []sqlstore.TableDef{
		{Name: usersTable, Columns: []string{
			types.ID,
			"username VARCHAR(64)" + types.Binary + " NOT NULL",
			"name VARCHAR(100) NOT NULL",
			"password VARCHAR(255) NOT NULL",
			"role VARCHAR(16) NOT NULL",
			"permissions TEXT NOT NULL",
			"two_factor_secret TEXT NULL",
			"two_factor_confirmed_at " + bigint + " NULL",
			"two_factor_recovery_codes TEXT NULL",
			"two_factor_last_step " + bigint + " NULL",
			"last_login_at " + bigint + " NULL",
			"last_login_ip VARCHAR(45) NULL",
			"created_at " + bigint + " NOT NULL",
			"updated_at " + bigint + " NOT NULL",
		}, Indexes: []sqlstore.IndexDef{
			{Suffix: "_username_unique", Columns: []string{"username"}, Unique: true},
		}},
		{Name: sessionsTable, Columns: []string{
			// The keyed hash of the cookie's id, never the id itself.
			"id CHAR(64)" + types.ASCII + " NOT NULL PRIMARY KEY",
			"account_id " + bigint + " NULL",
			"data TEXT NOT NULL",
			"last_seen_at " + bigint + " NOT NULL",
			"expires_at " + bigint + " NOT NULL",
		}, Indexes: []sqlstore.IndexDef{
			{Suffix: "_account_id_index", Columns: []string{"account_id"}},
			{Suffix: "_expires_at_index", Columns: []string{"expires_at"}},
		}},
		{Name: filesTable, Columns: []string{
			"name VARCHAR(191)" + types.Binary + types.ASCII + " NOT NULL PRIMARY KEY",
			"type VARCHAR(100) NOT NULL",
			"content " + content + " NOT NULL",
			"updated_at " + bigint + " NOT NULL",
		}},
		{Name: auditTable, Columns: []string{
			types.ID,
			"actor_type VARCHAR(16) NOT NULL",
			"actor_id VARCHAR(64) NULL",
			"actor_name VARCHAR(191) NOT NULL",
			"event VARCHAR(64)" + types.Binary + " NOT NULL",
			"resource VARCHAR(32)" + types.Binary + " NOT NULL",
			"target VARCHAR(255) NULL",
			"before_json TEXT NULL",
			"after_json TEXT NULL",
			"ip VARCHAR(45) NULL",
			"user_agent VARCHAR(512) NULL",
			"created_at " + bigint + " NOT NULL",
		}, Indexes: []sqlstore.IndexDef{{Suffix: "_created_at_index", Columns: []string{"created_at"}}}},
	})
	return schema
}

// quoted is the quoted, prefixed name of one of the panel's tables: a
// constant joined to the prefix sqlstore.NewDatabase validated.
func quoted(db *sqlstore.Database, table string) string {
	return db.Dialect().Quote(db.Prefix() + table)
}

const accountColumns = "id, username, name, password, role, permissions, two_factor_secret, two_factor_confirmed_at, " +
	"two_factor_recovery_codes, two_factor_last_step, last_login_at, last_login_ip, created_at, updated_at"

// SQLAccountStore keeps the accounts in the panel_users table of
// SQLSchema: every server of an app shares them, and the admin command
// of a program of the app's own (AdminCommand over this store) changes
// them for all. Usernames are unique through the table's unique index,
// so two servers creating one name at once store it once. Safe for
// concurrent use.
//
// A stored role this version does not know reads as a Viewer's, as the
// other stores read it; permissions or recovery codes that are not a JSON
// list of strings read as none.
//
// Over a Database of WithTx (a transaction of the caller's), an insert
// runs under a savepoint, so a username refused by the unique index is
// still ErrUsernameTaken on PostgreSQL, which aborts a transaction whose
// statement failed.
type SQLAccountStore struct {
	db    *sqlstore.Database
	table string
}

// NewSQLAccountStore returns a store in db, whose tables SQLSchema
// creates.
func NewSQLAccountStore(db *sqlstore.Database) *SQLAccountStore {
	return &SQLAccountStore{db: db, table: quoted(db, usersTable)}
}

var _ AccountStore = (*SQLAccountStore)(nil)

// Insert implements AccountStore. A username taken, found before the
// insert or refused by the unique index (another server's insert in
// between), is ErrUsernameTaken.
func (s *SQLAccountStore) Insert(ctx context.Context, account Account) (int64, error) {
	username := phpstr.Lower(account.Username)
	if _, found, err := s.FindByUsername(ctx, username); err != nil || found {
		return 0, takenOr(err)
	}
	return s.insert(ctx, account, username)
}

// insertSavepoint guards an insert in a transaction of the caller's.
const insertSavepoint = "shieldon_panel_insert"

// insert stores account under username, which no row had a moment ago.
func (s *SQLAccountStore) insert(ctx context.Context, account Account, username string) (int64, error) {
	if err := s.insertRow(ctx, account, username); err != nil {
		return 0, err
	}
	return s.db.Int(ctx, "SELECT id FROM "+s.table+" WHERE username = ?", username)
}

// insertRow inserts the row. In a transaction of the caller's (a
// Database of WithTx), the insert runs under a savepoint, rolled back
// when it fails: PostgreSQL aborts a transaction one of whose statements
// failed, and the lookup that tells the unique index's refusal apart has
// to run in it, as the caller's next statements do.
func (s *SQLAccountStore) insertRow(ctx context.Context, account Account, username string) error {
	inTx := s.db.InTransaction()
	if inTx {
		if _, err := s.db.Exec(ctx, "SAVEPOINT "+insertSavepoint); err != nil {
			return err
		}
	}
	_, err := s.db.Exec(ctx, "INSERT INTO "+s.table+" (username, name, password, role, permissions, two_factor_secret, "+
		"two_factor_confirmed_at, two_factor_recovery_codes, two_factor_last_step, last_login_at, last_login_ip, created_at, updated_at) "+
		"VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)",
		username, account.Name, account.PasswordHash, string(account.Role), list(account.Permissions),
		nullText(account.TwoFactor.Secret), nullUnix(account.TwoFactor.ConfirmedAt), codes(account.TwoFactor.RecoveryCodes),
		nullInt(account.TwoFactor.LastStep), nullUnix(account.LastLoginAt), nullText(account.LastLoginIP),
		account.CreatedAt.Unix(), account.UpdatedAt.Unix())
	if inTx {
		end := "RELEASE SAVEPOINT "
		if err != nil {
			end = "ROLLBACK TO SAVEPOINT "
		}
		if _, endErr := s.db.Exec(ctx, end+insertSavepoint); endErr != nil {
			return errors.Join(err, endErr)
		}
	}
	if err != nil {
		// The driver's error does not say portably which constraint
		// failed: a row there now is the unique index's refusal.
		if _, found, lookup := s.FindByUsername(ctx, username); lookup == nil && found {
			return ErrUsernameTaken
		}
		return err
	}
	return nil
}

// takenOr is err, or ErrUsernameTaken without one.
func takenOr(err error) error {
	if err != nil {
		return err
	}
	return ErrUsernameTaken
}

// Find implements AccountStore.
func (s *SQLAccountStore) Find(ctx context.Context, id int64) (Account, bool, error) {
	return s.one(ctx, "SELECT "+accountColumns+" FROM "+s.table+" WHERE id = ?", id)
}

// FindByUsername implements AccountStore.
func (s *SQLAccountStore) FindByUsername(ctx context.Context, username string) (Account, bool, error) {
	return s.one(ctx, "SELECT "+accountColumns+" FROM "+s.table+" WHERE username = ?", phpstr.Lower(username))
}

// All implements AccountStore.
func (s *SQLAccountStore) All(ctx context.Context) ([]Account, error) {
	return s.rows(ctx, "SELECT "+accountColumns+" FROM "+s.table+" ORDER BY username")
}

// SetPassword implements AccountStore.
func (s *SQLAccountStore) SetPassword(ctx context.Context, id int64, hash string, at time.Time) error {
	return s.update(ctx, id, "password = ?, updated_at = ?", hash, at.Unix())
}

// SetTwoFactor implements AccountStore.
func (s *SQLAccountStore) SetTwoFactor(ctx context.Context, id int64, twoFactor TwoFactor, at time.Time) error {
	return s.update(ctx, id, "two_factor_secret = ?, two_factor_confirmed_at = ?, two_factor_recovery_codes = ?, two_factor_last_step = ?, updated_at = ?",
		nullText(twoFactor.Secret), nullUnix(twoFactor.ConfirmedAt), codes(twoFactor.RecoveryCodes), nullInt(twoFactor.LastStep), at.Unix())
}

// RecordLogin implements AccountStore.
func (s *SQLAccountStore) RecordLogin(ctx context.Context, id int64, at time.Time, ip string) error {
	return s.update(ctx, id, "last_login_at = ?, last_login_ip = ?", nullUnix(at), nullText(ip))
}

// UseTOTPStep implements AccountStore: one UPDATE whose condition is the
// check, so two requests at once cannot both use one code.
func (s *SQLAccountStore) UseTOTPStep(ctx context.Context, id int64, step int64) (bool, error) {
	n, err := s.changed(ctx, "UPDATE "+s.table+" SET two_factor_last_step = ? WHERE id = ? AND (two_factor_last_step IS NULL OR two_factor_last_step < ?)",
		step, id, step)
	if err != nil || n > 0 {
		return n > 0, err
	}
	return false, s.exists(ctx, id)
}

// SwapRecoveryCodes implements AccountStore: the codes are read, compared
// with current and replaced by an UPDATE conditioned on the stored text
// being still what was read, so a change in between (another request
// using a code) makes it false.
func (s *SQLAccountStore) SwapRecoveryCodes(ctx context.Context, id int64, current, next []string) (bool, error) {
	rows, err := s.db.Query(ctx, "SELECT two_factor_recovery_codes FROM "+s.table+" WHERE id = ?", id)
	if err != nil {
		return false, err
	}
	stored, err := scanAll(rows, func(rows *sql.Rows) (v sql.NullString, err error) { return v, rows.Scan(&v) })
	if err != nil {
		return false, err
	}
	if len(stored) == 0 {
		return false, ErrNoAccount
	}
	was := stored[0]
	if !slices.Equal(stringList(was), current) {
		return false, nil
	}
	if slices.Equal(current, next) {
		return true, nil
	}
	condition := "two_factor_recovery_codes IS NULL"
	args := []any{codes(next), id}
	if was.Valid {
		condition = "two_factor_recovery_codes = ?"
		args = append(args, was.String)
	}
	n, err := s.changed(ctx, "UPDATE "+s.table+" SET two_factor_recovery_codes = ? WHERE id = ? AND "+condition, args...)
	return n > 0, err
}

// update sets columns of the account with id, and is ErrNoAccount
// without one.
func (s *SQLAccountStore) update(ctx context.Context, id int64, set string, args ...any) error {
	n, err := s.changed(ctx, "UPDATE "+s.table+" SET "+set+" WHERE id = ?", append(args, id)...)
	if err != nil || n > 0 {
		return err
	}
	// MySQL counts the rows changed, not the rows found: an update to the
	// values a row has changes none.
	return s.exists(ctx, id)
}

// exists is nil when an account has id, and ErrNoAccount otherwise.
func (s *SQLAccountStore) exists(ctx context.Context, id int64) error {
	n, err := s.db.Int(ctx, "SELECT COUNT(*) FROM "+s.table+" WHERE id = ?", id)
	if err == nil && n == 0 {
		err = ErrNoAccount
	}
	return err
}

func (s *SQLAccountStore) changed(ctx context.Context, query string, args ...any) (int64, error) {
	res, err := s.db.Exec(ctx, query, args...)
	if err != nil {
		return 0, err
	}
	return res.RowsAffected()
}

func (s *SQLAccountStore) one(ctx context.Context, query string, args ...any) (Account, bool, error) {
	all, err := s.rows(ctx, query, args...)
	if err != nil || len(all) == 0 {
		return Account{}, false, err
	}
	return all[0], true, nil
}

func (s *SQLAccountStore) rows(ctx context.Context, query string, args ...any) ([]Account, error) {
	rows, err := s.db.Query(ctx, query, args...)
	if err != nil {
		return nil, err
	}
	return scanAll(rows, scanAccount)
}

func scanAccount(rows *sql.Rows) (Account, error) {
	var (
		a                                  Account
		role, permissions                  string
		secret, recovery, ip               sql.NullString
		confirmedAt, lastStep, lastLoginAt sql.NullInt64
		createdAt, updatedAt               int64
	)
	err := rows.Scan(&a.ID, &a.Username, &a.Name, &a.PasswordHash, &role, &permissions, &secret, &confirmedAt,
		&recovery, &lastStep, &lastLoginAt, &ip, &createdAt, &updatedAt)
	if err != nil {
		return Account{}, err
	}
	parsed, ok := enums.ParseRole(role)
	if !ok {
		// As PHP's AccountStore reads a role it does not know.
		parsed = enums.RoleViewer
	}
	a.Role = parsed
	a.Permissions = stringList(sql.NullString{String: permissions, Valid: true})
	if a.Permissions == nil {
		a.Permissions = []string{}
	}
	a.TwoFactor = TwoFactor{
		Secret:        secret.String,
		ConfirmedAt:   nullTime(confirmedAt),
		RecoveryCodes: stringList(recovery),
	}
	if lastStep.Valid {
		a.TwoFactor.LastStep = &lastStep.Int64
	}
	a.LastLoginAt, a.LastLoginIP = nullTime(lastLoginAt), ip.String
	a.CreatedAt, a.UpdatedAt = clock.At(createdAt), clock.At(updatedAt)
	return a, nil
}

// scanAll reads every row with scan and closes rows.
func scanAll[T any](rows *sql.Rows, scan func(*sql.Rows) (T, error)) ([]T, error) {
	defer rows.Close()
	var out []T
	for rows.Next() {
		v, err := scan(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	return out, rows.Err()
}

// list is a JSON list of strings, "[]" for none.
func list(items []string) string {
	if len(items) == 0 {
		return "[]"
	}
	// A list of strings always encodes.
	data, _ := json.Marshal(items)
	return string(data)
}

// codes is the recovery codes' hashes as stored: a JSON list, or NULL for
// none.
func codes(items []string) any {
	if len(items) == 0 {
		return nil
	}
	return list(items)
}

// stringList reads a JSON list of strings; anything else (NULL, an empty
// list, damaged text) is none, nil.
func stringList(stored sql.NullString) []string {
	var items []string
	if !stored.Valid || json.Unmarshal([]byte(stored.String), &items) != nil || len(items) == 0 {
		return nil
	}
	return items
}

func nullText(s string) any {
	if s == "" {
		return nil
	}
	return s
}

func nullUnix(t time.Time) any {
	if t.IsZero() {
		return nil
	}
	return t.Unix()
}

func nullInt(n *int64) any {
	if n == nil {
		return nil
	}
	return *n
}

func nullTime(n sql.NullInt64) time.Time {
	if !n.Valid {
		return time.Time{}
	}
	return clock.At(n.Int64)
}

// SQLSessionStore keeps the sessions in the panel_sessions table of
// SQLSchema: every server of an app answers every signed-in request, and
// a restart signs no one out. A row is keyed by the keyed hash of the
// session's id (the panel's HMAC-SHA256 under its secret key), never the
// id, so a copy of the table opens no session; the session holds no
// password and no secret but its CSRF token. Times are whole seconds: a
// session expires at the second its lifetime ends.
//
// A session expired is never loaded; the expired rows are deleted at
// most once a minute by each store, after a save, through the index on
// expires_at, so a flood of guests' sessions costs no scan per request;
// a sweep that fails fails no save, and the next save sweeps.
// A row whose data is not a session (damaged) is no session. Safe for
// concurrent use.
type SQLSessionStore struct {
	db    *sqlstore.Database
	table string
	now   func() time.Time

	mu          sync.Mutex
	nextSweep   time.Time
	sweeps      int // for the tests
	sweepErrors int // for the tests
}

// NewSQLSessionStore returns a store in db, whose tables SQLSchema
// creates, reading the time from now (nil: time.Now).
func NewSQLSessionStore(db *sqlstore.Database, now func() time.Time) *SQLSessionStore {
	if now == nil {
		now = time.Now
	}
	return &SQLSessionStore{db: db, table: quoted(db, sessionsTable), now: now}
}

var _ SessionStore = (*SQLSessionStore)(nil)

// Load implements SessionStore.
func (s *SQLSessionStore) Load(ctx context.Context, key string) (Session, bool, error) {
	rows, err := s.db.Query(ctx, "SELECT data FROM "+s.table+" WHERE id = ? AND expires_at > ?", key, s.now().Unix())
	if err != nil {
		return Session{}, false, err
	}
	data, err := scanAll(rows, func(rows *sql.Rows) (v string, err error) { return v, rows.Scan(&v) })
	if err != nil || len(data) == 0 {
		return Session{}, false, err
	}
	var session Session
	if json.Unmarshal([]byte(data[0]), &session) != nil {
		return Session{}, false, nil
	}
	return session, true, nil
}

// Save implements SessionStore.
func (s *SQLSessionStore) Save(ctx context.Context, key string, session Session, ttl time.Duration) error {
	now := s.now()
	// A Session always encodes.
	data, _ := json.Marshal(session)
	var account any
	if session.UserID != 0 {
		account = session.UserID
	}
	upsert := s.db.Dialect().Upsert(s.table, []string{"id", "account_id", "data", "last_seen_at", "expires_at"}, []string{"id"},
		[]string{"account_id", "data", "last_seen_at", "expires_at"})
	if _, err := s.db.Exec(ctx, upsert, key, account, string(data), now.Unix(), now.Add(ttl).Unix()); err != nil {
		return err
	}
	// The sweep is housekeeping: one that fails (a lock wait against
	// another server's writes, say) fails no request, and the next save
	// tries again.
	if s.sweepDue(now) {
		if _, err := s.db.Exec(ctx, "DELETE FROM "+s.table+" WHERE expires_at <= ?", now.Unix()); err != nil {
			s.sweepFailed()
		}
	}
	return nil
}

// sweepDue reports whether a save at now drops the expired sessions, at
// most once a sweepInterval.
func (s *SQLSessionStore) sweepDue(now time.Time) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	if now.Before(s.nextSweep) {
		return false
	}
	s.nextSweep = now.Add(sweepInterval)
	s.sweeps++
	return true
}

// sweepFailed makes the next save sweep.
func (s *SQLSessionStore) sweepFailed() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.nextSweep = time.Time{}
	s.sweepErrors++
}

// Delete implements SessionStore.
func (s *SQLSessionStore) Delete(ctx context.Context, key string) error {
	_, err := s.db.Exec(ctx, "DELETE FROM "+s.table+" WHERE id = ?", key)
	return err
}

// twoFactorPolicyName is the policy's row in panel_files, as in the PHP
// package's shieldon_files.
const twoFactorPolicyName = "panel.two-factor-policy"

// SQLTwoFactorPolicy keeps the two-factor policy in one row of the
// panel_files table of SQLSchema (named "panel.two-factor-policy", the
// roles as a JSON list, as PHP's TwoFactorPolicy keeps it in
// shieldon_files and shieldon.js in panel_files), so every server reads
// the policy an Owner set. A row whose content is not a list reads as no
// role, and a role this version does not know is left out. Safe for
// concurrent use.
type SQLTwoFactorPolicy struct {
	db *sqlstore.Database
}

// NewSQLTwoFactorPolicy returns a policy in db, whose tables SQLSchema
// creates.
func NewSQLTwoFactorPolicy(db *sqlstore.Database) *SQLTwoFactorPolicy {
	return &SQLTwoFactorPolicy{db: db}
}

var _ TwoFactorPolicy = (*SQLTwoFactorPolicy)(nil)

// Roles implements TwoFactorPolicy.
func (p *SQLTwoFactorPolicy) Roles(ctx context.Context) ([]enums.Role, error) {
	rows, err := p.db.Query(ctx, "SELECT content FROM "+quoted(p.db, filesTable)+" WHERE name = ?", twoFactorPolicyName)
	if err != nil {
		return nil, err
	}
	contents, err := scanAll(rows, func(rows *sql.Rows) (string, error) {
		var content string
		err := rows.Scan(&content)
		return content, err
	})
	if err != nil {
		return nil, err
	}
	var names []string
	if len(contents) > 0 {
		names = policyNames(contents[0])
	}
	return roleList(names), nil
}

// policyNames are the strings of the policy row's JSON list, as
// shieldon.js's SqlTwoFactorPolicyStore reads it: an element that is not
// a string is left out, not the row; anything but a list is no role.
func policyNames(content string) []string {
	var items []any
	if json.Unmarshal([]byte(content), &items) != nil {
		return nil
	}
	var names []string
	for _, item := range items {
		if name, ok := item.(string); ok {
			names = append(names, name)
		}
	}
	return names
}

// SetRoles implements TwoFactorPolicy.
func (p *SQLTwoFactorPolicy) SetRoles(ctx context.Context, roles []enums.Role, at time.Time) error {
	upsert := p.db.Dialect().Upsert(quoted(p.db, filesTable), []string{"name", "type", "content", "updated_at"},
		[]string{"name"}, []string{"type", "content", "updated_at"})
	_, err := p.db.Exec(ctx, upsert, twoFactorPolicyName, "application/json", roleJSON(roles), at.Unix())
	return err
}
