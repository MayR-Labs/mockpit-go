// Package history is mockpit's database: the request/response log, console
// users and sessions, and a few settings. It is SQLite (pure Go, no cgo)
// under .mockpit/db.sqlite by default, or MySQL, PostgreSQL or MongoDB.
// The config file stays the single source of truth for the mock itself.
package history

import (
	"encoding/base64"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"time"
	"unicode/utf8"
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

// Store is the database
type Store interface {
	Add(e *Entry) error
	// List returns entries newest first, without bodies or headers
	List(f Filter) ([]Entry, error)
	// Get returns one entry with headers and bodies
	Get(id int64) (*Entry, error)
	Clear() error
	// Prune deletes entries older than before and reports how many
	Prune(before time.Time) (int64, error)

	CountUsers() (int, error)
	ListUsers() ([]User, error)
	GetUser(username string) (*User, error)
	CreateUser(username, hash string) error
	SetPassword(username, hash string) error
	DeleteUser(username string) error

	// Sessions are keyed by a hash of the cookie value
	CreateSession(key, username string, expires time.Time) error
	GetSession(key string) (username string, err error)
	DeleteSession(key string) error
	DeleteSessions(username string) error

	// Settings are small values the console changes at runtime
	Setting(key string) (string, error)
	SetSetting(key, value string) error

	Kind() string
	Close() error
}

// User is a console account
type User struct {
	Username string    `json:"username"`
	Hash     string    `json:"-"`
	Created  time.Time `json:"created"`
}

// ErrNotFound means no entry, user or session matched
var ErrNotFound = errors.New("not found")

// opener opens one kind of database from its URL
type opener func(url string, keep int) (Store, error)

var openers = map[string]opener{}

// Open opens (or creates) the database. dsn is a file path (SQLite) or a
// URL: sqlite:path, mysql://, postgres://, mongodb://. keep is how many
// entries to retain (0: 5000).
func Open(dsn string, keep int) (Store, error) {
	if keep <= 0 {
		keep = 5000
	}
	scheme := "sqlite"
	if i := strings.Index(dsn, "://"); i > 0 {
		scheme = strings.ToLower(dsn[:i])
	} else if strings.HasPrefix(dsn, "sqlite:") {
		dsn = strings.TrimPrefix(dsn, "sqlite:")
	}
	switch scheme {
	case "postgresql":
		scheme = "postgres"
	case "mongodb+srv":
		scheme = "mongodb"
	case "sqlite", "file":
		dsn = strings.TrimPrefix(strings.TrimPrefix(dsn, "sqlite://"), "file://")
		scheme = "sqlite"
	}
	open, ok := openers[scheme]
	if !ok {
		if scheme == "mongodb" {
			return nil, errors.New("this mockpit build has no MongoDB support: use a mockpit-full release, or build with -tags mongo")
		}
		return nil, fmt.Errorf("unsupported database %q (use a SQLite path, mysql://, postgres:// or mongodb://)", scheme)
	}
	return open(dsn, keep)
}

// Redact hides the password in a database URL for logs
func Redact(dsn string) string {
	at := strings.LastIndex(dsn, "@")
	i := strings.Index(dsn, "://")
	if at < 0 || i < 0 {
		return dsn
	}
	creds := dsn[i+3 : at]
	if u, _, ok := strings.Cut(creds, ":"); ok {
		return dsn[:i+3] + u + ":***" + dsn[at:]
	}
	return dsn
}

// bodyText returns a body as text, or as base64 when it isn't UTF-8
func bodyText(b []byte) (string, string) {
	if utf8.Valid(b) {
		return string(b), ""
	}
	return "", base64.StdEncoding.EncodeToString(b)
}

// likeEscape escapes LIKE wildcards with ! (portable across databases)
func likeEscape(s string) string {
	return strings.NewReplacer(`!`, `!!`, `%`, `!%`, `_`, `!_`).Replace(s)
}

// statusRange reads 404 (exact) or a class such as 4xx
func statusRange(st string) (lo, hi int, exact, ok bool) {
	st = strings.ToLower(st)
	if st == "" {
		return 0, 0, false, false
	}
	if len(st) == 3 && strings.HasSuffix(st, "xx") && st[0] >= '1' && st[0] <= '5' {
		lo = int(st[0]-'0') * 100
		return lo, lo + 100, false, true
	}
	n := 0
	if _, err := fmt.Sscanf(st, "%d", &n); err != nil {
		return 0, 0, false, false
	}
	return n, n, true, true
}

func (f Filter) limit() int {
	if f.Limit <= 0 || f.Limit > 500 {
		return 100
	}
	return f.Limit
}

// fill sets the text forms of the bodies after a Get
func (e *Entry) fill() {
	e.ReqBodyText, e.ReqBase64 = bodyText(e.ReqBody)
	e.ResBodyText, e.ResBase64 = bodyText(e.ResBody)
	e.ReqTruncated, e.ResTruncated = len(e.ReqBody) < e.ReqSize, len(e.ResBody) < e.ResSize
}
