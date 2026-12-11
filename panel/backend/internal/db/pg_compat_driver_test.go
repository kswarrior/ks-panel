package db

import (
	"context"
	"database/sql/driver"
	"io"
	"strings"
	"testing"
)

func TestRebindPostgresSkipsLiteralsAndComments(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"SELECT * FROM users WHERE id = ?", "SELECT * FROM users WHERE id = $1"},
		{"SELECT '?' AS q, ? AS v", "SELECT '?' AS q, $1 AS v"},
		{"SELECT 'it''s ?' , ?", "SELECT 'it''s ?' , $1"},
		{`SELECT "odd?col" FROM t WHERE a = ?`, `SELECT "odd?col" FROM t WHERE a = $1`},
		{"SELECT 1 -- what?\nWHERE id = ?", "SELECT 1 -- what?\nWHERE id = $1"},
		{"SELECT /* ? */ ? FROM t", "SELECT /* ? */ $1 FROM t"},
		{"SELECT ?, ?, ?", "SELECT $1, $2, $3"},
		{"UPDATE t SET a = ? WHERE b = 'x?y'", "UPDATE t SET a = $1 WHERE b = 'x?y'"},
	}
	for _, c := range cases {
		if got := Rebind("postgres", c.in); got != c.want {
			t.Errorf("Rebind(%q)\n got: %q\nwant: %q", c.in, got, c.want)
		}
	}
	if got := Rebind("mysql", "SELECT ?"); got != "SELECT ?" {
		t.Errorf("mysql must stay untouched, got %q", got)
	}
}

func TestInsertShapeDetection(t *testing.T) {
	if !isBareInsert("INSERT INTO users (a) VALUES (?)") {
		t.Fatal("plain insert not detected")
	}
	if isBareInsert("INSERTED INTO users") {
		t.Fatal("identifier prefix must not count as INSERT")
	}
	if isBareInsert("UPDATE users SET a = ?") {
		t.Fatal("update miscategorised as insert")
	}
	if !isBareInsert("/* c */ -- note\nINSERT INTO t VALUES (1)") {
		t.Fatal("leading comments should be skipped")
	}
	if !hasTopLevelKeyword("INSERT INTO t (a) VALUES (1) RETURNING id", "RETURNING") {
		t.Fatal("RETURNING missed")
	}
	if hasTopLevelKeyword("INSERT INTO t (a) VALUES ('RETURNING id')", "RETURNING") {
		t.Fatal("RETURNING inside literal must be ignored")
	}
	for in, want := range map[string]string{
		"INSERT INTO users (a) VALUES (?)":              "users",
		"insert into public.roles (name) values (?)":    "public.roles",
		"INSERT INTO t SELECT * FROM x":                 "t",
		"INSERT INTO \"quoted\" (a) VALUES (?)":         "",
		"WITH x AS (INSERT INTO t VALUES (1)) SELECT 1": "",
	} {
		if got := insertTargetTable(in); got != want {
			t.Errorf("insertTargetTable(%q) = %q, want %q", in, got, want)
		}
	}
}

// fakeConn implements just enough driver interfaces for the shim tests.
type fakeConn struct {
	idTables map[string]bool
	queries  []string
	execs    []string
}

func (c *fakeConn) Prepare(query string) (driver.Stmt, error) {
	c.queries = append(c.queries, query)
	return &fakeStmt{conn: c, query: query}, nil
}
func (c *fakeConn) Close() error              { return nil }
func (c *fakeConn) Begin() (driver.Tx, error) { return nil, io.EOF }

func (c *fakeConn) QueryContext(_ context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	c.queries = append(c.queries, query)
	if strings.Contains(query, "pg_attribute") {
		table := ""
		if len(args) > 0 {
			table, _ = args[0].Value.(string)
		}
		if c.idTables[table] {
			return &fakeRows{cols: []string{"?column?"}, data: [][]driver.Value{{int64(1)}}}, nil
		}
		return &fakeRows{cols: []string{"?column?"}}, nil
	}
	return &fakeRows{cols: []string{"id"}, data: [][]driver.Value{{int64(42)}}}, nil
}

func (c *fakeConn) ExecContext(_ context.Context, query string, _ []driver.NamedValue) (driver.Result, error) {
	c.execs = append(c.execs, query)
	return driver.RowsAffected(1), nil
}

type fakeStmt struct {
	conn  *fakeConn
	query string
}

