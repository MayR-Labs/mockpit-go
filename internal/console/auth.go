package console

import (
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"html/template"
	"io"
	"net"
	"net/http"
	"net/url"
	"os"
	"regexp"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/history"
	"github.com/MayR-Labs/mockpit-go/internal/utils"
)

const (
	sessionCookie = "mockpit_session"
	sessionTTL    = 7 * 24 * time.Hour
	minPassword   = 8
)

var validUsername = regexp.MustCompile(`^[A-Za-z0-9._@-]{2,64}$`)

// HashPassword hashes a console password
func HashPassword(pw string) (string, error) {
	if len(pw) < minPassword {
		return "", errors.New("the password needs at least 8 characters")
	}
	if len(pw) > 72 {
		return "", errors.New("the password can't be longer than 72 bytes")
	}
	b, err := bcrypt.GenerateFromPassword([]byte(pw), bcrypt.DefaultCost)
	return string(b), err
}

// CheckUsername reports why a username is refused
func CheckUsername(name string) error {
	if !validUsername.MatchString(name) {
		return errors.New("usernames are 2-64 letters, digits, . _ @ or -")
	}
	return nil
}

func sha(s string) string { h := sha256.Sum256([]byte(s)); return hex.EncodeToString(h[:]) }

func (c *Console) passwordMode() bool { return c.srv.Set().Server.PasswordAuth() }

func (c *Console) store() (history.Store, error) {
	if c.srv.History == nil {
		return nil, errors.New("no database is open: restart mockpit after turning on password auth")
	}
	return c.srv.History, nil
}

// sessionUser returns the signed-in user from the session cookie
func (c *Console) sessionUser(r *http.Request) (string, bool) {
	ck, err := r.Cookie(sessionCookie)
	if err != nil || ck.Value == "" || c.srv.History == nil {
		return "", false
	}
	u, err := c.srv.History.GetSession(sha(ck.Value))
	return u, err == nil
}

func (c *Console) startSession(w http.ResponseWriter, r *http.Request, user string) error {
	st, err := c.store()
	if err != nil {
		return err
	}
	tok := NewToken() + NewToken()
	if err := st.CreateSession(sha(tok), user, time.Now().Add(sessionTTL)); err != nil {
		return err
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: tok, Path: "/", HttpOnly: true, Secure: r.TLS != nil,
		SameSite: http.SameSiteLaxMode, MaxAge: int(sessionTTL.Seconds())})
	return nil
}

// limiter slows password guessing: 10 failures per address per 15 minutes
type limiter struct {
	mu   sync.Mutex
	hits map[string][]time.Time
}

func (l *limiter) blocked(ip string) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	cut := time.Now().Add(-15 * time.Minute)
	keep := l.hits[ip][:0]
	for _, t := range l.hits[ip] {
		if t.After(cut) {
			keep = append(keep, t)
		}
	}
	l.hits[ip] = keep
	return len(keep) >= 10
}

func (l *limiter) fail(ip string) {
	l.mu.Lock()
	l.hits[ip] = append(l.hits[ip], time.Now())
	l.mu.Unlock()
}

func clientIP(r *http.Request) string {
	h, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return h
}

func sameOrigin(r *http.Request) bool {
	o := r.Header.Get("Origin")
	if o == "" {
		return true
	}
	u, err := url.Parse(o)
	return err == nil && u.Host == r.Host
}

