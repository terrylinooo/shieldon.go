package sqltest

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"errors"
	"slices"
	"sync"
	"testing"
)

// Scripted is a database/sql connector whose answers a test writes, for
// the statements SQLite cannot run (MySQL's). It logs every statement,
// BEGIN, COMMIT and ROLLBACK included.
type Scripted struct {
	// ConnectErr fails every connection.
	ConnectErr error
	// Answer answers a statement; nil answers each with an empty result.
	Answer func(query string, args []driver.NamedValue) (*Result, error)

	mu  sync.Mutex
	log []string
}

// Driver implements driver.Connector.
func (s *Scripted) Driver() driver.Driver { return cliDriver{} }

// Connect implements driver.Connector.
func (s *Scripted) Connect(context.Context) (driver.Conn, error) {
	if s.ConnectErr != nil {
		return nil, s.ConnectErr
	}
	return &scriptedConn{s}, nil
}

func (s *Scripted) record(query string, args []driver.NamedValue) (*Result, error) {
	s.mu.Lock()
	s.log = append(s.log, query)
	s.mu.Unlock()
	if s.Answer == nil {
		return &Result{}, nil
	}
	return s.Answer(query, args)
}

// Statements returns the statements run so far.
func (s *Scripted) Statements() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.log)
}

// OpenScripted opens s, closed with the test.
func OpenScripted(t testing.TB, s *Scripted) *sql.DB {
	t.Helper()
	db := sql.OpenDB(s)
	t.Cleanup(func() { _ = db.Close() })
	return db
}

type scriptedConn struct{ s *Scripted }

func (c *scriptedConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("sqltest: no prepare")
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
	return execResult{res.Affected, res.LastID}, nil
}

func (c *scriptedConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	res, err := c.s.record(query, args)
	if err != nil {
		return nil, err
	}
	return &rows{res: res}, nil
}

type scriptedTx struct{ s *Scripted }

func (t scriptedTx) Commit() error {
	_, err := t.s.record("COMMIT", nil)
	return err
}

func (t scriptedTx) Rollback() error {
	_, err := t.s.record("ROLLBACK", nil)
	return err
}

// ErrFault is the error Faults injects.
var ErrFault = errors.New("injected fault")

// Faults wraps the SQLite shell driver and fails its n-th call
// (statement, row read, begin, commit or rollback) once armed.
type Faults struct {
	inner  SQLite
	mu     sync.Mutex
	calls  int
	failAt int
}

// OpenFaults opens the SQLite file through a Faults on one connection,
// closed with the test.
func OpenFaults(t testing.TB, file string) (*sql.DB, *Faults) {
	t.Helper()
	f := &Faults{inner: SQLite{Binary: Shell(t), File: file}}
	db := sql.OpenDB(f)
	db.SetMaxOpenConns(1)
	t.Cleanup(func() { _ = db.Close() })
	return db, f
}

// Driver implements driver.Connector.
func (f *Faults) Driver() driver.Driver { return cliDriver{} }

// Connect implements driver.Connector.
func (f *Faults) Connect(ctx context.Context) (driver.Conn, error) {
	conn, err := f.inner.Connect(ctx)
	if err != nil {
		return nil, err
	}
	return &faultConn{f: f, c: conn.(*cliConn)}, nil
}

// Arm fails the n-th call from now.
func (f *Faults) Arm(n int) {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.calls, f.failAt = 0, n
}

// Disarm stops failing and returns how many calls were made since Arm.
func (f *Faults) Disarm() int {
	f.mu.Lock()
	defer f.mu.Unlock()
	f.failAt = 0
	return f.calls
}

func (f *Faults) hit() error {
	f.mu.Lock()
	defer f.mu.Unlock()
	if f.failAt == 0 {
		return nil
	}
	f.calls++
	if f.calls == f.failAt {
		return ErrFault
	}
	return nil
}

// Sweep runs op failing its first driver call, then its second, and so
// on until a run makes fewer calls than the one that fails: every
// injected fault must come back as op's error (wrapping ErrFault), and
// the clean run must succeed.
func Sweep(t testing.TB, f *Faults, name string, op func(ctx context.Context) error) {
	t.Helper()
	for n := 1; n < 1000; n++ {
		f.Arm(n)
		err := op(t.Context())
		if calls := f.Disarm(); calls < n {
			if err != nil {
				t.Errorf("%s: clean run failed: %v", name, err)
			}
			return
		}
		if !errors.Is(err, ErrFault) {
			t.Errorf("%s: fault at call %d: err = %v", name, n, err)
		}
	}
	t.Errorf("%s: never ran clean", name)
}

type faultConn struct {
	f *Faults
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
	f  *Faults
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
	f    *Faults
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
