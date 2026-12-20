package history

import (
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/go-sql-driver/mysql"
	_ "github.com/jackc/pgx/v5/stdlib" // registers the "pgx" driver
	_ "modernc.org/sqlite"             // registers the "sqlite" driver
)

func init() {
	openers["sqlite"] = func(dsn string, keep int) (Store, error) {
		db, err := sql.Open("sqlite", "file:"+dsn+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)")
		if err != nil {
			return nil, err
		}
		db.SetMaxOpenConns(1)
		return newSQL(db, sqliteDialect, keep, dsn)
	}
	openers["mysql"] = func(dsn string, keep int) (Store, error) {
		u, err := url.Parse(dsn)
		if err != nil {
			return nil, err
		}
		cfg := mysql.NewConfig()
		cfg.User = u.User.Username()
		cfg.Passwd, _ = u.User.Password()
		cfg.Net, cfg.Addr = "tcp", u.Host
		if u.Port() == "" {
			cfg.Addr += ":3306"
		}
		cfg.DBName = strings.TrimPrefix(u.Path, "/")
		cfg.Params = map[string]string{}
		for k, v := range u.Query() {
			cfg.Params[k] = v[0]
		}
		db, err := sql.Open("mysql", cfg.FormatDSN())
		if err != nil {
			return nil, err
		}
		return newSQL(db, mysqlDialect, keep, Redact(dsn))
	}
	openers["postgres"] = func(dsn string, keep int) (Store, error) {
		db, err := sql.Open("pgx", dsn)
		if err != nil {
			return nil, err
		}
		return newSQL(db, postgresDialect, keep, Redact(dsn))
	}
}

type dialect struct {
	name     string
	schema   []string
	dollar   bool   // $1 placeholders
	like     string // LIKE or ILIKE (case-insensitive)
	concat   func(parts ...string) string
	returnID bool // INSERT … RETURNING id
}

func pipes(parts ...string) string { return strings.Join(parts, " || ") }

var authSchema = func(text, key string) []string {
	return []string{
		`CREATE TABLE IF NOT EXISTS users (username ` + key + ` PRIMARY KEY, password_hash ` + text + ` NOT NULL, created_at BIGINT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS sessions (token_hash ` + key + ` PRIMARY KEY, username ` + key + ` NOT NULL, expires BIGINT NOT NULL)`,
		`CREATE TABLE IF NOT EXISTS settings (k ` + key + ` PRIMARY KEY, v ` + text + ` NOT NULL)`,
	}
}

var sqliteDialect = dialect{
	name: "sqlite", like: "LIKE", concat: pipes,
	schema: append([]string{`CREATE TABLE IF NOT EXISTS requests (
  id INTEGER PRIMARY KEY AUTOINCREMENT, ts INTEGER NOT NULL, method TEXT NOT NULL, path TEXT NOT NULL,
  query TEXT NOT NULL DEFAULT '', status INTEGER NOT NULL, duration_ms REAL NOT NULL, kind TEXT NOT NULL DEFAULT '',
  route TEXT NOT NULL DEFAULT '', response TEXT NOT NULL DEFAULT '', remote_ip TEXT NOT NULL DEFAULT '',
  req_headers TEXT NOT NULL DEFAULT '{}', req_body BLOB, req_size INTEGER NOT NULL DEFAULT 0,
  res_headers TEXT NOT NULL DEFAULT '{}', res_body BLOB, res_size INTEGER NOT NULL DEFAULT 0)`,
		`CREATE INDEX IF NOT EXISTS requests_route ON requests(route)`,
		`CREATE INDEX IF NOT EXISTS requests_status ON requests(status)`,
		`CREATE INDEX IF NOT EXISTS requests_ts ON requests(ts)`,
	}, authSchema("TEXT", "TEXT")...),
}

