package db

import (
	"context"
	"database/sql"
	"database/sql/driver"
	"io"
	"strconv"
	"strings"
	"sync"

	"github.com/jackc/pgx/v5/stdlib"
)

// pgxCompatDriver wraps pgx's database/sql driver so the panel's
// engine-portable SQL (every repository builds statements with "?" binds and
// calls LastInsertId after INSERT) keeps working on PostgreSQL.
//
// Two gaps are bridged:
//
//  1. Placeholders. pgx speaks Postgres' native "$1, $2" protocol and rejects
//     "?" outright. The wrapper rewrites "?" at prepare/exec time, exactly
//     like db.Rebind does for the repositories that call it explicitly.
//
//  2. Generated ids. Postgres has no LastInsertId; pgx's driver.Result is a
//     bare RowsAffected. For plain INSERTs into tables that actually have an
//     "id" column, the wrapper appends "RETURNING id", executes the statement
//     through Query, consumes the generated ids and returns a Result whose
//     LastInsertId is the first generated id. Tables without an "id" column
//     (junction tables, settings KV) are detected once through the catalog and
//     left untouched, so no statement is ever sent that would abort an open
//     transaction.
//
// The driver is registered as "pgx-rebind" and used only by
// postgresDialect.Open. SQLite/MySQL paths are untouched. The wrapper never
// implements driver.Execer/Queryer legacy interfaces; it implements the
// context variants and falls back to Prepare when the inner driver lacks
// them.
const pgxCompatDriverName = "pgx-rebind"

func init() {
	sql.Register(pgxCompatDriverName, &pgxCompatDriver{
		inner: stdlib.GetDefaultDriver(),
		hasID: make(map[string]bool),
	})
}

type pgxCompatDriver struct {
	inner driver.Driver

	mu    sync.Mutex
	hasID map[string]bool
}

func (d *pgxCompatDriver) Open(name string) (driver.Conn, error) {
	c, err := d.inner.Open(name)
	if err != nil {
		return nil, err
	}
	return &pgxCompatConn{Conn: c, drv: d}, nil
}

// tableHasID introspects once per table and caches the answer. Any
// introspection error is treated as "no id" so the actual statement is still
// attempted in its original form (the shim must never turn a working INSERT
// into a failure).
func (d *pgxCompatDriver) tableHasID(ctx context.Context, c driver.Conn, table string) bool {
	table = strings.TrimSpace(strings.ToLower(table))
	if table == "" {
		return false
	}
	d.mu.Lock()
	ok, cached := d.hasID[table]
	d.mu.Unlock()
	if cached {
		return ok
	}
	rows, err := queryConn(ctx, c,
		`SELECT 1 FROM pg_attribute WHERE attrelid = to_regclass($1) AND attname = 'id' AND NOT attisdropped LIMIT 1`,
		[]driver.NamedValue{{Ordinal: 1, Value: table}})
	if err != nil {
		return false
	}
	defer rows.Close()
	dest := make([]driver.Value, 1)
	has := rows.Next(dest) == nil
	_ = rows.Close()
	d.mu.Lock()
	d.hasID[table] = has
	d.mu.Unlock()
	return has
}

// rewriteQuery rebinds the statement and, for an INSERT into an id-bearing
// table without an existing RETURNING clause, asks the driver to append
// "RETURNING id". The bool reports whether the rewrite happened.
func (d *pgxCompatDriver) rewriteQuery(ctx context.Context, c driver.Conn, query string) (string, bool) {
	q := Rebind("postgres", query)
	if !isBareInsert(q) || hasTopLevelKeyword(q, "RETURNING") {
		return q, false
	}
	tbl := insertTargetTable(q)
	if tbl == "" || !d.tableHasID(ctx, c, tbl) {
		return q, false
	}
	trimmed := strings.TrimRight(q, " \t\r\n;")
	// The newline guards against a trailing "-- comment" swallowing the clause.
	return trimmed + "\nRETURNING id", true
}

type pgxCompatConn struct {
	driver.Conn
	drv *pgxCompatDriver
}

