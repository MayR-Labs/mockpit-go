package console

import (
	"crypto/subtle"
	_ "embed"
	"encoding/json"
	"io"
	"net/http"
	"strings"

	"github.com/MayR-Labs/mockpit-go/internal/openapi"
)

//go:embed docs.html
var docsPage []byte

const docsCookie = "mockpit_docs"

// Docs serves the API documentation: the page, openapi.json and, for
// password access, the sign-in that sets a cookie bound to the current
// password (changing the password signs everyone out at once)
func (c *Console) Docs() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		srv := c.srv.Set().Server
		rest := strings.TrimPrefix(r.URL.Path, srv.DocsPath())
		switch rest {
		case "", "/":
			w.Header().Set("Content-Type", "text/html; charset=utf-8")
			w.Header().Set("Cache-Control", "no-cache")
			w.Header().Set("Content-Security-Policy", "default-src 'none'; style-src 'unsafe-inline'; script-src 'unsafe-inline'; connect-src 'self'; img-src 'self' data:")
			_, _ = w.Write(docsPage)
		case "/openapi.json":
			if why := c.docsDenied(r); why != "" {
				writeJSON(w, http.StatusUnauthorized, map[string]string{"error": "unauthorized", "access": srv.DocsAccess(), "message": why})
				return
			}
			w.Header().Set("Cache-Control", "no-store")
			writeJSON(w, http.StatusOK, openapi.Generate(c.srv.Set(), c.version))
		case "/login":
			c.docsLogin(w, r)
		case "/logout":
			http.SetCookie(w, &http.Cookie{Name: docsCookie, Path: srv.DocsPath(), MaxAge: -1})
			w.WriteHeader(http.StatusNoContent)
		default:
			http.NotFound(w, r)
		}
	})
}

// docsDenied says why the request may not read the docs ("" when it may)
func (c *Console) docsDenied(r *http.Request) string {
	switch c.srv.Set().Server.DocsAccess() {
	case "public":
		return ""
	case "team":
		if c.passwordMode() {
			if _, ok := c.sessionUser(r); ok {
				return ""
			}
			return "Sign in to the mockpit console to read these docs."
		}
		if c.checkToken(r) == nil {
			return ""
		}
		return "Enter the console token to read these docs."
	case "password":
		pw, key, err := c.docsKey()
		if err != nil {
			return err.Error()
		}
		if pw == "" {
			return "No docs password is set yet: set one in the console."
		}
		ck, err := r.Cookie(docsCookie)
		if err == nil && subtle.ConstantTimeCompare([]byte(ck.Value), []byte(sign(key, pw))) == 1 {
			return ""
		}
		return "Enter the docs password."
	}
	return "The docs are off."
}

func (c *Console) docsKey() (string, []byte, error) {
	st, err := c.store()
	if err != nil {
		return "", nil, err
	}
	pw, err := st.Setting(docsPasswordKey)
	if err != nil {
		return "", nil, err
	}
	key, err := c.secret()
	return pw, key, err
}

func (c *Console) docsLogin(w http.ResponseWriter, r *http.Request) {
	if r.Method != http.MethodPost || !sameOrigin(r) {
		fail(w, http.StatusMethodNotAllowed, "method_not_allowed", "POST {password}")
		return
	}
	ip := clientIP(r)
	if c.limit.blocked(ip) {
		fail(w, http.StatusTooManyRequests, "too_many_attempts", "Too many attempts. Wait 15 minutes.")
		return
	}
	var in struct {
		Password string `json:"password"`
	}
	_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&in)
	pw, key, err := c.docsKey()
	if err != nil {
		fail(w, http.StatusServiceUnavailable, "no_database", err.Error())
		return
	}
	if pw == "" || subtle.ConstantTimeCompare([]byte(in.Password), []byte(pw)) != 1 {
		c.limit.fail(ip)
		fail(w, http.StatusUnauthorized, "wrong_password", "Wrong password.")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: docsCookie, Value: sign(key, pw), Path: c.srv.Set().Server.DocsPath(), HttpOnly: true,
		Secure: r.TLS != nil, SameSite: http.SameSiteLaxMode})
	w.WriteHeader(http.StatusNoContent)
}