func (s *fakeStmt) Close() error  { return nil }
func (s *fakeStmt) NumInput() int { return -1 }
func (s *fakeStmt) Exec([]driver.Value) (driver.Result, error) {
	return s.conn.ExecContext(context.Background(), s.query, nil)
}
func (s *fakeStmt) Query([]driver.Value) (driver.Rows, error) {
	return s.conn.QueryContext(context.Background(), s.query, nil)
}
func (s *fakeStmt) ExecContext(ctx context.Context, _ []driver.NamedValue) (driver.Result, error) {
	return s.conn.ExecContext(ctx, s.query, nil)
}
func (s *fakeStmt) QueryContext(ctx context.Context, _ []driver.NamedValue) (driver.Rows, error) {
	return s.conn.QueryContext(ctx, s.query, nil)
}

type fakeRows struct {
	cols []string
	data [][]driver.Value
	i    int
}

func (r *fakeRows) Columns() []string { return r.cols }
func (r *fakeRows) Close() error      { return nil }
func (r *fakeRows) Next(dest []driver.Value) error {
	if r.i >= len(r.data) {
		return io.EOF
	}
	copy(dest, r.data[r.i])
	r.i++
	return nil
}

func newCompatConn(idTables map[string]bool) (*pgxCompatConn, *fakeConn) {
	fc := &fakeConn{idTables: idTables}
	return &pgxCompatConn{Conn: fc, drv: &pgxCompatDriver{hasID: map[string]bool{}}}, fc
}

func TestCompatExecAppendsReturningForIDTable(t *testing.T) {
	c, fc := newCompatConn(map[string]bool{"widgets": true})
	res, err := c.ExecContext(context.Background(),
		"INSERT INTO widgets (name) VALUES (?)", []driver.NamedValue{{Ordinal: 1, Value: "w"}})
	if err != nil {
		t.Fatalf("exec: %v", err)
	}
	id, err := res.LastInsertId()
	if err != nil || id != 42 {
		t.Fatalf("LastInsertId = %d, %v; want 42", id, err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		t.Fatalf("RowsAffected = %d, want 1", n)
	}
	if len(fc.execs) != 0 {
		t.Fatalf("insert should route through Query, execs=%v", fc.execs)
	}
	found := false
	for _, q := range fc.queries {
		if strings.Contains(q, "RETURNING id") {
			found = true
			if !strings.Contains(q, "VALUES ($1)") {
				t.Fatalf("binds not rewritten: %q", q)
			}
		}
	}
	if !found {
		t.Fatalf("no RETURNING rewrite recorded: %v", fc.queries)
	}
}

func TestCompatExecLeavesIDLessTablesAlone(t *testing.T) {
	c, fc := newCompatConn(map[string]bool{})
	res, err := c.ExecContext(context.Background(),
		"INSERT INTO settings (key, value) VALUES (?, ?)",
		[]driver.NamedValue{{Ordinal: 1, Value: "k"}, {Ordinal: 2, Value: "v"}})
	if err != nil {
		t.Fatalf("exec: %v", err)
	}
	if n, _ := res.RowsAffected(); n != 1 {
		t.Fatalf("RowsAffected = %d, want 1", n)
	}
	if len(fc.execs) != 1 || strings.Contains(fc.execs[0], "RETURNING") {
		t.Fatalf("id-less insert must stay on Exec and unmodified: %v", fc.execs)
	}
	if !strings.Contains(fc.execs[0], "VALUES ($1, $2)") {
		t.Fatalf("binds not rewritten: %q", fc.execs[0])
	}
}

func TestCompatStmtExecReturning(t *testing.T) {
	c, fc := newCompatConn(map[string]bool{"widgets": true})
	stmt, err := c.PrepareContext(context.Background(), "INSERT INTO widgets (name) VALUES (?)")
	if err != nil {
		t.Fatalf("prepare: %v", err)
	}
	defer stmt.Close()
	res, err := stmt.(driver.StmtExecContext).ExecContext(context.Background(),
		[]driver.NamedValue{{Ordinal: 1, Value: "w"}})
	if err != nil {
		t.Fatalf("stmt exec: %v", err)
	}
	if id, _ := res.LastInsertId(); id != 42 {
		t.Fatalf("LastInsertId = %d, want 42", id)
	}
	if len(fc.execs) != 0 {
		t.Fatalf("prepared insert should query, execs=%v", fc.execs)
	}
}

func TestCompatQueryRebindsLiteralsSafely(t *testing.T) {
	c, fc := newCompatConn(nil)
	if _, err := c.QueryContext(context.Background(),
		"SELECT '?' AS q WHERE x = ?", []driver.NamedValue{{Ordinal: 1, Value: 1}}); err != nil {
		t.Fatalf("query: %v", err)
	}
	if len(fc.queries) == 0 || fc.queries[0] != "SELECT '?' AS q WHERE x = $1" {
		t.Fatalf("unexpected rewritten query: %v", fc.queries)
	}
}