func (c *pgxCompatConn) Prepare(query string) (driver.Stmt, error) {
	return c.prepare(context.Background(), query)
}

func (c *pgxCompatConn) PrepareContext(ctx context.Context, query string) (driver.Stmt, error) {
	return c.prepare(ctx, query)
}

func (c *pgxCompatConn) prepare(ctx context.Context, query string) (driver.Stmt, error) {
	q, returning := c.drv.rewriteQuery(ctx, c.Conn, query)
	var (
		s   driver.Stmt
		err error
	)
	if pc, ok := c.Conn.(driver.ConnPrepareContext); ok {
		s, err = pc.PrepareContext(ctx, q)
	} else {
		s, err = c.Conn.Prepare(q)
	}
	if err != nil {
		return nil, err
	}
	return &pgxCompatStmt{Stmt: s, returning: returning}, nil
}

func (c *pgxCompatConn) ExecContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Result, error) {
	q, returning := c.drv.rewriteQuery(ctx, c.Conn, query)
	if !returning {
		return execConn(ctx, c.Conn, q, args)
	}
	rows, err := queryConn(ctx, c.Conn, q, args)
	if err != nil {
		return nil, err
	}
	return consumeInsertID(rows)
}

func (c *pgxCompatConn) QueryContext(ctx context.Context, query string, args []driver.NamedValue) (driver.Rows, error) {
	q := Rebind("postgres", query)
	return queryConn(ctx, c.Conn, q, args)
}

func (c *pgxCompatConn) Begin() (driver.Tx, error) { return c.Conn.Begin() }

func (c *pgxCompatConn) BeginTx(ctx context.Context, opts driver.TxOptions) (driver.Tx, error) {
	if bt, ok := c.Conn.(driver.ConnBeginTx); ok {
		return bt.BeginTx(ctx, opts)
	}
	return c.Conn.Begin()
}

func (c *pgxCompatConn) Ping(ctx context.Context) error {
	if p, ok := c.Conn.(driver.Pinger); ok {
		return p.Ping(ctx)
	}
	return nil
}

func (c *pgxCompatConn) ResetSession(ctx context.Context) error {
	if rs, ok := c.Conn.(driver.SessionResetter); ok {
		return rs.ResetSession(ctx)
	}
	return nil
}

func (c *pgxCompatConn) IsValid() bool {
	if v, ok := c.Conn.(driver.Validator); ok {
		return v.IsValid()
	}
	return true
}

func (c *pgxCompatConn) CheckNamedValue(nv *driver.NamedValue) error {
	if nc, ok := c.Conn.(driver.NamedValueChecker); ok {
		return nc.CheckNamedValue(nv)
	}
	return driver.ErrSkip
}

// pgxCompatStmt wraps a prepared statement. returning=true means the query
// text already ends in "RETURNING id", so Exec must consume the returned rows
// to synthesize LastInsertId.
type pgxCompatStmt struct {
	driver.Stmt
	returning bool
}

func (s *pgxCompatStmt) Exec(args []driver.Value) (driver.Result, error) {
	if !s.returning {
		return s.Stmt.Exec(args)
	}
	rows, err := s.Stmt.Query(args)
	if err != nil {
		return nil, err
	}
	return consumeInsertID(rows)
}

func (s *pgxCompatStmt) Query(args []driver.Value) (driver.Rows, error) {
	return s.Stmt.Query(args)
}

func (s *pgxCompatStmt) ExecContext(ctx context.Context, args []driver.NamedValue) (driver.Result, error) {
	if !s.returning {
		if es, ok := s.Stmt.(driver.StmtExecContext); ok {
			return es.ExecContext(ctx, args)
		}
		return s.Stmt.Exec(namedToValues(args))
	}
	var (
		rows driver.Rows
		err  error
	)
	if qs, ok := s.Stmt.(driver.StmtQueryContext); ok {
		rows, err = qs.QueryContext(ctx, args)
	} else {
		rows, err = s.Stmt.Query(namedToValues(args))
	}
	if err != nil {
		return nil, err
	}
	return consumeInsertID(rows)
}