var pageTmpl = template.Must(template.New("page").Parse(`<!doctype html><html><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1">
<title>{{.Title}} · mockpit</title><style>
body{font:15px/1.5 system-ui,sans-serif;background:#0f1115;color:#e6e6e6;display:grid;place-items:center;min-height:100vh;margin:0}
form{background:#171a21;border:1px solid #2a2f3a;border-radius:12px;padding:28px;width:min(360px,90vw)}
h1{font-size:20px;margin:0 0 6px}p{color:#9aa3b2;margin:0 0 18px;font-size:14px}
label{display:block;font-size:13px;color:#9aa3b2;margin:12px 0 4px}
input{width:100%;box-sizing:border-box;padding:9px 11px;border-radius:8px;border:1px solid #2a2f3a;background:#0f1115;color:inherit;font:inherit}
button{margin-top:18px;width:100%;padding:10px;border:0;border-radius:8px;background:#6d5dfc;color:#fff;font:600 15px system-ui;cursor:pointer}
.err{background:#3a1d24;color:#ff9aa8;padding:8px 10px;border-radius:8px;font-size:13px;margin-bottom:8px}
</style></head><body><form method="post">
<h1>{{.Title}}</h1><p>{{.Intro}}</p>{{if .Error}}<div class="err">{{.Error}}</div>{{end}}
{{if .Setup}}<input type="hidden" name="token" id="token">{{end}}
<label>Username</label><input name="username" autocomplete="username" required autofocus value="{{.Username}}">
<label>Password</label><input name="password" type="password" autocomplete="{{if .Setup}}new-password{{else}}current-password{{end}}" required>
{{if .Setup}}<label>Confirm password</label><input name="confirm" type="password" autocomplete="new-password" required>{{end}}
<button>{{.Button}}</button></form>
{{if .Setup}}<script>const m=location.hash.match(/token=([^&]+)/);if(m)document.getElementById('token').value=decodeURIComponent(m[1]);else{const t=sessionStorage.getItem('mockpit-token');if(t)document.getElementById('token').value=t}</script>{{end}}
</body></html>`))

type page struct {
	Title, Intro, Error, Username, Button string
	Setup                                 bool
}

func renderPage(w http.ResponseWriter, status int, p page) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; form-action 'self'")
	w.WriteHeader(status)
	_ = pageTmpl.Execute(w, p)
}

// servePages handles /login, /setup and /logout; it reports whether it did
func (c *Console) servePages(w http.ResponseWriter, r *http.Request, rest string) bool {
	cp := c.srv.Set().Server.ConsolePath()
	switch rest {
	case "/login", "/setup", "/logout":
	default:
		return false
	}
	if !c.passwordMode() {
		http.Redirect(w, r, cp+"/", http.StatusFound)
		return true
	}
	st, err := c.store()
	if err != nil {
		http.Error(w, err.Error(), http.StatusServiceUnavailable)
		return true
	}
	if r.Method == http.MethodPost && !sameOrigin(r) {
		http.Error(w, "cross-origin requests are not allowed", http.StatusForbidden)
		return true
	}
	users, err := st.CountUsers()
	if err != nil {
		http.Error(w, err.Error(), http.StatusInternalServerError)
		return true
	}
	ip := clientIP(r)
	switch rest {
	case "/logout":
		if ck, err := r.Cookie(sessionCookie); err == nil {
			_ = st.DeleteSession(sha(ck.Value))
		}
		http.SetCookie(w, &http.Cookie{Name: sessionCookie, Path: "/", MaxAge: -1})
		http.Redirect(w, r, cp+"/login", http.StatusSeeOther)
	case "/setup":
		if users > 0 {
			http.Redirect(w, r, cp+"/login", http.StatusFound)
			return true
		}
		p := page{Title: "Create the first account", Intro: "This mockpit now uses team accounts. Create the first one; you can add teammates from the console.", Button: "Create account", Setup: true}
		if r.Method != http.MethodPost {
			renderPage(w, http.StatusOK, p)
			return true
		}
		p.Username = r.PostFormValue("username")
		switch {
		case c.limit.blocked(ip):
			p.Error = "Too many attempts. Wait 15 minutes."
		case subtle.ConstantTimeCompare([]byte(r.PostFormValue("token")), []byte(c.token)) != 1:
			c.limit.fail(ip)
			p.Error = "Open this page from the setup link mockpit printed in its terminal (it carries the console token)."
		case CheckUsername(p.Username) != nil:
			p.Error = CheckUsername(p.Username).Error()
		case r.PostFormValue("password") != r.PostFormValue("confirm"):
			p.Error = "The passwords don't match."
		}
		if p.Error == "" {
			hash, err := HashPassword(r.PostFormValue("password"))
			if err == nil {
				err = st.CreateUser(p.Username, hash)
			}
			if err == nil {
				err = c.startSession(w, r, p.Username)
			}
			if err == nil {
				c.srv.Logf("👤 Created console user %s", p.Username)
				http.Redirect(w, r, cp+"/", http.StatusSeeOther)
				return true
			}
			p.Error = err.Error()
		}
		renderPage(w, http.StatusUnprocessableEntity, p)
	case "/login":
		if users == 0 {
			http.Redirect(w, r, cp+"/setup", http.StatusFound)
			return true
		}
		p := page{Title: "Sign in", Intro: "Sign in to the mockpit console.", Button: "Sign in"}
		if r.Method != http.MethodPost {
			renderPage(w, http.StatusOK, p)
			return true
		}
		p.Username = r.PostFormValue("username")
		if c.limit.blocked(ip) {
			p.Error = "Too many attempts. Wait 15 minutes."
			renderPage(w, http.StatusTooManyRequests, p)
			return true
		}
		u, err := st.GetUser(p.Username)
		if err != nil || bcrypt.CompareHashAndPassword([]byte(u.Hash), []byte(r.PostFormValue("password"))) != nil {
			c.limit.fail(ip)
			p.Error = "Wrong username or password."
			renderPage(w, http.StatusUnauthorized, p)
			return true
		}
		if err := c.startSession(w, r, u.Username); err != nil {
			p.Error = err.Error()
			renderPage(w, http.StatusInternalServerError, p)
			return true
		}
		http.Redirect(w, r, cp+"/", http.StatusSeeOther)
	}
	return true
}

