package sqltest

import (
	"context"
	"database/sql/driver"
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"slices"
	"testing"
)

func TestSQLiteShellDriver(t *testing.T) {
	db, _ := OpenSQLite(t)
	ctx := t.Context()
	if _, err := db.ExecContext(ctx, "CREATE TABLE t (a INTEGER, b TEXT, c REAL)"); err != nil {
		t.Fatal(err)
	}
	res, err := db.ExecContext(ctx, "INSERT INTO t VALUES (?, ?, ?), ($1 + 1, $2, NULL)", int64(5), "it's \"x\"\n\\é", 1.5)
	if err != nil {
		t.Fatal(err)
	}
	if n, _ := res.RowsAffected(); n != 2 {
		t.Errorf("affected = %d", n)
	}
	rows, err := db.QueryContext(ctx, "SELECT a, b, c FROM t ORDER BY a")
	if err != nil {
		t.Fatal(err)
	}
	defer rows.Close()
	var got []string
	for rows.Next() {
		var a int64
		var b string
		var c *float64
		if err := rows.Scan(&a, &b, &c); err != nil {
			t.Fatal(err)
		}
		got = append(got, b)
		if a == 6 && c != nil || a == 5 && (c == nil || *c != 1.5) {
			t.Errorf("row %d: c = %v", a, c)
		}
	}
	if len(got) != 2 || got[0] != "it's \"x\"\n\\é" {
		t.Errorf("got %q", got)
	}
	if _, err := db.ExecContext(ctx, "SELECT nope FROM t"); err == nil {
		t.Error("no error for a bad column")
	}
}

// begin calls the Begin every driver.Conn has, which database/sql calls
// only of a driver without BeginTx.
func begin(conn driver.Conn) (driver.Tx, error) {
	return conn.(interface{ Begin() (driver.Tx, error) }).Begin()
}

// recorder is a testing.TB that keeps its failures instead of failing.
type recorder struct {
	testing.TB
	failures []string
}

func (r *recorder) Helper() {}
func (r *recorder) Errorf(format string, args ...any) {
	r.failures = append(r.failures, fmt.Sprintf(format, args...))
}
func (r *recorder) Fatal(args ...any) { r.failures = append(r.failures, fmt.Sprint(args...)) }

