// Package console serves the admin console: the prebuilt web UI (embedded
// from dist/, so users never need Node) and its JSON API. Every API call needs
// the per-run token printed by `mockpit run`.
package console

//go:generate sh -c "cd web && npm ci && npm run build"

import (
	"crypto/rand"
	"crypto/subtle"
	"embed"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/fake"
	"github.com/MayR-Labs/mockpit-go/internal/history"
	"github.com/MayR-Labs/mockpit-go/internal/mock"
	"github.com/MayR-Labs/mockpit-go/internal/rules"
	"github.com/MayR-Labs/mockpit-go/internal/server"
	"github.com/MayR-Labs/mockpit-go/internal/utils"
)

//go:embed all:dist
var dist embed.FS

// TokenHeader carries the per-run token
const TokenHeader = "X-Mockpit-Token"

// NewToken returns a random token
func NewToken() string {
	b := make([]byte, 16)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// Console is the console handler
type Console struct {
	srv     *server.Server
	token   string
	version string
	static  http.Handler
	limit   *limiter
	// secretOnce guards creating the docs signing secret
	secretOnce sync.Mutex
}

// New returns the console for srv
func New(srv *server.Server, token, version string) *Console {
	sub, _ := fs.Sub(dist, "dist")
	return &Console{srv: srv, token: token, version: version, static: http.FileServer(http.FS(sub)), limit: &limiter{hits: map[string][]time.Time{}}}
}

// ServeHTTP serves the UI and, under /api/, the API
func (c *Console) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	cp := c.srv.Set().Server.ConsolePath()
	rest := strings.TrimPrefix(r.URL.Path, cp)
	if rest == "" {
		http.Redirect(w, r, cp+"/", http.StatusFound)
		return
	}
	if c.servePages(w, r, rest) {
		return
	}
	if !strings.HasPrefix(rest, "/api/") {
		if rest == "/" && c.passwordMode() {
			if _, ok := c.sessionUser(r); !ok {
				http.Redirect(w, r, cp+"/login", http.StatusFound)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		w.Header().Set("X-Frame-Options", "DENY")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; connect-src 'self'; img-src 'self' data:")
		r2 := r.Clone(r.Context())
		r2.URL.Path = rest
		c.static.ServeHTTP(w, r2)
		return
	}
	user, err := c.authorize(r)
	if err != nil {
		writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized", "message": err.Error()})
		return
	}
	c.api(w, r, strings.TrimPrefix(rest, "/api"), user)
}

// authorize checks the token and that the request comes from this machine's
// browser: a loopback Host (defeats DNS rebinding) and, when the browser sends
// one, a same-origin Origin
// In password mode a session cookie replaces the token and other machines
// may connect; it returns the signed-in user.
func (c *Console) authorize(r *http.Request) (string, error) {
	if !sameOrigin(r) {
		return "", errors.New("cross-origin requests are not allowed")
	}
	if c.passwordMode() {
		if u, ok := c.sessionUser(r); ok {
			return u, nil
		}
		return "", errors.New("sign in to the console")
	}
	if srv := c.srv.Set().Server; srv.Console != nil && srv.Console.Remote {
		return "", c.checkToken(r)
	}
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	host = strings.Trim(host, "[]")
	if host != "localhost" && !strings.HasSuffix(host, ".localhost") {
		if ip := net.ParseIP(host); ip == nil || !ip.IsLoopback() {
			return "", errors.New("the console API only answers on localhost")
		}
	}
	return "", c.checkToken(r)
}

func (c *Console) checkToken(r *http.Request) error {
	got := r.Header.Get(TokenHeader)
	if subtle.ConstantTimeCompare([]byte(got), []byte(c.token)) != 1 {
		return errors.New("missing or wrong console token: open the console link `mockpit run` printed")
	}
	return nil
}

func (c *Console) api(w http.ResponseWriter, r *http.Request, p, user string) {
	if c.srv.ReadOnly() && ((strings.HasPrefix(p, "/files/") && r.Method == http.MethodPut) || (p == "/data" && r.Method == http.MethodPut)) {
		fail(w, http.StatusForbidden, "read_only", "mockpit runs with --read-only: the config and data files can't be changed")
		return
	}
	switch {
	case p == "/access" || strings.HasPrefix(p, "/access/") || strings.HasPrefix(p, "/users"):
		c.access(w, r, p, user)
	case p == "/info" && r.Method == http.MethodGet:
		c.info(w, user)
	case strings.HasPrefix(p, "/files/"):
		i, err := strconv.Atoi(strings.TrimPrefix(p, "/files/"))
		if err != nil {
			fail(w, http.StatusNotFound, "not_found", "no such file")
			return
		}
		switch r.Method {
		case http.MethodGet:
			c.getFile(w, i)
		case http.MethodPut:
			c.putFile(w, r, i)
		default:
			fail(w, http.StatusMethodNotAllowed, "method_not_allowed", r.Method+" is not allowed")
		}
	case p == "/catalog" && r.Method == http.MethodGet:
		// what the editors offer: validation rules and fake data, with examples
		writeJSON(w, http.StatusOK, map[string]any{
			"rules": rules.Catalog, "ruleGroups": rules.Groups,
			"fake": fake.Catalog(), "fakeGroups": fake.KindGroups,
		})
	case p == "/try" && r.Method == http.MethodPost:
		c.try(w, r)
	case p == "/preview" && r.Method == http.MethodPost:
		var in struct {
			Template string `json:"template"`
		}
		if err := json.NewDecoder(io.LimitReader(r.Body, 64<<10)).Decode(&in); err != nil {
			fail(w, http.StatusBadRequest, "bad_request", "send {template}")
			return
		}
		out, err := mock.Preview(in.Template)
		if err != nil {
			fail(w, http.StatusUnprocessableEntity, "invalid_template", err.Error())
			return
		}
		writeJSON(w, http.StatusOK, map[string]string{"output": out})
	case p == "/data" && r.Method == http.MethodGet:
		c.listData(w)
	case p == "/data" && r.Method == http.MethodPut:
		c.putData(w, r)
	case p == "/history" && r.Method == http.MethodGet:
		c.listHistory(w, r)
	case p == "/history" && r.Method == http.MethodDelete:
		if c.srv.History == nil {
			fail(w, http.StatusNotFound, "history_off", "history is turned off")
			return
		}
		if err := c.srv.History.Clear(); err != nil {
			fail(w, http.StatusInternalServerError, "error", err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case strings.HasPrefix(p, "/history/") && r.Method == http.MethodGet:
		c.getHistory(w, strings.TrimPrefix(p, "/history/"))
	case p == "/resources/reset" && r.Method == http.MethodPost:
		var names []string
		if n := r.URL.Query().Get("name"); n != "" {
			names = strings.Split(n, ",")
		}
		writeJSON(w, http.StatusOK, map[string]int{"reset": c.srv.Engine().ResetResources(names...)})
	case p == "/reload" && r.Method == http.MethodPost:
		if err := c.srv.Reload(); err != nil {
			fail(w, http.StatusUnprocessableEntity, "invalid_config", err.Error())
			return
		}
		c.info(w, user)
	default:
		fail(w, http.StatusNotFound, "not_found", "no such API endpoint")
	}
}

type fileInfo struct {
	Index     int    `json:"index"`
	Path      string `json:"path"`
	Name      string `json:"name"`
	Format    string `json:"format"`
	Hash      string `json:"hash"`
	HasServer bool   `json:"hasServer"`
}

func (c *Console) info(w http.ResponseWriter, user string) {
	set, e := c.srv.Set(), c.srv.Engine()
	var files []fileInfo
	for i, d := range set.Docs {
		files = append(files, fileInfo{Index: i, Path: d.Path, Name: rel(set.Dir, d.Path), Format: d.Format, Hash: d.Hash, HasServer: d.File.Server != nil})
	}
	host, port := set.Server.Addr()
	writeJSON(w, http.StatusOK, map[string]any{
		"version":     c.version,
		"files":       files,
		"endpoints":   e.Routes(),
		"basePath":    strings.TrimRight(set.Server.BasePath, "/"),
		"consolePath": set.Server.ConsolePath(),
		"host":        host,
		"port":        port,
		"dataDir":     rel(set.Dir, set.DataDir()),
		"history":     c.srv.History != nil,
		"proxy":       set.Server.Proxy != nil,
		"readOnly":    c.srv.ReadOnly(),
		"auth":        map[bool]string{true: "password", false: "token"}[set.Server.PasswordAuth()],
		"user":        user,
		"docs":        map[string]string{"access": set.Server.DocsAccess(), "path": set.Server.DocsPath()},
	})
}

func rel(dir, p string) string {
	if r, err := filepath.Rel(dir, p); err == nil {
		return filepath.ToSlash(r)
	}
	return p
}

func (c *Console) doc(i int) (*config.Doc, bool) {
	set := c.srv.Set()
	if i < 0 || i >= len(set.Docs) {
		return nil, false
	}
	return set.Docs[i], true
}

func (c *Console) getFile(w http.ResponseWriter, i int) {
	d, ok := c.doc(i)
	if !ok {
		fail(w, http.StatusNotFound, "not_found", "no such file")
		return
	}
	// read from disk so the editor starts from what is really there
	cur, err := config.ReadDoc(d.Path)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, "invalid_config", err.Error())
		return
	}
	data, _ := config.Encode(cur.File, config.FormatJSON)
	writeJSON(w, http.StatusOK, map[string]any{"index": i, "path": d.Path, "format": cur.Format, "hash": cur.Hash, "doc": json.RawMessage(data)})
}

// putFile replaces a file's content. The edit must be based on the file as it
// is on disk (hash), must pass the schema, and the whole config must still
// load and compile; then it is written in the file's own format and the
// server reloads.
func (c *Console) putFile(w http.ResponseWriter, r *http.Request, i int) {
	d, ok := c.doc(i)
	if !ok {
		fail(w, http.StatusNotFound, "not_found", "no such file")
		return
	}
	var in struct {
		Hash string          `json:"hash"`
		Doc  json.RawMessage `json:"doc"`
	}
	if err := json.NewDecoder(io.LimitReader(r.Body, 16<<20)).Decode(&in); err != nil || len(in.Doc) == 0 {
		fail(w, http.StatusBadRequest, "bad_request", "send {hash, doc}")
		return
	}
	cur, err := config.ReadDoc(d.Path)
	if err == nil && cur.Hash != in.Hash {
		fail(w, http.StatusConflict, "conflict", "the file changed on disk since you opened it: reload and try again")
		return
	}
	f, err := config.DecodeJSON(in.Doc)
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, "invalid_config", err.Error())
		return
	}
	old, _ := os.ReadFile(d.Path)
	data, err := config.EncodeOver(f, d.Format, old)
	if err != nil {
		fail(w, http.StatusInternalServerError, "error", err.Error())
		return
	}
	abs, _ := filepath.Abs(d.Path)
	set, err := config.LoadWith(c.srv.Paths(), map[string][]byte{abs: data})
	if err == nil {
		_, err = mock.New(set)
	}
	if err != nil {
		fail(w, http.StatusUnprocessableEntity, "invalid_config", err.Error())
		return
	}
	if err := utils.WriteFileAtomic(d.Path, data, 0o644); err != nil {
		fail(w, http.StatusInternalServerError, "error", err.Error())
		return
	}
	if err := c.srv.Reload(); err != nil {
		fail(w, http.StatusUnprocessableEntity, "invalid_config", err.Error())
		return
	}
	c.srv.Logf("✏️  Saved %s from the console", rel(c.srv.Set().Dir, d.Path))
	writeJSON(w, http.StatusOK, map[string]any{"hash": config.Hash(data)})
}

