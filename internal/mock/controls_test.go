package mock

import (
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/MayR-Labs/mockpit-go/internal/config"
)

func jwtToken(t *testing.T, claims map[string]any, secret string) string {
	t.Helper()
	enc := func(v any) string {
		b, _ := json.Marshal(v)
		return base64.RawURLEncoding.EncodeToString(b)
	}
	head := enc(map[string]string{"alg": "HS256", "typ": "JWT"}) + "." + enc(claims)
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write([]byte(head))
	return head + "." + base64.RawURLEncoding.EncodeToString(mac.Sum(nil))
}

func TestAuth(t *testing.T) {
	e := engine(t, `
server:
  auth: { type: bearer, tokens: [good] }
routes:
  - { path: /global, responses: [{ text: "ok {{ .auth.token }}" }] }
  - { path: /public, auth: { type: none }, responses: [{ text: ok }] }
  - { path: /key, auth: { type: apiKey, keys: [k1], query: api_key }, responses: [{ text: ok }] }
  - { path: /basic, auth: { type: basic, users: { ada: lovelace } }, responses: [{ text: "hi {{ .auth.username }}" }] }
  - path: /jwt
    auth: { type: jwt, secret: s3cret, issuer: mockpit, claims: { role: admin }, scopes: [read] }
    responses: [{ text: "sub {{ .auth.sub }}" }]
  - { path: /jwt-shape, auth: { type: jwt }, responses: [{ text: ok }] }
`)
	r := call(t, e, "GET", "/global", "")
	expect(t, r, 401, `"error":"unauthorized"`)
	if !strings.HasPrefix(r.Header().Get("WWW-Authenticate"), "Bearer") {
		t.Fatalf("challenge %q", r.Header().Get("WWW-Authenticate"))
	}
	expect(t, call(t, e, "GET", "/global", "", "Authorization: Bearer bad"), 401, "invalid_token")
	expect(t, call(t, e, "GET", "/global", "", "Authorization: Bearer good"), 200, "ok good")
	expect(t, call(t, e, "GET", "/public", ""), 200)

	expect(t, call(t, e, "GET", "/key", ""), 401, "X-API-Key")
	expect(t, call(t, e, "GET", "/key", "", "X-API-Key: nope"), 401, "invalid_api_key")
	expect(t, call(t, e, "GET", "/key", "", "X-API-Key: k1"), 200)
	expect(t, call(t, e, "GET", "/key?api_key=k1", ""), 200)

	expect(t, call(t, e, "GET", "/basic", ""), 401)
	bad := "Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("ada:wrong"))
	expect(t, call(t, e, "GET", "/basic", "", bad), 401, "invalid_credentials")
	good := "Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("ada:lovelace"))
	expect(t, call(t, e, "GET", "/basic", "", good), 200, "hi ada")

	now := time.Now().Unix()
	claims := func(extra map[string]any) map[string]any {
		c := map[string]any{"sub": "u1", "iss": "mockpit", "role": "admin", "scope": "read write", "exp": now + 60}
		for k, v := range extra {
			c[k] = v
		}
		return c
	}
	bearer := func(tok string) string { return "Authorization: Bearer " + tok }
	expect(t, call(t, e, "GET", "/jwt", "", bearer(jwtToken(t, claims(nil), "s3cret"))), 200, "sub u1")
	expect(t, call(t, e, "GET", "/jwt", "", bearer("not.a.jwt.at.all")), 401, "not a JWT")
	expect(t, call(t, e, "GET", "/jwt", "", bearer(jwtToken(t, claims(nil), "other"))), 401, "signature")
	expect(t, call(t, e, "GET", "/jwt", "", bearer(jwtToken(t, claims(map[string]any{"exp": now - 10}), "s3cret"))), 401, "expired")
	expect(t, call(t, e, "GET", "/jwt", "", bearer(jwtToken(t, claims(map[string]any{"iss": "evil"}), "s3cret"))), 401, "issued")
	expect(t, call(t, e, "GET", "/jwt", "", bearer(jwtToken(t, claims(map[string]any{"role": "user"}), "s3cret"))), 403, `"forbidden"`)
	r = call(t, e, "GET", "/jwt", "", bearer(jwtToken(t, claims(map[string]any{"scope": "write"}), "s3cret")))
	expect(t, r, 403, "insufficient_scope")
	expect(t, call(t, e, "GET", "/jwt-shape", "", bearer(jwtToken(t, map[string]any{"sub": "x"}, "anything"))), 200)
}