func (s *pgxCompatStmt) QueryContext(ctx context.Context, args []driver.NamedValue) (driver.Rows, error) {
	if qs, ok := s.Stmt.(driver.StmtQueryContext); ok {
		return qs.QueryContext(ctx, args)
	}
	return s.Stmt.Query(namedToValues(args))
}

// insertResult is the LastInsertId-capable result returned for rewritten
// INSERTs. PostgreSQL generated ids are int64.
type insertResult struct {
	id   int64
	rows int64
}

func (r insertResult) LastInsertId() (int64, error) {
	if r.rows == 0 {
		// No row was generated (e.g. ON CONFLICT DO NOTHING). Surface the same
		// "no id" error callers saw on Postgres before the shim rather than
		// handing out a bogus 0.
		return 0, sql.ErrNoRows
	}
	return r.id, nil
}
func (r insertResult) RowsAffected() (int64, error) { return r.rows, nil }

// consumeInsertID drains a "RETURNING id" result set. The first id mirrors
// MySQL's multi-row LastInsertId semantics (first generated id); RowsAffected
// is the number of rows actually inserted (0 for ON CONFLICT DO NOTHING).
func consumeInsertID(rows driver.Rows) (driver.Result, error) {
	defer rows.Close()
	cols := rows.Columns()
	n := len(cols)
	if n == 0 {
		n = 1
	}
	dest := make([]driver.Value, n)
	var (
		first int64
		count int64
	)
	for {
		err := rows.Next(dest)
		if err == io.EOF {
			break
		}
		if err != nil {
			return nil, err
		}
		if count == 0 {
			if id, ok := asInt64(dest[0]); ok {
				first = id
			}
		}
		count++
	}
	return insertResult{id: first, rows: count}, nil
}

func asInt64(v driver.Value) (int64, bool) {
	switch x := v.(type) {
	case int64:
		return x, true
	case int32:
		return int64(x), true
	case int:
		return int64(x), true
	case []byte:
		n, err := strconv.ParseInt(string(x), 10, 64)
		return n, err == nil
	case string:
		n, err := strconv.ParseInt(x, 10, 64)
		return n, err == nil
	default:
		return 0, false
	}
}

// execConn runs an Exec on the inner connection, preferring the context
// interface and falling back to prepare+execute.
func execConn(ctx context.Context, c driver.Conn, query string, args []driver.NamedValue) (driver.Result, error) {
	if ec, ok := c.(driver.ExecerContext); ok {
		return ec.ExecContext(ctx, query, args)
	}
	stmt, err := prepareConn(ctx, c, query)
	if err != nil {
		return nil, err
	}
	defer stmt.Close()
	if es, ok := stmt.(driver.StmtExecContext); ok {
		return es.ExecContext(ctx, args)
	}
	return stmt.Exec(namedToValues(args))
}

// queryConn runs a Query on the inner connection, preferring the context
// interface and falling back to prepare+query.
func queryConn(ctx context.Context, c driver.Conn, query string, args []driver.NamedValue) (driver.Rows, error) {
	if qc, ok := c.(driver.QueryerContext); ok {
		return qc.QueryContext(ctx, query, args)
	}
	stmt, err := prepareConn(ctx, c, query)
	if err != nil {
		return nil, err
	}
	var rows driver.Rows
	if qs, ok := stmt.(driver.StmtQueryContext); ok {
		rows, err = qs.QueryContext(ctx, args)
	} else {
		rows, err = stmt.Query(namedToValues(args))
	}
	if err != nil {
		_ = stmt.Close()
		return nil, err
	}
	// Keep the statement alive until the caller closes the rows, mirroring
	// database/sql's own fallback for drivers without QueryerContext.
	return &rowsWithStmt{Rows: rows, stmt: stmt}, nil
}

type rowsWithStmt struct {
	driver.Rows
	stmt driver.Stmt
}

func (r *rowsWithStmt) Close() error {
	err := r.Rows.Close()
	if cerr := r.stmt.Close(); err == nil {
		err = cerr
	}
	return err
}

