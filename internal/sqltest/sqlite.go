// Package sqltest holds the database/sql drivers the tests of the SQL
// stores run on (storage/sqlstore, and the admin panel's in panel): the
// module takes no dependencies, and the standard library has no SQL
// driver.
//
//   - OpenSQLite: a driver over the sqlite3 command-line shell, so the
//     stores run against a real SQLite engine;
//   - Scripted: a driver whose answers a test writes, for the statements
//     SQLite cannot run (MySQL's), logging every statement;
//   - Faults: the SQLite driver failing its n-th call on demand, and
//     Sweep, which fails every call of an operation in turn.
//
// Only tests import it.
package sqltest

// A database/sql driver over the sqlite3 command-line shell: each
// connection is one sqlite3 process on a database file, fed statements on
// stdin with their arguments bound through the shell's ".parameter set",
// and read back in ".mode json". Arguments are bound by both "?N" and
// "$N", so the PostgreSQL placeholders run too.

import (
	"bufio"
	"context"
	"database/sql"
	"database/sql/driver"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

var marker atomic.Int64

// SQLite is a connector of sqlite3 shells on File, Binary the shell.
type SQLite struct{ Binary, File string }

// Driver implements driver.Connector.
func (c SQLite) Driver() driver.Driver { return cliDriver{} }

// Connect implements driver.Connector: it starts a shell.
func (c SQLite) Connect(context.Context) (driver.Conn, error) {
	cmd := exec.Command(c.Binary, "-batch", c.File)
	// A pipe of one's own: the shell writes errors to stderr and rows to
	// stdout, which must come in one stream, in order.
	r, w := io.Pipe()
	cmd.Stdout, cmd.Stderr = w, w
	stdin, _ := cmd.StdinPipe() // fails only when Stdin is set, which it is not
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	conn := &cliConn{cmd: cmd, stdin: stdin, out: bufio.NewReader(r), pipe: w}
	go func() {
		// The shell's output ends with it.
		_ = w.CloseWithError(cmd.Wait())
	}()
	if _, err := conn.run(".mode json\n.timeout 5000\n", nil); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

type cliDriver struct{}

func (cliDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("sqltest: use the connector")
}

type cliConn struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser
	out   *bufio.Reader
	pipe  *io.PipeWriter
}

// Result is what a statement gave: rows of columns, the rows it changed
// and the last id it inserted.
type Result struct {
	Columns  []string
	Rows     [][]driver.Value
	Affected int64
	LastID   int64
}

// One is a result of one row of one value.
func One(v driver.Value) *Result {
	return &Result{Columns: []string{"v"}, Rows: [][]driver.Value{{v}}}
}

// run sends text (SQL or dot-commands) with args bound, and reads the
// output up to an end marker.
func (c *cliConn) run(text string, args []driver.NamedValue) (*Result, error) {
	var in strings.Builder
	in.WriteString(".parameter clear\n")
	for _, arg := range args {
		lit, err := literal(arg.Value)
		if err != nil {
			return nil, err
		}
		fmt.Fprintf(&in, ".parameter set ?%d \"%s\"\n.parameter set $%d \"%s\"\n", arg.Ordinal, lit, arg.Ordinal, lit)
	}
	in.WriteString(text)
	if !strings.HasSuffix(strings.TrimSpace(text), ";") && !strings.HasPrefix(text, ".") {
		in.WriteString(";")
	}
	end := fmt.Sprintf("__sqltest_end_%d__", marker.Add(1))
	fmt.Fprintf(&in, "\nSELECT changes() AS c, last_insert_rowid() AS r, '%s' AS m;\n", end)
	// A shell that is gone fails the read below.
	_, _ = io.WriteString(c.stdin, in.String())
	res := &Result{}
	var failure string
	for {
		line, err := c.out.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("sqltest: %v (output so far %q)", err, line)
		}
		line = strings.TrimRight(line, "\r\n")
		if strings.Contains(line, end) {
			row, _ := decodeRow(line)
			res.Affected, _ = row.values[0].(int64)
			res.LastID, _ = row.values[1].(int64)
			break
		}
		switch {
		case strings.HasPrefix(line, "Parse error") || strings.HasPrefix(line, "Runtime error") || strings.HasPrefix(line, "Error"):
			if failure == "" {
				failure = line
			}
		case strings.HasPrefix(line, "[{") || strings.HasPrefix(line, "{"):
			row, err := decodeRow(line)
			if err != nil {
				return nil, err
			}
			if res.Columns == nil {
				res.Columns = row.columns
			}
			res.Rows = append(res.Rows, row.values)
		}
	}
	if failure != "" {
		return nil, errors.New("sqltest: " + failure)
	}
	return res, nil
}