func TestValidation(t *testing.T) {
	e := engine(t, `
routes:
  - path: /users
    method: POST
    validate:
      body: user.json
      query:
        type: object
        properties: { dry: { type: boolean }, n: { type: integer, maximum: 5 } }
      headers:
        type: object
        required: [x-tenant]
    responses: [{ status: 201, json: { ok: true } }]
  - path: /form
    method: POST
    validate:
      status: 400
      body: { type: object, required: [age], properties: { age: { type: integer } } }
    responses: [{ text: ok }]
`, "user.json", `{"type":"object","required":["name"],"properties":{"name":{"type":"string","minLength":2},"email":{"type":"string","format":"email"}}}`)
	h := "X-Tenant: t1"
	expect(t, call(t, e, "POST", "/users?dry=true&n=3", `{"name":"Ada"}`, h), 201)
	expect(t, call(t, e, "POST", "/users", `{"name":`, h), 400, "invalid_json")
	expect(t, call(t, e, "POST", "/users", "", h), 400, "body_required")
	expect(t, call(t, e, "POST", "/users", "<x/>", h, "Content-Type: application/xml"), 415)
	r := call(t, e, "POST", "/users?n=9", `{"name":"A","email":"nope"}`)
	expect(t, r, 422, `"error":"validation_failed"`, `"location":"body","field":"/name"`, `"field":"/email"`, `"location":"query","field":"/n"`, `"location":"headers"`)
	expect(t, call(t, e, "POST", "/form", "age=12", "Content-Type: application/x-www-form-urlencoded"), 200)
	expect(t, call(t, e, "POST", "/form", "age=old", "Content-Type: application/x-www-form-urlencoded"), 400, "validation_failed")
}

func TestErrorFormats(t *testing.T) {
	e := engine(t, "server:\n  errors: { format: problem }\nroutes:\n  - { path: /a, auth: { type: bearer } }\n")
	r := call(t, e, "GET", "/a", "")
	expect(t, r, 401, `"title":"Unauthorized"`, `"status":401`, `"instance":"/a"`)
	if r.Header().Get("Content-Type") != "application/problem+json" {
		t.Fatalf("content type %q", r.Header().Get("Content-Type"))
	}
	e = engine(t, `
server:
  errors:
    format: custom
    contentType: application/vnd.err+json
    template: '{"code": {{ .status }}, "reason": "{{ .code }}", "fields": {{ len .details }}}'
routes:
  - { path: /a, method: POST, validate: { body: { type: object, required: [x] } } }
`)
	r = call(t, e, "POST", "/a", `{}`)
	expect(t, r, 422, `{"code": 422, "reason": "validation_failed", "fields": 1}`)
	expect(t, call(t, e, "GET", "/missing", ""), 404, `"reason": "not_found"`)
}

func TestRateLimit(t *testing.T) {
	e := engine(t, `
routes:
  - { path: /a, rateLimit: { limit: 2, window: 1h }, responses: [{ text: ok }] }
  - { path: /k, rateLimit: { limit: 1, by: "header:X-Key" }, responses: [{ text: ok }] }
`)
	expect(t, call(t, e, "GET", "/a", ""), 200)
	r := call(t, e, "GET", "/a", "")
	if r.Header().Get("X-RateLimit-Remaining") != "0" || r.Header().Get("X-RateLimit-Limit") != "2" {
		t.Fatalf("headers %v", r.Header())
	}
	r = call(t, e, "GET", "/a", "")
	expect(t, r, 429, "rate_limited")
	if ra, _ := strconv.Atoi(r.Header().Get("Retry-After")); ra < 3500 || ra > 3600 {
		t.Fatalf("Retry-After %q", r.Header().Get("Retry-After"))
	}
	expect(t, call(t, e, "GET", "/k", "", "X-Key: a"), 200)
	expect(t, call(t, e, "GET", "/k", "", "X-Key: b"), 200)
	expect(t, call(t, e, "GET", "/k", "", "X-Key: a"), 429)
}