var mysqlDialect = dialect{
	name: "mysql", like: "LIKE",
	concat: func(parts ...string) string { return "CONCAT(" + strings.Join(parts, ", ") + ")" },
	schema: append([]string{`CREATE TABLE IF NOT EXISTS requests (
  id BIGINT AUTO_INCREMENT PRIMARY KEY, ts BIGINT NOT NULL, method VARCHAR(16) NOT NULL, path TEXT NOT NULL,
  query TEXT NOT NULL, status INT NOT NULL, duration_ms DOUBLE NOT NULL, kind VARCHAR(32) NOT NULL DEFAULT '',
  route VARCHAR(255) NOT NULL DEFAULT '', response VARCHAR(255) NOT NULL DEFAULT '', remote_ip VARCHAR(64) NOT NULL DEFAULT '',
  req_headers MEDIUMTEXT NOT NULL, req_body LONGBLOB, req_size INT NOT NULL DEFAULT 0,
  res_headers MEDIUMTEXT NOT NULL, res_body LONGBLOB, res_size INT NOT NULL DEFAULT 0,
  INDEX requests_route (route), INDEX requests_status (status), INDEX requests_ts (ts)) CHARACTER SET utf8mb4`,
	}, authSchema("TEXT", "VARCHAR(191)")...),
}

var postgresDialect = dialect{
	name: "postgres", like: "ILIKE", concat: pipes, dollar: true, returnID: true,
	schema: append([]string{`CREATE TABLE IF NOT EXISTS requests (
  id BIGSERIAL PRIMARY KEY, ts BIGINT NOT NULL, method TEXT NOT NULL, path TEXT NOT NULL,
  query TEXT NOT NULL DEFAULT '', status INTEGER NOT NULL, duration_ms DOUBLE PRECISION NOT NULL, kind TEXT NOT NULL DEFAULT '',
  route TEXT NOT NULL DEFAULT '', response TEXT NOT NULL DEFAULT '', remote_ip TEXT NOT NULL DEFAULT '',
  req_headers TEXT NOT NULL DEFAULT '{}', req_body BYTEA, req_size INTEGER NOT NULL DEFAULT 0,
  res_headers TEXT NOT NULL DEFAULT '{}', res_body BYTEA, res_size INTEGER NOT NULL DEFAULT 0)`,
		`CREATE INDEX IF NOT EXISTS requests_route ON requests(route)`,
		`CREATE INDEX IF NOT EXISTS requests_status ON requests(status)`,
		`CREATE INDEX IF NOT EXISTS requests_ts ON requests(ts)`,
	}, authSchema("TEXT", "TEXT")...),
}

type sqlStore struct {
	db      *sql.DB
	d       dialect
	keep    int
	mu      sync.Mutex
	inserts int
}

func newSQL(db *sql.DB, d dialect, keep int, label string) (*sqlStore, error) {
	for _, q := range d.schema {
		if _, err := db.Exec(q); err != nil {
			db.Close()
			return nil, fmt.Errorf("database %s: %w", label, err)
		}
	}
	return &sqlStore{db: db, d: d, keep: keep}, nil
}

// q rewrites ? placeholders for the dialect (skipping quoted text)
func (s *sqlStore) q(query string) string {
	if !s.d.dollar {
		return query
	}
	var b strings.Builder
	n, quoted := 0, false
	for _, c := range query {
		switch {
		case c == '\'':
			quoted = !quoted
		case c == '?' && !quoted:
			n++
			fmt.Fprintf(&b, "$%d", n)
			continue
		}
		b.WriteRune(c)
	}
	return b.String()
}

func (s *sqlStore) exec(query string, args ...any) (sql.Result, error) {
	return s.db.Exec(s.q(query), args...)
}

func (s *sqlStore) Kind() string                    { return s.d.name }
func (s *sqlStore) Close() error                    { return s.db.Close() }
func (s *sqlStore) Clear() error                    { _, err := s.exec(`DELETE FROM requests`); return err }
func (s *sqlStore) row(q string, a ...any) *sql.Row { return s.db.QueryRow(s.q(q), a...) }