func TestTheDriversAnswerWhatTheyDoNotDo(t *testing.T) {
	ctx := context.Background()
	for _, c := range []driver.Connector{SQLite{}, &Scripted{}, &Faults{}} {
		if _, err := c.Driver().Open(""); err == nil {
			t.Errorf("%T opens by name", c)
		}
	}
	// A shell that cannot start, or that is gone at once.
	if _, err := (SQLite{Binary: t.TempDir() + "/none"}).Connect(ctx); err == nil {
		t.Error("connected without a shell")
	}
	if _, err := (&Faults{inner: SQLite{Binary: "true"}}).Connect(ctx); err == nil {
		t.Error("connected to a shell that is gone")
	}

	_, file := OpenSQLite(t)
	conn, err := SQLite{Binary: Shell(t), File: file}.Connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Prepare("SELECT 1"); err == nil {
		t.Error("prepared")
	}
	tx, err := begin(conn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.(driver.ConnBeginTx).BeginTx(ctx, driver.TxOptions{}); err == nil {
		t.Error("a transaction in a transaction")
	}
	if err := tx.Rollback(); err != nil {
		t.Fatal(err)
	}
	if _, err := conn.(driver.QueryerContext).QueryContext(ctx, "SELECT nope", nil); err == nil {
		t.Error("no error for a bad query")
	}
	if _, err := conn.(driver.ExecerContext).ExecContext(ctx, "CREATE TABLE t (a INTEGER PRIMARY KEY, b BLOB, c INTEGER)", nil); err != nil {
		t.Fatal(err)
	}
	res, err := conn.(driver.ExecerContext).ExecContext(ctx, "INSERT INTO t (b, c) VALUES (?, ?)",
		[]driver.NamedValue{{Ordinal: 1, Value: []byte("x")}, {Ordinal: 2, Value: true}})
	if id, _ := res.LastInsertId(); err != nil || id != 1 {
		t.Fatalf("got %d, %v", id, err)
	}
	if _, err := conn.(driver.ExecerContext).ExecContext(ctx, "SELECT ?", []driver.NamedValue{{Ordinal: 1, Value: struct{}{}}}); err == nil {
		t.Error("bound a struct")
	}
	// A row that is not JSON.
	other, err := SQLite{Binary: Shell(t), File: file}.Connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer other.Close()
	if _, err := other.(*cliConn).run(".mode list\nSELECT '{x';", nil); err == nil {
		t.Error("read a row that is not JSON")
	}
	for _, v := range []any{false, 2.5} {
		if _, err := literal(v); err != nil {
			t.Error(err)
		}
	}
	for _, line := range []string{"", "{", `{"a"`, `{"a":}`, `{"a":1]x`} {
		if _, err := decodeRow(line); err == nil {
			t.Errorf("%q decoded", line)
		}
	}
	if v := value(json.Number("1e400")); v != math.Inf(1) {
		t.Errorf("got %v", v)
	}
}

func TestTheScriptedDriver(t *testing.T) {
	errDown := errors.New("down")
	s := &Scripted{}
	db := OpenScripted(t, s)
	ctx := context.Background()
	if _, err := db.ExecContext(ctx, "X"); err != nil {
		t.Fatal(err)
	}
	tx, _ := db.BeginTx(ctx, nil)
	_ = tx.Rollback()
	conn, _ := s.Connect(ctx)
	if _, err := conn.Prepare("X"); err == nil {
		t.Error("prepared")
	}
	if _, err := begin(conn); err != nil {
		t.Error(err)
	}
	s.Answer = func(string, []driver.NamedValue) (*Result, error) { return nil, errDown }
	if _, err := begin(conn); !errors.Is(err, errDown) {
		t.Errorf("got %v", err)
	}
	if got := s.Statements(); !slices.Equal(got, []string{"X", "BEGIN", "ROLLBACK", "BEGIN", "BEGIN"}) {
		t.Errorf("got %q", got)
	}
}

func TestTheFaultsAndTheSweep(t *testing.T) {
	_, file := OpenSQLite(t)
	db, f := OpenFaults(t, file)
	ctx := context.Background()
	conn, err := f.Connect(ctx)
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close()
	if _, err := conn.Prepare("SELECT 1"); err == nil {
		t.Error("prepared")
	}
	// The shell's own errors come through too.
	tx, err := begin(conn)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := conn.(driver.ConnBeginTx).BeginTx(ctx, driver.TxOptions{}); err == nil {
		t.Error("a transaction in a transaction")
	}
	f.Arm(1)
	if err := tx.Rollback(); !errors.Is(err, ErrFault) {
		t.Errorf("got %v", err)
	}
	f.Disarm()
	if _, err := conn.(driver.QueryerContext).QueryContext(ctx, "SELECT nope", nil); err == nil {
		t.Error("no error for a bad query")
	}

	// A sweep that finds an operation hiding a fault, failing when clean,
	// or never running clean, fails.
	r := &recorder{TB: t}
	Sweep(r, f, "hides", func(ctx context.Context) error {
		_, _ = db.ExecContext(ctx, "SELECT 1")
		return nil
	})
	Sweep(r, f, "fails", func(context.Context) error { return errors.New("always") })
	Sweep(r, f, "endless", func(context.Context) error {
		for {
			if err := f.hit(); err != nil {
				return err
			}
		}
	})
	if len(r.failures) != 3 {
		t.Errorf("got %q", r.failures)
	}

	// Without the shell on PATH.
	t.Setenv("PATH", "")
	r = &recorder{TB: t}
	if Shell(r); len(r.failures) != 1 {
		t.Errorf("got %q", r.failures)
	}
}