func TestChaosAndDelay(t *testing.T) {
	e := engine(t, `
routes:
  - { path: /err, chaos: { force: error, status: 503 } }
  - { path: /rate, chaos: { errorRate: 1 } }
  - { path: /timeout, chaos: { force: timeout, timeout: 20 } }
  - { path: /drop, chaos: { force: drop } }
  - { path: /slow, delay: 60, responses: [{ text: ok }, { text: fast, delay: 0, when: { query: { fast: "1" } } }] }
`)
	expect(t, call(t, e, "GET", "/err", ""), 503, `"error":"service_unavailable"`)
	expect(t, call(t, e, "GET", "/rate", ""), 500, "Simulated failure")
	start := time.Now()
	expect(t, call(t, e, "GET", "/timeout", ""), 504, "timeout")
	if time.Since(start) < 20*time.Millisecond {
		t.Fatal("timeout returned too early")
	}
	start = time.Now()
	expect(t, call(t, e, "GET", "/slow", ""), 200, "ok")
	if d := time.Since(start); d < 60*time.Millisecond {
		t.Fatalf("delay %s", d)
	}

	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r, _ = WithMeta(r)
		e.ServeHTTP(w, r)
	}))
	defer srv.Close()
	res, err := http.Get(srv.URL + "/drop")
	if err == nil {
		res.Body.Close()
		t.Fatal("dropped connection answered")
	}
	if !errors.Is(err, io.EOF) && !strings.Contains(err.Error(), "EOF") {
		t.Logf("drop error: %v", err)
	}
}

func TestCORSAndBasePath(t *testing.T) {
	e := engine(t, "server:\n  basePath: /api/v1\n  headers: { X-Mock: yes }\nroutes:\n  - { path: /a, responses: [{ text: ok }] }\n")
	r := call(t, e, "OPTIONS", "/api/v1/a", "", "Origin: http://app.test", "Access-Control-Request-Method: POST", "Access-Control-Request-Headers: X-Token")
	expect(t, r, 204)
	if r.Header().Get("Access-Control-Allow-Origin") != "*" || r.Header().Get("Access-Control-Allow-Headers") != "X-Token" {
		t.Fatalf("preflight headers %v", r.Header())
	}
	r = call(t, e, "GET", "/api/v1/a", "", "Origin: http://app.test")
	expect(t, r, 200, "ok")
	if r.Header().Get("Access-Control-Allow-Origin") != "*" || r.Header().Get("X-Mock") != "yes" {
		t.Fatalf("headers %v", r.Header())
	}
	expect(t, call(t, e, "GET", "/a", ""), 404)

	e = engine(t, "server:\n  cors: { origins: [http://ok.test], credentials: true }\nroutes:\n  - { path: /a }\n")
	if h := call(t, e, "GET", "/a", "", "Origin: http://ok.test").Header(); h.Get("Access-Control-Allow-Origin") != "http://ok.test" || h.Get("Access-Control-Allow-Credentials") != "true" {
		t.Fatalf("credentials headers %v", h)
	}
	if h := call(t, e, "GET", "/a", "", "Origin: http://evil.test").Header(); h.Get("Access-Control-Allow-Origin") != "" {
		t.Fatal("unknown origin allowed")
	}
}

func TestProxy(t *testing.T) {
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		w.Header().Set("Access-Control-Allow-Origin", "http://upstream")
		w.Header().Set("X-Seen-Key", r.Header.Get("X-Key"))
		w.WriteHeader(202)
		_, _ = w.Write([]byte("real " + r.Method + " " + r.URL.Path + " " + string(b)))
	}))
	defer upstream.Close()
	e := engine(t, "server:\n  proxy: { target: \""+upstream.URL+"\", headers: { X-Key: k } }\nroutes:\n  - { path: /mocked, responses: [{ text: mock }] }\n")
	expect(t, call(t, e, "GET", "/mocked", ""), 200, "mock")
	r := call(t, e, "POST", "/real/thing", `{"a":1}`, "Origin: http://app")
	expect(t, r, 202, `real POST /real/thing {"a":1}`)
	if r.Header().Get("X-Seen-Key") != "k" || r.Header().Get("Access-Control-Allow-Origin") != "*" {
		t.Fatalf("proxy headers %v", r.Header())
	}
}