type cliRow struct {
	columns []string
	values  []driver.Value
}

// decodeRow reads one row line of .mode json, keeping the column order.
func decodeRow(line string) (cliRow, error) {
	line = strings.TrimPrefix(line, "[")
	line = strings.TrimSuffix(strings.TrimSuffix(line, "]"), ",")
	dec := json.NewDecoder(strings.NewReader(line))
	dec.UseNumber()
	var row cliRow
	if _, err := dec.Token(); err != nil {
		return row, err
	}
	for dec.More() {
		key, err := dec.Token()
		if err != nil {
			return row, err
		}
		var raw any
		if err := dec.Decode(&raw); err != nil {
			return row, err
		}
		row.columns = append(row.columns, key.(string))
		row.values = append(row.values, value(raw))
	}
	// The closing brace: Decoder.More reports false at the end of the
	// input on some Go versions, so "{" alone must fail here.
	if _, err := dec.Token(); err != nil {
		return row, err
	}
	return row, nil
}

func value(raw any) driver.Value {
	n, ok := raw.(json.Number)
	if !ok {
		return raw
	}
	if !strings.ContainsAny(string(n), ".eE") {
		if i, err := strconv.ParseInt(string(n), 10, 64); err == nil {
			return i
		}
	}
	f, _ := strconv.ParseFloat(string(n), 64)
	return f
}

// literal writes v as an SQL expression the shell evaluates; text goes as
// hex, so nothing in it needs quoting.
func literal(v any) (string, error) {
	switch v := v.(type) {
	case nil:
		return "NULL", nil
	case int64:
		return strconv.FormatInt(v, 10), nil
	case float64:
		return strconv.FormatFloat(v, 'e', -1, 64), nil
	case bool:
		if v {
			return "1", nil
		}
		return "0", nil
	case string:
		return "CAST(X'" + hex.EncodeToString([]byte(v)) + "' AS TEXT)", nil
	case []byte:
		return "X'" + hex.EncodeToString(v) + "'", nil
	}
	return "", fmt.Errorf("sqltest: cannot bind %T", v)
}

func (c *cliConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	res, err := c.run(query, args)
	if err != nil {
		return nil, err
	}
	return execResult{res.Affected, res.LastID}, nil
}

func (c *cliConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	res, err := c.run(query, args)
	if err != nil {
		return nil, err
	}
	return &rows{res: res}, nil
}

func (c *cliConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	if _, err := c.run("BEGIN", nil); err != nil {
		return nil, err
	}
	return cliTx{c}, nil
}

func (c *cliConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("sqltest: prepared statements are not supported")
}

func (c *cliConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}

// Close ends the shell: its input closed, it exits and its output ends.
func (c *cliConn) Close() error {
	err := c.stdin.Close()
	_, _ = io.Copy(io.Discard, c.out)
	return err
}

type cliTx struct{ c *cliConn }

func (t cliTx) Commit() error {
	_, err := t.c.run("COMMIT", nil)
	return err
}

func (t cliTx) Rollback() error {
	_, err := t.c.run("ROLLBACK", nil)
	return err
}

type execResult struct{ affected, lastID int64 }

func (r execResult) LastInsertId() (int64, error) { return r.lastID, nil }
func (r execResult) RowsAffected() (int64, error) { return r.affected, nil }

type rows struct {
	res  *Result
	next int
}

func (r *rows) Columns() []string { return r.res.Columns }
func (r *rows) Close() error      { return nil }

func (r *rows) Next(dest []driver.Value) error {
	if r.next >= len(r.res.Rows) {
		return io.EOF
	}
	copy(dest, r.res.Rows[r.next])
	r.next++
	return nil
}

// OpenSQLite opens a fresh SQLite database file through the shell, closed
// with the test, and returns it and the file. It fails the test when
// sqlite3 is missing (CI installs it).
func OpenSQLite(t testing.TB) (*sql.DB, string) {
	t.Helper()
	file := t.TempDir() + "/test.db"
	return Open(t, file), file
}

// Open opens the SQLite database file through the shell, closed with the
// test.
func Open(t testing.TB, file string) *sql.DB {
	t.Helper()
	db := sql.OpenDB(SQLite{Binary: Shell(t), File: file})
	t.Cleanup(func() { _ = db.Close() })
	return db
}

// Shell returns the sqlite3 shell's path, failing the test without one.
func Shell(t testing.TB) string {
	t.Helper()
	binary, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Fatal("the SQL store tests need the sqlite3 command-line shell on PATH")
	}
	return binary
}
