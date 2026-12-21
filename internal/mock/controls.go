package mock

import (
	"crypto/hmac"
	"crypto/sha256"
	"crypto/sha512"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"hash"
	"math"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/fake"
)

// controls is the effective set for a route or resource: the server's, with
// the route's own values on top
type controls struct {
	delay, jitter int
	auth          *config.Auth
	limit         *limiter
	chaos         *config.Chaos
}

func (e *Engine) compileControls(parent *controls, c config.Controls) (*controls, error) {
	out := &controls{}
	if parent != nil {
		*out = *parent
	}
	if c.Delay != nil {
		out.delay = *c.Delay
	}
	if c.Jitter != nil {
		out.jitter = *c.Jitter
	}
	if c.Auth != nil {
		out.auth = c.Auth
		if c.Auth.Type == "none" {
			out.auth = nil
		}
	}
	if c.RateLimit != nil {
		l, err := newLimiter(c.RateLimit)
		if err != nil {
			return nil, fmt.Errorf("rateLimit: %w", err)
		}
		out.limit = l
	}
	if c.Chaos != nil {
		out.chaos = c.Chaos
	}
	return out, nil
}

// describe summarises controls for the routes table
func (c *controls) describe() string {
	var parts []string
	if c.delay > 0 || c.jitter > 0 {
		s := fmt.Sprintf("delay %dms", c.delay)
		if c.jitter > 0 {
			s += fmt.Sprintf("+%d", c.jitter)
		}
		parts = append(parts, s)
	}
	if c.auth != nil {
		parts = append(parts, "auth "+c.auth.Type)
	}
	if c.limit != nil {
		parts = append(parts, fmt.Sprintf("limit %d/%s", c.limit.limit, c.limit.window))
	}
	if ch := c.chaos; ch != nil {
		switch {
		case ch.Force != "":
			parts = append(parts, "chaos "+ch.Force)
		case ch.ErrorRate > 0 || ch.TimeoutRate > 0 || ch.DropRate > 0:
			parts = append(parts, "chaos")
		}
	}
	return strings.Join(parts, ", ")
}

// guard applies the controls in order: delay, chaos, rate limit, auth,
// validation. It reports whether it already answered the request.
func (e *Engine) guard(w http.ResponseWriter, r *http.Request, req *Request, c *controls, v *validator, respDelay *int) bool {
	d := c.delay
	if respDelay != nil {
		d = *respDelay
	}
	if c.jitter > 0 {
		d += fake.IntN(c.jitter + 1)
	}
	if d > 0 && !sleep(r, time.Duration(d)*time.Millisecond) {
		return true
	}
	if c.chaos != nil && e.chaos(w, r, req, c.chaos) {
		return true
	}
	if c.limit != nil {
		if ae := c.limit.take(req, w.Header()); ae != nil {
			e.writeError(w, r, req, *ae)
			return true
		}
	}
	if c.auth != nil {
		if ae := checkAuth(c.auth, r, req); ae != nil {
			e.writeError(w, r, req, *ae)
			return true
		}
		req.cached = nil // templates can now see .auth
	}
	if v != nil {
		if ae := v.check(req); ae != nil {
			e.writeError(w, r, req, *ae)
			return true
		}
	}
	return false
}

// sleep waits d or until the client goes away (false)
func sleep(r *http.Request, d time.Duration) bool {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-t.C:
		return true
	case <-r.Context().Done():
		return false
	}
}

func (e *Engine) chaos(w http.ResponseWriter, r *http.Request, req *Request, c *config.Chaos) bool {
	meta := metaFrom(r.Context())
	mode := c.Force
	if mode == "" {
		switch f := fake.Float(); {
		case f < c.DropRate:
			mode = "drop"
		case f < c.DropRate+c.TimeoutRate:
			mode = "timeout"
		case f < c.DropRate+c.TimeoutRate+c.ErrorRate:
			mode = "error"
		}
	}
	switch mode {
	case "drop":
		meta.Response = "chaos: dropped"
		if conn, _, err := http.NewResponseController(w).Hijack(); err == nil {
			conn.Close()
			return true
		}
		panic(http.ErrAbortHandler) // HTTP/2 or no hijacker: abort the stream
	case "timeout":
		meta.Response = "chaos: timeout"
		wait := c.Timeout
		if wait == 0 {
			wait = 30000
		}
		if sleep(r, time.Duration(wait)*time.Millisecond) {
			e.writeError(w, r, req, apiError{Status: http.StatusGatewayTimeout, Code: "timeout", Message: "The server took too long to respond"})
		}
		return true
	case "error":
		status := c.Status
		if status == 0 {
			status = http.StatusInternalServerError
		}
		meta.Response = "chaos: " + strconv.Itoa(status)
		code := strings.ReplaceAll(strings.ToLower(http.StatusText(status)), " ", "_")
		if code == "" {
			code = "error"
		}
		e.writeError(w, r, req, apiError{Status: status, Code: code, Message: "Simulated failure: " + http.StatusText(status)})
		return true
	}
	return false
}