func TestValidationRulesUseResourcesFilesAndAuth(t *testing.T) {
	e := engine(t, `
routes:
  - method: POST
    path: /orders
    validate:
      rules:
        book_id: required|exists:books,id
        title: unique:books,title
  - method: POST
    path: /avatar
    validate:
      rules:
        photo: required|image|max:1
        docs.*: file|extensions:txt
  - method: POST
    path: /password
    auth: { type: basic, users: { ada: s3cret } }
    validate:
      rules:
        current: required|current_password
resources:
  - name: books
    path: /books
    seed: [{ id: 1, title: Dune }]
`)
	if r := call(t, e, "POST", "/orders", `{"book_id": 1, "title": "Emma"}`); r.Code != 200 {
		t.Fatalf("valid order: %d %s", r.Code, r.body)
	}
	r := call(t, e, "POST", "/orders", `{"book_id": 9, "title": "Dune"}`)
	if r.Code != 422 || !strings.Contains(r.body, "The selected book id is invalid.") || !strings.Contains(r.body, "The title has already been taken.") {
		t.Fatalf("invalid order: %d %s", r.Code, r.body)
	}
	// items created through the resource count straight away
	call(t, e, "POST", "/books", `{"title": "Ubik"}`)
	if r := call(t, e, "POST", "/orders", `{"book_id": 2}`); r.Code != 200 {
		t.Fatalf("new book: %d %s", r.Code, r.body)
	}

	gif := "GIF89a\x01\x00\x01\x00\x80\x00\x00\x00\x00\x00\xff\xff\xff!\xf9\x04\x01\x00\x00\x00\x00,\x00\x00\x00\x00\x01\x00\x01\x00\x00\x02\x02D\x01\x00;"
	form := func(parts ...string) (string, string) {
		var b strings.Builder
		for i := 0; i+2 < len(parts); i += 3 {
			fmt.Fprintf(&b, "--x\r\nContent-Disposition: form-data; name=%q; filename=%q\r\nContent-Type: application/octet-stream\r\n\r\n%s\r\n", parts[i], parts[i+1], parts[i+2])
		}
		b.WriteString("--x--\r\n")
		return b.String(), "Content-Type: multipart/form-data; boundary=x"
	}
	body, ct := form("photo", "me.gif", gif, "docs[]", "a.txt", "hi")
	if r := call(t, e, "POST", "/avatar", body, ct); r.Code != 200 {
		t.Fatalf("valid upload: %d %s", r.Code, r.body)
	}
	body, ct = form("photo", "me.gif", "not an image", "docs[]", "a.exe", "MZ")
	r = call(t, e, "POST", "/avatar", body, ct)
	if r.Code != 422 || !strings.Contains(r.body, `"field":"photo"`) || !strings.Contains(r.body, `"field":"docs.0"`) {
		t.Fatalf("invalid upload: %d %s", r.Code, r.body)
	}

	basic := "Authorization: Basic " + base64.StdEncoding.EncodeToString([]byte("ada:s3cret"))
	if r := call(t, e, "POST", "/password", `{"current": "s3cret"}`, basic); r.Code != 200 {
		t.Fatalf("right password: %d %s", r.Code, r.body)
	}
	if r := call(t, e, "POST", "/password", `{"current": "nope"}`, basic); r.Code != 422 || !strings.Contains(r.body, "The password is incorrect.") {
		t.Fatalf("wrong password: %d %s", r.Code, r.body)
	}
}

func TestValidationRulesNeedAKnownResource(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "mockpit.yaml")
	_ = os.WriteFile(p, []byte("routes:\n  - { method: POST, path: /x, validate: { rules: { id: exists:nope } } }\n"), 0o644)
	set, err := config.Load([]string{p})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := New(set); err == nil || !strings.Contains(err.Error(), `no resource named "nope"`) {
		t.Fatalf("want an unknown resource error, got %v", err)
	}
}