func (s *sqlStore) Add(e *Entry) error {
	rh, _ := json.Marshal(e.ReqHeaders)
	sh, _ := json.Marshal(e.ResHeaders)
	q := `INSERT INTO requests (ts, method, path, query, status, duration_ms, kind, route, response, remote_ip, req_headers, req_body, req_size, res_headers, res_body, res_size)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`
	args := []any{e.Time.UnixMilli(), e.Method, e.Path, e.Query, e.Status, e.DurationMs, e.Kind, e.Route, e.Response, e.RemoteIP,
		string(rh), e.ReqBody, e.ReqSize, string(sh), e.ResBody, e.ResSize}
	if s.d.returnID {
		if err := s.row(q+" RETURNING id", args...).Scan(&e.ID); err != nil {
			return err
		}
	} else {
		res, err := s.exec(q, args...)
		if err != nil {
			return err
		}
		e.ID, _ = res.LastInsertId()
	}
	s.mu.Lock()
	s.inserts++
	trim := s.inserts%100 == 0
	s.mu.Unlock()
	if !trim {
		return nil
	}
	var cut int64
	err := s.row(fmt.Sprintf(`SELECT id FROM requests ORDER BY id DESC LIMIT 1 OFFSET %d`, s.keep)).Scan(&cut)
	if errors.Is(err, sql.ErrNoRows) {
		return nil
	}
	if err == nil {
		_, err = s.exec(`DELETE FROM requests WHERE id <= ?`, cut)
	}
	return err
}

func (s *sqlStore) Prune(before time.Time) (int64, error) {
	var lo, hi sql.NullInt64
	if err := s.row(`SELECT MIN(id), MAX(id) FROM requests WHERE ts < ?`, before.UnixMilli()).Scan(&lo, &hi); err != nil || !hi.Valid {
		return 0, err
	}
	var total int64
	for start := lo.Int64; start <= hi.Int64; start += 5000 { // batches keep locks short
		res, err := s.exec(`DELETE FROM requests WHERE id >= ? AND id < ? AND id <= ? AND ts < ?`, start, start+5000, hi.Int64, before.UnixMilli())
		if err != nil {
			return total, err
		}
		n, _ := res.RowsAffected()
		total += n
	}
	return total, nil
}

