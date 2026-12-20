package sqlstore_test

// A database/sql driver over the sqlite3 command-line shell, for the tests
// only. The module takes no dependencies, and the standard library has no
// SQL driver, so the SQL stores are exercised against a real SQLite engine
// this way: each connection is one sqlite3 process on a database file,
// fed statements on stdin with their arguments bound through the shell's
// ".parameter set", and read back in ".mode json". Arguments are bound by
// both "?N" and "$N", so the PostgreSQL placeholders run too.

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
	"os"
	"os/exec"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
)

var cliMarker atomic.Int64

type cliConnector struct{ binary, file string }

func (c cliConnector) Driver() driver.Driver { return cliDriver{} }

func (c cliConnector) Connect(context.Context) (driver.Conn, error) {
	cmd := exec.Command(c.binary, "-batch", c.file)
	stdin, err := cmd.StdinPipe()
	if err != nil {
		return nil, err
	}
	r, w, err := os.Pipe()
	if err != nil {
		return nil, err
	}
	cmd.Stdout, cmd.Stderr = w, w
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	_ = w.Close()
	conn := &cliConn{cmd: cmd, stdin: stdin, out: bufio.NewReader(r), pipe: r}
	if _, err := conn.run(".mode json\n.timeout 5000\n", nil); err != nil {
		_ = conn.Close()
		return nil, err
	}
	return conn, nil
}

type cliDriver struct{}

func (cliDriver) Open(string) (driver.Conn, error) {
	return nil, errors.New("sqlitecli: use the connector")
}

type cliConn struct {
	cmd   *exec.Cmd
	stdin io.WriteCloser
	out   *bufio.Reader
	pipe  *os.File
}

type cliResult struct {
	columns  []string
	rows     [][]driver.Value
	affected int64
	lastID   int64
}

// run sends text (SQL or dot-commands) with args bound, and reads the
// output up to an end marker.
func (c *cliConn) run(text string, args []driver.NamedValue) (*cliResult, error) {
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
	marker := fmt.Sprintf("__sqlitecli_end_%d__", cliMarker.Add(1))
	fmt.Fprintf(&in, "\nSELECT changes() AS c, last_insert_rowid() AS r, '%s' AS m;\n", marker)
	if _, err := io.WriteString(c.stdin, in.String()); err != nil {
		return nil, err
	}
	res := &cliResult{}
	var failure string
	for {
		line, err := c.out.ReadString('\n')
		if err != nil {
			return nil, fmt.Errorf("sqlitecli: %v (output so far %q)", err, line)
		}
		line = strings.TrimRight(line, "\r\n")
		if strings.Contains(line, marker) {
			end, _ := decodeRow(line)
			res.affected, _ = end.values[0].(int64)
			res.lastID, _ = end.values[1].(int64)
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
			if res.columns == nil {
				res.columns = row.columns
			}
			res.rows = append(res.rows, row.values)
		}
	}
	if failure != "" {
		return nil, errors.New("sqlitecli: " + failure)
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
	return "", fmt.Errorf("sqlitecli: cannot bind %T", v)
}

func (c *cliConn) ExecContext(_ context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	res, err := c.run(query, args)
	if err != nil {
		return nil, err
	}
	return cliExecResult{res.affected, res.lastID}, nil
}

func (c *cliConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	res, err := c.run(query, args)
	if err != nil {
		return nil, err
	}
	return &cliRows{res: res}, nil
}

func (c *cliConn) BeginTx(context.Context, driver.TxOptions) (driver.Tx, error) {
	if _, err := c.run("BEGIN", nil); err != nil {
		return nil, err
	}
	return cliTx{c}, nil
}

func (c *cliConn) Prepare(string) (driver.Stmt, error) {
	return nil, errors.New("sqlitecli: prepared statements are not supported")
}

func (c *cliConn) Begin() (driver.Tx, error) {
	return c.BeginTx(context.Background(), driver.TxOptions{})
}

func (c *cliConn) Close() error {
	_ = c.stdin.Close()
	err := c.cmd.Wait()
	_ = c.pipe.Close()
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

type cliExecResult struct{ affected, lastID int64 }

func (r cliExecResult) LastInsertId() (int64, error) { return r.lastID, nil }
func (r cliExecResult) RowsAffected() (int64, error) { return r.affected, nil }

type cliRows struct {
	res  *cliResult
	next int
}

func (r *cliRows) Columns() []string { return r.res.columns }
func (r *cliRows) Close() error      { return nil }

func (r *cliRows) Next(dest []driver.Value) error {
	if r.next >= len(r.res.rows) {
		return io.EOF
	}
	copy(dest, r.res.rows[r.next])
	r.next++
	return nil
}

// openSQLite opens a fresh SQLite database file through the shell. Every
// test that needs one calls it; it fails the test when sqlite3 is missing
// (CI installs it).
func openSQLite(t *testing.T) (*sql.DB, string) {
	t.Helper()
	file := t.TempDir() + "/test.db"
	db := openFile(t, mustLookPath(t), file)
	return db, file
}

func mustLookPath(t *testing.T) string {
	t.Helper()
	binary, err := exec.LookPath("sqlite3")
	if err != nil {
		t.Fatal("the SQL store tests need the sqlite3 command-line shell on PATH")
	}
	return binary
}

func openFile(t *testing.T, binary, file string) *sql.DB {
	t.Helper()
	db := sql.OpenDB(cliConnector{binary: binary, file: file})
	t.Cleanup(func() { _ = db.Close() })
	return db
}
