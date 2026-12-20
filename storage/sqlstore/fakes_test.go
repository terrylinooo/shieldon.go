package sqlstore_test

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"sync"
	"testing"
)

// scripted is a database/sql connector whose answers a test writes, for
// the MySQL statements, which SQLite cannot run. It logs every statement.
type scripted struct {
	mu         sync.Mutex
	log        []string
	connectErr error
	answer     func(query string, args []driver.NamedValue) (*cliResult, error)
}

func (s *scripted) Driver() driver.Driver { return cliDriver{} }

func (s *scripted) Connect(context.Context) (driver.Conn, error) {
	if s.connectErr != nil {
		return nil, s.connectErr
	}
	return &scriptedConn{s}, nil
}

func (s *scripted) record(query string, args []driver.NamedValue) (*cliResult, error) {
	s.mu.Lock()
	s.log = append(s.log, query)
	s.mu.Unlock()
	if s.answer == nil {
		return &cliResult{}, nil
	}
	return s.answer(query, args)
}

func (s *scripted) statements() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return append([]string(nil), s.log...)
}

type scriptedConn struct{ s *scripted }

func (c *scriptedConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("scripted: no prepare")
}
func (c *scriptedConn) Close() error { return nil }
func (c *scriptedConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}

func (c *scriptedConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	if _, err := c.s.record("BEGIN", nil); err != nil {
		return nil, err
	}
	return scriptedTx{c.s}, nil
}

func (c *scriptedConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	res, err := c.s.record(query, args)
	if err != nil {
		return nil, err
	}
	return cliExecResult{res.affected, res.lastID}, nil
}

func (c *scriptedConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	res, err := c.s.record(query, args)
	if err != nil {
		return nil, err
	}
	return &cliRows{res: res}, nil
}

type scriptedTx struct{ s *scripted }

func (t scriptedTx) Commit() error {
	_, err := t.s.record("COMMIT", nil)
	return err
}

func (t scriptedTx) Rollback() error {
	_, err := t.s.record("ROLLBACK", nil)
	return err
}

func openScripted(t *testing.T, s *scripted) *sql.DB {
	t.Helper()
	db := sql.OpenDB(s)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// one is a result of one row of one value.
func one(v driver.Value) *cliResult {
	return &cliResult{columns: []string{"v"}, rows: [][]driver.Value{{v}}}
}

var errFault = errors.New("injected fault")

// faults wraps the sqlite3 shell driver and fails its failAt-th call
// (statement, row read, begin, commit or rollback) once armed.
type faults struct {
	inner  cliConnector
	mu     sync.Mutex
	calls  int
	failAt int
}

func (f *faults) Driver() driver.Driver { return cliDriver{} }

func (f *faults) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := f.inner.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &faultConn{f: f, c: conn.(*cliConn)}, nil
}

func (f *faults) arm(n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls, f.failAt = 0, n
}

// disarm stops failing and returns how many calls the run made.
func (f *faults) disarm() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failAt = 0
	return f.calls
}

func (f *faults) hit() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failAt == 0 {
		return nil
	}
	f.calls++
	if f.calls == f.failAt {
		return errFault
	}
	return nil
}

type faultConn struct {
	f *faults
	c *cliConn
}

func (c *faultConn) Prepare(q string) (driver.Stmt, error) { return c.c.Prepare(q) }
func (c *faultConn) Close() error                          { return c.c.Close() }
func (c *faultConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}

func (c *faultConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if err := c.f.hit(); err != nil {
		return nil, err
	}
	tx, err := c.c.BeginTx(ctx, opts)
	if err != nil {
		return nil, err
	}
	return faultTx{c.f, tx}, nil
}

func (c *faultConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	if err := c.f.hit(); err != nil {
		return nil, err
	}
	return c.c.ExecContext(ctx, query, args)
}

func (c *faultConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	if err := c.f.hit(); err != nil {
		return nil, err
	}
	rows, err := c.c.QueryContext(ctx, query, args)
	if err != nil {
		return nil, err
	}
	return &faultRows{f: c.f, rows: rows}, nil
}

type faultTx struct {
	f  *faults
	tx driver.Tx
}

func (t faultTx) Commit() error {
	if err := t.f.hit(); err != nil {
		// Leave the connection usable: the commit "failed", so roll back.
		_ = t.tx.Rollback()
		return err
	}
	return t.tx.Commit()
}

func (t faultTx) Rollback() error {
	if err := t.f.hit(); err != nil {
		_ = t.tx.Rollback()
		return err
	}
	return t.tx.Rollback()
}

type faultRows struct {
	f    *faults
	rows driver.Rows
}

func (r *faultRows) Columns() []string { return r.rows.Columns() }
func (r *faultRows) Close() error      { return r.rows.Close() }

func (r *faultRows) Next(dest []driver.Value) error {
	if err := r.f.hit(); err != nil {
		return err
	}
	return r.rows.Next(dest)
}