// limiter is a fixed-window counter per client
type limiter struct {
	limit  int
	window time.Duration
	by     string
	mu     sync.Mutex
	hits   map[string]*windowCount
}

type windowCount struct {
	start time.Time
	n     int
}

func newLimiter(c *config.RateLimit) (*limiter, error) {
	w := time.Minute
	if c.Window != "" {
		d, err := time.ParseDuration(c.Window)
		if err != nil || d <= 0 {
			return nil, fmt.Errorf("window %q: want a duration such as 1m or 10s", c.Window)
		}
		w = d
	}
	by := c.By
	if by == "" {
		by = "ip"
	}
	return &limiter{limit: c.Limit, window: w, by: by, hits: map[string]*windowCount{}}, nil
}

func (l *limiter) key(req *Request) string {
	switch {
	case l.by == "global":
		return ""
	case strings.HasPrefix(l.by, "header:"):
		if v := req.Headers.Get(strings.TrimPrefix(l.by, "header:")); v != "" {
			return "h:" + v
		}
	}
	return "ip:" + req.RemoteIP
}

func (l *limiter) take(req *Request, h http.Header) *apiError {
	now := time.Now()
	l.mu.Lock()
	k := l.key(req)
	wc := l.hits[k]
	if wc == nil || now.Sub(wc.start) >= l.window {
		wc = &windowCount{start: now}
		l.hits[k] = wc
	}
	wc.n++
	n, reset := wc.n, wc.start.Add(l.window)
	l.mu.Unlock()
	h.Set("X-RateLimit-Limit", strconv.Itoa(l.limit))
	h.Set("X-RateLimit-Remaining", strconv.Itoa(max(l.limit-n, 0)))
	h.Set("X-RateLimit-Reset", strconv.FormatInt(reset.Unix(), 10))
	if n <= l.limit {
		return nil
	}
	retry := int(math.Ceil(reset.Sub(now).Seconds()))
	return &apiError{Status: http.StatusTooManyRequests, Code: "rate_limited",
		Message: fmt.Sprintf("Too many requests: the limit is %d per %s. Try again in %d seconds.", l.limit, l.window, retry),
		Headers: map[string]string{"Retry-After": strconv.Itoa(max(retry, 1))}}
}

func unauthorized(challenge, code, msg string) *apiError {
	return &apiError{Status: http.StatusUnauthorized, Code: code, Message: msg, Headers: map[string]string{"WWW-Authenticate": challenge}}
}

func forbidden(code, msg string) *apiError {
	return &apiError{Status: http.StatusForbidden, Code: code, Message: msg}
}

func checkAuth(a *config.Auth, r *http.Request, req *Request) *apiError {
	realm := a.Realm
	if realm == "" {
		realm = "mockpit"
	}
	bearer := func() (string, *apiError) {
		h := r.Header.Get("Authorization")
		scheme, tok, _ := strings.Cut(h, " ")
		if h == "" || !strings.EqualFold(scheme, "Bearer") || strings.TrimSpace(tok) == "" {
			return "", unauthorized(fmt.Sprintf(`Bearer realm=%q`, realm), "unauthorized", "Missing bearer token: send Authorization: Bearer <token>")
		}
		return strings.TrimSpace(tok), nil
	}
	switch a.Type {
	case "bearer":
		tok, ae := bearer()
		if ae != nil {
			return ae
		}
		if len(a.Tokens) > 0 && !contains(a.Tokens, tok) {
			return unauthorized(fmt.Sprintf(`Bearer realm=%q, error="invalid_token"`, realm), "invalid_token", "The access token is invalid")
		}
		req.Auth = map[string]any{"token": tok}
	case "apiKey":
		header := a.Header
		if header == "" {
			header = "X-API-Key"
		}
		key := r.Header.Get(header)
		if key == "" && a.Query != "" {
			key = req.Query.Get(a.Query)
		}
		if key == "" {
			return unauthorized(fmt.Sprintf(`ApiKey realm=%q`, realm), "unauthorized", "Missing API key: send it in the "+header+" header")
		}
		if len(a.Keys) > 0 && !contains(a.Keys, key) {
			return unauthorized(fmt.Sprintf(`ApiKey realm=%q`, realm), "invalid_api_key", "The API key is invalid")
		}
		req.Auth = map[string]any{"key": key}
	case "basic":
		user, pass, ok := r.BasicAuth()
		challenge := fmt.Sprintf(`Basic realm=%q, charset="UTF-8"`, realm)
		if !ok {
			return unauthorized(challenge, "unauthorized", "Missing credentials: use HTTP Basic authentication")
		}
		if want, known := a.Users[user]; len(a.Users) > 0 && (!known || !hmac.Equal([]byte(want), []byte(pass))) {
			return unauthorized(challenge, "invalid_credentials", "The username or password is incorrect")
		}
		req.Auth = map[string]any{"username": user}
		req.password = pass
	case "jwt":
		tok, ae := bearer()
		if ae != nil {
			return ae
		}
		claims, err := parseJWT(tok, a.Secret)
		bad := func(msg string) *apiError {
			return unauthorized(fmt.Sprintf(`Bearer realm=%q, error="invalid_token", error_description=%q`, realm, msg), "invalid_token", msg)
		}
		if err != nil {
			return bad(err.Error())
		}
		now := float64(time.Now().Unix())
		if exp, ok := claims["exp"].(float64); ok && exp < now && !a.AllowExpiry {
			return bad("The token has expired")
		}
		if nbf, ok := claims["nbf"].(float64); ok && nbf > now {
			return bad("The token is not valid yet")
		}
		if a.Issuer != "" && claims["iss"] != a.Issuer {
			return bad("The token was issued by someone else")
		}
		if a.Audience != "" && !claimHas(claims["aud"], a.Audience) {
			return bad("The token is for another audience")
		}
		for k, want := range a.Claims {
			if !claimMatches(claims[k], want) {
				return forbidden("forbidden", fmt.Sprintf("The token's %q claim doesn't allow this", k))
			}
		}
		if missing := missingScopes(claims, a.Scopes); len(missing) > 0 {
			return &apiError{Status: http.StatusForbidden, Code: "insufficient_scope", Message: "The token is missing the scope(s): " + strings.Join(missing, ", "),
				Headers: map[string]string{"WWW-Authenticate": fmt.Sprintf(`Bearer realm=%q, error="insufficient_scope", scope=%q`, realm, strings.Join(a.Scopes, " "))}}
		}
		req.Auth = claims
	}
	return nil
}

