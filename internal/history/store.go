// Package history stores requests and responses in SQLite (pure Go, no cgo)
// under .mockpit/history.db. It is a log, not configuration: the config file
// stays the single source of truth.
package history

import (
	"database/sql"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"
	"unicode/utf8"

	_ "modernc.org/sqlite" // registers the "sqlite" driver
)

// Entry is one request and its response
type Entry struct {
	ID           int64       `json:"id"`
	Time         time.Time   `json:"time"`
	Method       string      `json:"method"`
	Path         string      `json:"path"`
	Query        string      `json:"query"`
	Status       int         `json:"status"`
	DurationMs   float64     `json:"durationMs"`
	Kind         string      `json:"kind"`
	Route        string      `json:"route"`
	Response     string      `json:"response"`
	RemoteIP     string      `json:"remoteIp"`
	ReqHeaders   http.Header `json:"requestHeaders,omitempty"`
	ReqBody      []byte      `json:"-"`
	ReqSize      int         `json:"requestSize"`
	ResHeaders   http.Header `json:"responseHeaders,omitempty"`
	ResBody      []byte      `json:"-"`
	ResSize      int         `json:"responseSize"`
	ReqBodyText  string      `json:"requestBody,omitempty"`
	ResBodyText  string      `json:"responseBody,omitempty"`
	ReqBase64    string      `json:"requestBodyBase64,omitempty"`
	ResBase64    string      `json:"responseBodyBase64,omitempty"`
	ReqTruncated bool        `json:"requestTruncated,omitempty"`
	ResTruncated bool        `json:"responseTruncated,omitempty"`
}

// Filter narrows List. Status takes 404 or a class such as 4xx.
type Filter struct {
	Method   string
	Status   string
	Path     string // substring
	Route    string
	Kind     string
	BeforeID int64
	Limit    int
}

// Store is the history database
type Store struct {
	db      *sql.DB
	keep    int
	mu      sync.Mutex
	inserts int
}

const schemaSQL = `
CREATE TABLE IF NOT EXISTS requests (
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  ts INTEGER NOT NULL,
  method TEXT NOT NULL,
  path TEXT NOT NULL,
  query TEXT NOT NULL DEFAULT '',
  status INTEGER NOT NULL,
  duration_ms REAL NOT NULL,
  kind TEXT NOT NULL DEFAULT '',
  route TEXT NOT NULL DEFAULT '',
  response TEXT NOT NULL DEFAULT '',
  remote_ip TEXT NOT NULL DEFAULT '',
  req_headers TEXT NOT NULL DEFAULT '{}',
  req_body BLOB,
  req_size INTEGER NOT NULL DEFAULT 0,
  res_headers TEXT NOT NULL DEFAULT '{}',
  res_body BLOB,
  res_size INTEGER NOT NULL DEFAULT 0
);
CREATE INDEX IF NOT EXISTS requests_route ON requests(route);
CREATE INDEX IF NOT EXISTS requests_status ON requests(status);`

// Open opens (or creates) the database. keep is how many entries to retain.
func Open(path string, keep int) (*Store, error) {
	db, err := sql.Open("sqlite", "file:"+path+"?_pragma=busy_timeout(5000)&_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schemaSQL); err != nil {
		db.Close()
		return nil, fmt.Errorf("history database %s: %w", path, err)
	}
	if keep <= 0 {
		keep = 5000
	}
	return &Store{db: db, keep: keep}, nil
}

// Close closes the database
func (s *Store) Close() error { return s.db.Close() }

// Add stores an entry and sets its ID
func (s *Store) Add(e *Entry) error {
	rh, _ := json.Marshal(e.ReqHeaders)
	sh, _ := json.Marshal(e.ResHeaders)
	res, err := s.db.Exec(`INSERT INTO requests (ts, method, path, query, status, duration_ms, kind, route, response, remote_ip, req_headers, req_body, req_size, res_headers, res_body, res_size)
		VALUES (?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		e.Time.UnixMilli(), e.Method, e.Path, e.Query, e.Status, e.DurationMs, e.Kind, e.Route, e.Response, e.RemoteIP,
		string(rh), e.ReqBody, e.ReqSize, string(sh), e.ResBody, e.ResSize)
	if err != nil {
		return err
	}
	e.ID, _ = res.LastInsertId()
	s.mu.Lock()
	s.inserts++
	prune := s.inserts%100 == 0
	s.mu.Unlock()
	if prune {
		_, err = s.db.Exec(`DELETE FROM requests WHERE id <= (SELECT id FROM requests ORDER BY id DESC LIMIT 1 OFFSET ?)`, s.keep)
	}
	return err
}

// List returns entries newest first, without bodies or headers
func (s *Store) List(f Filter) ([]Entry, error) {
	var where []string
	var args []any
	if f.Method != "" {
		where, args = append(where, "method = ?"), append(args, strings.ToUpper(f.Method))
	}
	if f.Status != "" {
		st := strings.ToLower(f.Status)
		if len(st) == 3 && strings.HasSuffix(st, "xx") && st[0] >= '1' && st[0] <= '5' {
			lo := int(st[0]-'0') * 100
			where, args = append(where, "status >= ? AND status < ?"), append(args, lo, lo+100)
		} else {
			where, args = append(where, "status = ?"), append(args, f.Status)
		}
	}
	if f.Path != "" {
		where, args = append(where, "(path || CASE WHEN query = '' THEN '' ELSE '?' || query END) LIKE ? ESCAPE '\\'"), append(args, "%"+likeEscape(f.Path)+"%")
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
	limit := f.Limit
	if limit <= 0 || limit > 500 {
		limit = 100
	}
	q += fmt.Sprintf(" ORDER BY id DESC LIMIT %d", limit)
	rows, err := s.db.Query(q, args...)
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

// ErrNotFound means no entry has the ID
var ErrNotFound = errors.New("no such history entry")

// Get returns one entry with headers and bodies
func (s *Store) Get(id int64) (*Entry, error) {
	var e Entry
	var ts int64
	var rh, sh string
	err := s.db.QueryRow(`SELECT id, ts, method, path, query, status, duration_ms, kind, route, response, remote_ip, req_headers, req_body, req_size, res_headers, res_body, res_size FROM requests WHERE id = ?`, id).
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
	e.ReqBodyText, e.ReqBase64 = bodyText(e.ReqBody)
	e.ResBodyText, e.ResBase64 = bodyText(e.ResBody)
	e.ReqTruncated, e.ResTruncated = len(e.ReqBody) < e.ReqSize, len(e.ResBody) < e.ResSize
	return &e, nil
}

// Clear deletes every entry
func (s *Store) Clear() error {
	_, err := s.db.Exec(`DELETE FROM requests`)
	return err
}

// bodyText returns a body as text, or as base64 when it isn't UTF-8
func bodyText(b []byte) (string, string) {
	if utf8.Valid(b) {
		return string(b), ""
	}
	return "", base64.StdEncoding.EncodeToString(b)
}

func likeEscape(s string) string {
	return strings.NewReplacer(`\`, `\\`, `%`, `\%`, `_`, `\_`).Replace(s)
}