func prepareConn(ctx context.Context, c driver.Conn, query string) (driver.Stmt, error) {
	if pc, ok := c.(driver.ConnPrepareContext); ok {
		return pc.PrepareContext(ctx, query)
	}
	return c.Prepare(query)
}

func namedToValues(named []driver.NamedValue) []driver.Value {
	out := make([]driver.Value, len(named))
	for i := range named {
		out[i] = named[i].Value
	}
	return out
}

// isBareInsert reports whether the statement's first keyword is INSERT
// (comments/whitespace skipped).
func isBareInsert(q string) bool {
	masked := strings.TrimSpace(maskSQL(q))
	if len(masked) < len("INSERT") || !strings.EqualFold(masked[:len("INSERT")], "INSERT") {
		return false
	}
	if len(masked) > len("INSERT") && isIdentChar(masked[len("INSERT")]) {
		return false
	}
	return true
}

// hasTopLevelKeyword reports whether kw appears as a standalone keyword
// outside string literals, quoted identifiers and comments.
func hasTopLevelKeyword(q, kw string) bool {
	masked := strings.ToUpper(maskSQL(q))
	for _, f := range strings.Fields(masked) {
		if strings.Trim(f, "(),;") == strings.ToUpper(kw) {
			return true
		}
	}
	return false
}

// maskSQL blanks the contents of single-quoted strings, double-quoted /
// backtick identifiers and SQL comments, preserving length so callers can
// scan the remaining text without false positives.
func maskSQL(q string) string {
	b := []byte(q)
	i := 0
	for i < len(b) {
		switch {
		case b[i] == '\'' || b[i] == '"' || b[i] == '`':
			quote := b[i]
			b[i] = ' '
			i++
			for i < len(b) {
				c := b[i]
				b[i] = ' '
				if c == quote {
					if i+1 < len(b) && b[i+1] == quote {
						b[i+1] = ' '
						i += 2
						continue
					}
					i++
					break
				}
				i++
			}
		case b[i] == '-' && i+1 < len(b) && b[i+1] == '-':
			for i < len(b) && b[i] != '\n' {
				b[i] = ' '
				i++
			}
		case b[i] == '/' && i+1 < len(b) && b[i+1] == '*':
			b[i], b[i+1] = ' ', ' '
			i += 2
			for i < len(b) {
				if b[i] == '*' && i+1 < len(b) && b[i+1] == '/' {
					b[i], b[i+1] = ' ', ' '
					i += 2
					break
				}
				b[i] = ' '
				i++
			}
		default:
			i++
		}
	}
	return string(b)
}

// insertTargetTable extracts the table identifier from "INSERT INTO <table>".
// It returns "" when the statement is not that simple shape (CTE inserts,
// INSERT without INTO), in which case the shim leaves the statement alone.
func insertTargetTable(q string) string {
	masked := maskSQL(q)
	i := skipSQLSpace(masked, 0)
	word, next := readSQLWord(masked, i)
	if !strings.EqualFold(word, "INSERT") {
		return ""
	}
	i = skipSQLSpace(masked, next)
	word, next = readSQLWord(masked, i)
	if !strings.EqualFold(word, "INTO") {
		return ""
	}
	i = skipSQLSpace(masked, next)
	if i >= len(q) {
		return ""
	}
	if q[i] == '"' || q[i] == '`' {
		quote := q[i]
		j := i + 1
		for j < len(q) {
			if q[j] == quote {
				return strings.ToLower(q[i+1 : j])
			}
			j++
		}
		return ""
	}
	j := i
	for j < len(q) && (isIdentChar(q[j]) || q[j] == '.') {
		j++
	}
	if j == i || q[j-1] == '.' {
		return ""
	}
	return strings.ToLower(q[i:j])
}

func skipSQLSpace(s string, i int) int {
	for i < len(s) && (s[i] == ' ' || s[i] == '\t' || s[i] == '\r' || s[i] == '\n') {
		i++
	}
	return i
}

func readSQLWord(s string, i int) (string, int) {
	j := i
	for j < len(s) && isIdentChar(s[j]) {
		j++
	}
	return s[i:j], j
}