// parseJWT decodes a compact JWT. With a secret, HS256/384/512 signatures are
// verified; without one only the shape is checked.
func parseJWT(tok, secret string) (map[string]any, error) {
	parts := strings.Split(tok, ".")
	if len(parts) != 3 {
		return nil, fmt.Errorf("The token is not a JWT (want header.payload.signature)")
	}
	var header struct {
		Alg string `json:"alg"`
	}
	hb, err := base64.RawURLEncoding.DecodeString(parts[0])
	if err != nil || json.Unmarshal(hb, &header) != nil {
		return nil, fmt.Errorf("The token header is not valid base64url JSON")
	}
	pb, err := base64.RawURLEncoding.DecodeString(parts[1])
	var claims map[string]any
	if err != nil || json.Unmarshal(pb, &claims) != nil {
		return nil, fmt.Errorf("The token payload is not valid base64url JSON")
	}
	if secret != "" {
		var h func() hash.Hash
		switch header.Alg {
		case "HS256":
			h = sha256.New
		case "HS384":
			h = sha512.New384
		case "HS512":
			h = sha512.New
		default:
			return nil, fmt.Errorf("The token algorithm %q is not accepted", header.Alg)
		}
		mac := hmac.New(h, []byte(secret))
		mac.Write([]byte(parts[0] + "." + parts[1]))
		sig, err := base64.RawURLEncoding.DecodeString(parts[2])
		if err != nil || !hmac.Equal(sig, mac.Sum(nil)) {
			return nil, fmt.Errorf("The token signature is invalid")
		}
	}
	return claims, nil
}

func claimHas(v any, want string) bool {
	switch t := v.(type) {
	case string:
		return t == want
	case []any:
		for _, x := range t {
			if str(x) == want {
				return true
			}
		}
	}
	return false
}

// claimMatches: a scalar must equal the claim or be in it (when the claim is
// a list); a list must be entirely present
func claimMatches(got, want any) bool {
	if list, ok := want.([]any); ok {
		for _, w := range list {
			if !claimMatches(got, w) {
				return false
			}
		}
		return true
	}
	if l, ok := got.([]any); ok {
		for _, g := range l {
			if str(g) == str(want) {
				return true
			}
		}
		return false
	}
	return got != nil && str(got) == str(want)
}

func missingScopes(claims map[string]any, need []string) []string {
	have := map[string]bool{}
	if s, ok := claims["scope"].(string); ok {
		for _, x := range strings.Fields(s) {
			have[x] = true
		}
	}
	for _, k := range []string{"scp", "scopes"} {
		switch t := claims[k].(type) {
		case []any:
			for _, x := range t {
				have[str(x)] = true
			}
		case string:
			for _, x := range strings.Fields(t) {
				have[x] = true
			}
		}
	}
	var missing []string
	for _, s := range need {
		if !have[s] {
			missing = append(missing, s)
		}
	}
	return missing
}