// access is the console's Access page API: auth mode, users and docs
func (c *Console) access(w http.ResponseWriter, r *http.Request, p, user string) {
	srv := c.srv.Set().Server
	writes := r.Method != http.MethodGet
	var in struct {
		Mode     string  `json:"mode"`
		Username string  `json:"username"`
		Password string  `json:"password"`
		Access   string  `json:"access"`
		DocsPass *string `json:"docsPassword"`
	}
	if writes && r.Method != http.MethodDelete {
		if err := json.NewDecoder(io.LimitReader(r.Body, 1<<16)).Decode(&in); err != nil {
			fail(w, http.StatusBadRequest, "bad_request", "send a JSON body")
			return
		}
	}
	// read-only keeps the config as it is; accounts and the docs password
	// live in the database and stay manageable
	if c.srv.ReadOnly() && (p == "/access/mode" || (p == "/access/docs" && in.Access != "")) {
		fail(w, http.StatusForbidden, "read_only", "mockpit runs with --read-only: change server settings in the config file")
		return
	}
	switch {
	case p == "/access" && r.Method == http.MethodGet:
		out := map[string]any{"mode": "token", "user": user, "readOnly": c.srv.ReadOnly(), "database": c.srv.History != nil,
			"docs": map[string]any{"access": srv.DocsAccess(), "path": srv.DocsPath()}}
		if srv.PasswordAuth() {
			out["mode"] = "password"
		}
		if st, err := c.store(); err == nil {
			out["users"], _ = st.ListUsers()
			pw, _ := st.Setting(docsPasswordKey)
			out["docs"].(map[string]any)["password"] = pw
		}
		writeJSON(w, http.StatusOK, out)
	case p == "/access/mode" && r.Method == http.MethodPut:
		if in.Mode != "token" && in.Mode != "password" {
			fail(w, http.StatusBadRequest, "bad_request", "mode is token or password")
			return
		}
		err := c.editServer(func(s *config.Server) {
			if s.Console == nil {
				s.Console = &config.Console{}
			}
			s.Console.Auth = in.Mode
			if in.Mode == "token" {
				s.Console.Auth = ""
			}
		})
		if err != nil {
			fail(w, http.StatusUnprocessableEntity, "invalid_config", err.Error())
			return
		}
		next := c.srv.Set().Server.ConsolePath() + "/"
		if in.Mode == "password" {
			next = c.srv.Set().Server.ConsolePath() + "/setup"
		}
		writeJSON(w, http.StatusOK, map[string]string{"next": next})
	case p == "/access/docs" && r.Method == http.MethodPut:
		if in.Access != "" {
			switch in.Access {
			case "public", "team", "password", "off":
			default:
				fail(w, http.StatusBadRequest, "bad_request", "access is public, team, password or off")
				return
			}
			if err := c.editServer(func(s *config.Server) {
				if s.Docs == nil {
					s.Docs = &config.Docs{}
				}
				s.Docs.Access = in.Access
				if in.Access == "public" {
					s.Docs.Access = ""
				}
			}); err != nil {
				fail(w, http.StatusUnprocessableEntity, "invalid_config", err.Error())
				return
			}
		}
		if in.DocsPass != nil {
			st, err := c.store()
			if err == nil {
				err = st.SetSetting(docsPasswordKey, *in.DocsPass)
			}
			if err != nil {
				fail(w, http.StatusInternalServerError, "error", err.Error())
				return
			}
			c.srv.Logf("🔑 Docs password changed from the console")
		}
		w.WriteHeader(http.StatusNoContent)
	case strings.HasPrefix(p, "/users"):
		c.users(w, r, strings.TrimPrefix(p, "/users"), user, in.Username, in.Password)
	default:
		fail(w, http.StatusNotFound, "not_found", "no such API endpoint")
	}
}

