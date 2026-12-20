package sqlstore_test

import "testing"

func TestSQLiteShellDriver(t *testing.T) {
	db, _ := openSQLite(t)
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