func (s *sqlStore) List(f Filter) ([]Entry, error) {
	var where []string
	var args []any
	if f.Method != "" {
		where, args = append(where, "method = ?"), append(args, strings.ToUpper(f.Method))
	}
	if lo, hi, exact, ok := statusRange(f.Status); ok {
		if exact {
			where, args = append(where, "status = ?"), append(args, lo)
		} else {
			where, args = append(where, "status >= ? AND status < ?"), append(args, lo, hi)
		}
	}
	if f.Path != "" {
		full := s.d.concat("path", "CASE WHEN query = '' THEN '' ELSE "+s.d.concat("'?'", "query")+" END")
		where, args = append(where, full+" "+s.d.like+" ? ESCAPE '!'"), append(args, "%"+likeEscape(f.Path)+"%")
	}
	if f.Route != "" {
		where, args = append(where, "route = ?"), append(args, f.Route)
	}
	if f.Kind != "" {
		where, args = append(where, "kind = ?"), append(args, f.Kind)
	}
	if f.BeforeID > 0 {
		where, args = append(where, "id < ?"), append(args, f.BeforeID)
	}
	q := `SELECT id, ts, method, path, query, status, duration_ms, kind, route, response, remote_ip, req_size, res_size FROM requests`
	if len(where) > 0 {
		q += " WHERE " + strings.Join(where, " AND ")
	}
	q += fmt.Sprintf(" ORDER BY id DESC LIMIT %d", f.limit())
	rows, err := s.db.Query(s.q(q), args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []Entry{}
	for rows.Next() {
		var e Entry
		var ts int64
		if err := rows.Scan(&e.ID, &ts, &e.Method, &e.Path, &e.Query, &e.Status, &e.DurationMs, &e.Kind, &e.Route, &e.Response, &e.RemoteIP, &e.ReqSize, &e.ResSize); err != nil {
			return nil, err
		}
		e.Time = time.UnixMilli(ts)
		out = append(out, e)
	}
	return out, rows.Err()
}

func (s *sqlStore) Get(id int64) (*Entry, error) {
	var e Entry
	var ts int64
	var rh, sh string
	err := s.row(`SELECT id, ts, method, path, query, status, duration_ms, kind, route, response, remote_ip, req_headers, req_body, req_size, res_headers, res_body, res_size FROM requests WHERE id = ?`, id).
		Scan(&e.ID, &ts, &e.Method, &e.Path, &e.Query, &e.Status, &e.DurationMs, &e.Kind, &e.Route, &e.Response, &e.RemoteIP, &rh, &e.ReqBody, &e.ReqSize, &sh, &e.ResBody, &e.ResSize)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	if err != nil {
		return nil, err
	}
	e.Time = time.UnixMilli(ts)
	_ = json.Unmarshal([]byte(rh), &e.ReqHeaders)
	_ = json.Unmarshal([]byte(sh), &e.ResHeaders)
	e.fill()
	return &e, nil
}

func (s *sqlStore) CountUsers() (int, error) {
	var n int
	err := s.row(`SELECT COUNT(*) FROM users`).Scan(&n)
	return n, err
}

func (s *sqlStore) ListUsers() ([]User, error) {
	rows, err := s.db.Query(`SELECT username, created_at FROM users ORDER BY username`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []User{}
	for rows.Next() {
		var u User
		var ts int64
		if err := rows.Scan(&u.Username, &ts); err != nil {
			return nil, err
		}
		u.Created = time.UnixMilli(ts)
		out = append(out, u)
	}
	return out, rows.Err()
}

func (s *sqlStore) GetUser(name string) (*User, error) {
	u := &User{}
	var ts int64
	err := s.row(`SELECT username, password_hash, created_at FROM users WHERE username = ?`, name).Scan(&u.Username, &u.Hash, &ts)
	if errors.Is(err, sql.ErrNoRows) {
		return nil, ErrNotFound
	}
	u.Created = time.UnixMilli(ts)
	return u, err
}

func (s *sqlStore) CreateUser(name, hash string) error {
	_, err := s.exec(`INSERT INTO users (username, password_hash, created_at) VALUES (?, ?, ?)`, name, hash, time.Now().UnixMilli())
	return err
}

func (s *sqlStore) SetPassword(name, hash string) error {
	return affected(s.exec(`UPDATE users SET password_hash = ? WHERE username = ?`, hash, name))
}

func (s *sqlStore) DeleteUser(name string) error {
	if err := affected(s.exec(`DELETE FROM users WHERE username = ?`, name)); err != nil {
		return err
	}
	return s.DeleteSessions(name)
}

func (s *sqlStore) CreateSession(key, name string, expires time.Time) error {
	_, _ = s.exec(`DELETE FROM sessions WHERE expires < ?`, time.Now().UnixMilli())
	_, err := s.exec(`INSERT INTO sessions (token_hash, username, expires) VALUES (?, ?, ?)`, key, name, expires.UnixMilli())
	return err
}

func (s *sqlStore) GetSession(key string) (string, error) {
	var name string
	err := s.row(`SELECT username FROM sessions WHERE token_hash = ? AND expires > ?`, key, time.Now().UnixMilli()).Scan(&name)
	if errors.Is(err, sql.ErrNoRows) {
		return "", ErrNotFound
	}
	return name, err
}

func (s *sqlStore) DeleteSession(key string) error {
	_, err := s.exec(`DELETE FROM sessions WHERE token_hash = ?`, key)
	return err
}

func (s *sqlStore) DeleteSessions(name string) error {
	_, err := s.exec(`DELETE FROM sessions WHERE username = ?`, name)
	return err
}

func (s *sqlStore) Setting(key string) (string, error) {
	var v string
	err := s.row(`SELECT v FROM settings WHERE k = ?`, key).Scan(&v)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	return v, err
}

func (s *sqlStore) SetSetting(key, value string) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(s.q(`DELETE FROM settings WHERE k = ?`), key); err != nil {
		return err
	}
	if _, err := tx.Exec(s.q(`INSERT INTO settings (k, v) VALUES (?, ?)`), key, value); err != nil {
		return err
	}
	return tx.Commit()
}

func affected(res sql.Result, err error) error {
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return ErrNotFound
	}
	return nil
}