func (c *Console) listHistory(w http.ResponseWriter, r *http.Request) {
	if c.srv.History == nil {
		writeJSON(w, http.StatusOK, []any{})
		return
	}
	q := r.URL.Query()
	before, _ := strconv.ParseInt(q.Get("before"), 10, 64)
	limit, _ := strconv.Atoi(q.Get("limit"))
	list, err := c.srv.History.List(history.Filter{Method: q.Get("method"), Status: q.Get("status"), Path: q.Get("path"), Route: q.Get("route"), Kind: q.Get("kind"), BeforeID: before, Limit: limit})
	if err != nil {
		fail(w, http.StatusInternalServerError, "error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, list)
}

func (c *Console) getHistory(w http.ResponseWriter, idStr string) {
	id, err := strconv.ParseInt(idStr, 10, 64)
	if err != nil || c.srv.History == nil {
		fail(w, http.StatusNotFound, "not_found", "no such entry")
		return
	}
	e, err := c.srv.History.Get(id)
	if errors.Is(err, history.ErrNotFound) {
		fail(w, http.StatusNotFound, "not_found", "no such entry")
		return
	}
	if err != nil {
		fail(w, http.StatusInternalServerError, "error", err.Error())
		return
	}
	writeJSON(w, http.StatusOK, e)
}

func fail(w http.ResponseWriter, status int, code, msg string) {
	writeJSON(w, status, map[string]string{"error": code, "message": msg})
}

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	enc := json.NewEncoder(w)
	enc.SetEscapeHTML(false)
	if err := enc.Encode(v); err != nil {
		fmt.Println(err)
	}
}
