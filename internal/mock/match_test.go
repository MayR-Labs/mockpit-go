package mock

import (
	"bytes"
	"mime/multipart"
	"testing"
)

func TestPathPatterns(t *testing.T) {
	cases := []struct {
		pattern, path string
		ok            bool
		param, value  string
	}{
		{"/users/:id", "/users/7", true, "id", "7"},
		{"/users/{id}", "/users/7/", true, "id", "7"},
		{"/users/:id", "/users", false, "", ""},
		{"/users/:id", "/users/7/posts", false, "", ""},
		{"/files/*/meta", "/files/x/meta", true, "", ""},
		{"/files/**", "/files/a/b/c", true, "**", "a/b/c"},
		{"/files/**", "/files", true, "**", ""},
		{"/", "/", true, "", ""},
	}
	for _, c := range cases {
		params, ok := compilePattern(c.pattern).match(c.path)
		if ok != c.ok || (c.param != "" && params[c.param] != c.value) {
			t.Errorf("%s ~ %s: ok=%v params=%v", c.pattern, c.path, ok, params)
		}
	}
}

func TestMatchingConditions(t *testing.T) {
	e := engine(t, `
routes:
  - path: /m
    method: POST
    responses:
      - name: query
        when: { query: { tab: [a, b] } }
        text: query
      - name: header
        when: { headers: { X-Mode: { regex: "^te" } } }
        text: header
      - name: cookie
        when: { cookies: { session: { exists: true } } }
        text: cookie
      - name: jsonpath
        when: { body: { user.roles.0: admin, user.age: { gte: 18 } } }
        text: jsonpath
      - name: form
        when: { form: { kind: { startsWith: up } } }
        text: form
      - name: text
        when: { text: { contains: "<id>1</id>" } }
        text: xml
      - name: fallback
        text: fallback
  - path: /scoped
    match: { query: { v: "2" } }
    responses: [{ text: v2 }]
  - path: /scoped
    responses: [{ text: other }]
`)
	expect(t, call(t, e, "POST", "/m?tab=b", ""), 200, "query")
	expect(t, call(t, e, "POST", "/m", "", "X-Mode: test"), 200, "header")
	expect(t, call(t, e, "POST", "/m", "", "Cookie: session=1"), 200, "cookie")
	expect(t, call(t, e, "POST", "/m", `{"user":{"roles":["admin"],"age":30}}`), 200, "jsonpath")
	expect(t, call(t, e, "POST", "/m", `{"user":{"roles":["admin"],"age":12}}`), 200, "fallback")
	expect(t, call(t, e, "POST", "/m", "kind=upload", "Content-Type: application/x-www-form-urlencoded"), 200, "form")
	expect(t, call(t, e, "POST", "/m", "<a><id>1</id></a>", "Content-Type: application/xml"), 200, "xml")
	expect(t, call(t, e, "POST", "/m", ""), 200, "fallback")
	expect(t, call(t, e, "GET", "/scoped?v=2", ""), 200, "v2")
	expect(t, call(t, e, "GET", "/scoped?v=3", ""), 200, "other")
	expect(t, call(t, e, "GET", "/m", ""), 404, "not_found")
}

func TestRequestBodies(t *testing.T) {
	e := engine(t, `
routes:
  - path: /echo
    method: "*"
    responses:
      - json:
          kind: "{{ .body | printf \"%T\" }}"
          name: '{{ get .body "name" }}'
          form: "{{= json .form }}"
          files: "{{= json .files }}"
          raw: "{{ .raw }}"
`)
	expect(t, call(t, e, "POST", "/echo", `{"name":"Ada"}`), 200, `"name":"Ada"`, `"kind":"map[string]interface {}"`)
	expect(t, call(t, e, "PUT", "/echo", "name=Ada&x=1", "Content-Type: application/x-www-form-urlencoded"), 200, `"form":{"name":"Ada","x":"1"}`)
	expect(t, call(t, e, "POST", "/echo", "hello", "Content-Type: text/plain"), 200, `"raw":"hello"`, `"kind":"string"`)
	expect(t, call(t, e, "POST", "/echo", "<x/>", "Content-Type: application/xml"), 200, `"raw":"<x/>"`)
	expect(t, call(t, e, "POST", "/echo", "\x00\x01", "Content-Type: application/octet-stream"), 200, `"kind":"map[string]interface {}"`, `"raw":"\u0000\u0001"`)

	var buf bytes.Buffer
	mw := multipart.NewWriter(&buf)
	_ = mw.WriteField("name", "Ada")
	fw, _ := mw.CreateFormFile("avatar", "me.png")
	_, _ = fw.Write([]byte("PNGDATA"))
	mw.Close()
	expect(t, call(t, e, "POST", "/echo", buf.String(), "Content-Type: "+mw.FormDataContentType()), 200,
		`"name":"Ada"`, `"filename":"me.png"`, `"size":7`, `"field":"avatar"`)
}

func TestBodyTooLarge(t *testing.T) {
	e := engine(t, "server:\n  maxBodyBytes: 4\nroutes:\n  - path: /a\n    method: POST\n")
	expect(t, call(t, e, "POST", "/a", `{"x":1}`), 413, "payload_too_large")
}