func (c *Console) users(w http.ResponseWriter, r *http.Request, name, me, username, password string) {
	st, err := c.store()
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "no_database", err.Error())
		return
	}
	name = strings.TrimPrefix(name, "/")
	name, sub, _ := strings.Cut(name, "/")
	switch {
	case name == "" && r.Method == http.MethodPost:
		if err := CheckUsername(username); err != nil {
			fail(w, http.StatusUnprocessableEntity, "invalid", err.Error())
			return
		}
		hash, err := HashPassword(password)
		if err == nil {
			err = st.CreateUser(username, hash)
		}
		if err != nil {
			fail(w, http.StatusUnprocessableEntity, "invalid", err.Error())
			return
		}
		c.srv.Logf("👤 %s added console user %s", or(me, "token holder"), username)
		w.WriteHeader(http.StatusNoContent)
	case name != "" && sub == "password" && r.Method == http.MethodPut:
		hash, err := HashPassword(password)
		if err == nil {
			err = st.SetPassword(name, hash)
		}
		if err == nil && name != me {
			err = st.DeleteSessions(name)
		}
		if err != nil {
			fail(w, http.StatusUnprocessableEntity, "invalid", err.Error())
			return
		}
		w.WriteHeader(http.StatusNoContent)
	case name != "" && sub == "" && r.Method == http.MethodDelete:
		if n, _ := st.CountUsers(); n <= 1 && c.passwordMode() {
			fail(w, http.StatusConflict, "last_user", "keep at least one account while password auth is on")
			return
		}
		if err := st.DeleteUser(name); err != nil {
			fail(w, http.StatusNotFound, "not_found", err.Error())
			return
		}
		c.srv.Logf("👤 %s removed console user %s", or(me, "token holder"), name)
		w.WriteHeader(http.StatusNoContent)
	default:
		fail(w, http.StatusNotFound, "not_found", "no such API endpoint")
	}
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// editServer changes the server block of the file that has one (else the
// first file), keeping the file's format and comments, and reloads
func (c *Console) editServer(edit func(*config.Server)) error {
	set := c.srv.Set()
	d := set.Docs[0]
	for _, x := range set.Docs {
		if x.File.Server != nil {
			d = x
			break
		}
	}
	cur, err := config.ReadDoc(d.Path)
	if err != nil {
		return err
	}
	if cur.File.Server == nil {
		cur.File.Server = &config.Server{}
	}
	edit(cur.File.Server)
	old, _ := os.ReadFile(d.Path)
	data, err := config.EncodeOver(cur.File, d.Format, old)
	if err != nil {
		return err
	}
	if err := utils.WriteFileAtomic(d.Path, data, 0o644); err != nil {
		return err
	}
	c.srv.Logf("✏️  Saved %s from the console", rel(set.Dir, d.Path))
	return c.srv.Reload()
}

const (
	docsPasswordKey = "docs.password"
	secretKey       = "secret"
)

// secret is a random key kept in the database, used to sign docs cookies
func (c *Console) secret() ([]byte, error) {
	st, err := c.store()
	if err != nil {
		return nil, err
	}
	c.secretOnce.Lock()
	defer c.secretOnce.Unlock()
	v, err := st.Setting(secretKey)
	if err != nil {
		return nil, err
	}
	if v == "" {
		b := make([]byte, 32)
		_, _ = rand.Read(b)
		v = hex.EncodeToString(b)
		if err := st.SetSetting(secretKey, v); err != nil {
			return nil, err
		}
	}
	return hex.DecodeString(v)
}

func sign(key []byte, msg string) string {
	m := hmac.New(sha256.New, key)
	m.Write([]byte(msg))
	return hex.EncodeToString(m.Sum(nil))
}
