package mock

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestResponseTypes(t *testing.T) {
	e := engine(t, `
routes:
  - { path: /json, responses: [{ status: 201, json: { b: 1, a: [true, null] }, headers: { X-One: "{{ .query.v }}" } }] }
  - { path: /text, responses: [{ text: hi }] }
  - { path: /html, responses: [{ html: "<p>hi</p>" }] }
  - { path: /xml, responses: [{ xml: "<a/>" }] }
  - { path: /csv, responses: [{ body: "a,b", contentType: text/csv }] }
  - { path: /bin, responses: [{ base64: "AAEC", contentType: application/octet-stream }] }
  - { path: /empty, responses: [{ status: 204 }] }
  - { path: /none }
  - { path: /go, responses: [{ redirect: "/to/{{ .query.x }}" }] }
  - path: /cookie
    responses:
      - cookies: [{ name: sid, value: "{{ .query.v }}", httpOnly: true, sameSite: strict, maxAge: 60 }]
  - { path: /file/:name, responses: [{ file: "{{ .params.name }}" }] }
  - { path: /dl, responses: [{ file: docs/report.pdf, filename: "Report 2026.pdf" }] }
  - { path: /any, responses: [{ file: "{{ .query.f }}" }] }
  - { path: /file404, responses: [{ status: 404, file: missing.txt }] }
`, "hello.txt", "hello world", "docs/report.pdf", "%PDF-1.4 fake")

	r := call(t, e, "GET", "/json?v=x", "")
	expect(t, r, 201, `{"b":1,"a":[true,null]}`)
	if r.Header().Get("Content-Type") != "application/json" || r.Header().Get("X-One") != "x" {
		t.Fatalf("headers %v", r.Header())
	}
	for path, ct := range map[string]string{"/text": "text/plain; charset=utf-8", "/html": "text/html; charset=utf-8", "/xml": "application/xml; charset=utf-8", "/csv": "text/csv", "/bin": "application/octet-stream"} {
		if got := call(t, e, "GET", path, "").Header().Get("Content-Type"); got != ct {
			t.Errorf("%s: content type %q, want %q", path, got, ct)
		}
	}
	if b := call(t, e, "GET", "/bin", "").body; b != "\x00\x01\x02" {
		t.Errorf("base64 body %q", b)
	}
	expect(t, call(t, e, "GET", "/empty", ""), 204)
	expect(t, call(t, e, "GET", "/none", ""), 200)
	if r := call(t, e, "GET", "/go?x=y", ""); r.Code != 302 || r.Header().Get("Location") != "/to/y" {
		t.Fatalf("redirect: %d %v", r.Code, r.Header())
	}
	if c := call(t, e, "GET", "/cookie?v=abc", "").Header().Get("Set-Cookie"); !strings.Contains(c, "sid=abc") || !strings.Contains(c, "HttpOnly") || !strings.Contains(c, "SameSite=Strict") || !strings.Contains(c, "Max-Age=60") {
		t.Fatalf("cookie %q", c)
	}
	r = call(t, e, "GET", "/file/hello.txt", "", "Range: bytes=6-")
	expect(t, r, 206, "world")
	if r.Header().Get("Content-Range") != "bytes 6-10/11" || !strings.HasPrefix(r.Header().Get("Content-Type"), "text/plain") {
		t.Fatalf("range headers %v", r.Header())
	}
	expect(t, call(t, e, "GET", "/file/hello.txt", ""), 200, "hello world")
	expect(t, call(t, e, "GET", "/any?f=../../etc/passwd", ""), 404, "file_not_found")
	expect(t, call(t, e, "GET", "/file/nope.txt", ""), 404, "file_not_found")
	r = call(t, e, "GET", "/dl", "")
	if cd := r.Header().Get("Content-Disposition"); cd != `attachment; filename="Report 2026.pdf"` || r.Header().Get("Content-Type") != "application/pdf" {
		t.Fatalf("download headers %v", r.Header())
	}
	expect(t, call(t, e, "GET", "/file404", ""), 404, "file_not_found")
	expect(t, call(t, e, "HEAD", "/text", ""), 200)
}

func TestStrategies(t *testing.T) {
	e := engine(t, `
routes:
  - path: /seq
    strategy: sequence
    responses: [{ text: one }, { text: two }, { text: three }]
  - path: /rand
    strategy: random
    responses: [{ text: heavy, weight: 9 }, { text: light, weight: 1 }]
  - path: /first
    responses: [{ text: a, when: { query: { x: "1" } } }, { text: b }]
`)
	var got []string
	for i := 0; i < 4; i++ {
		got = append(got, call(t, e, "GET", "/seq", "").body)
	}
	if strings.Join(got, ",") != "one,two,three,one" {
		t.Fatalf("sequence %v", got)
	}
	counts := map[string]int{}
	for i := 0; i < 500; i++ {
		counts[call(t, e, "GET", "/rand", "").body]++
	}
	if counts["heavy"] < counts["light"]*3 {
		t.Fatalf("random weights %v", counts)
	}
	expect(t, call(t, e, "GET", "/first?x=1", ""), 200, "a")
	expect(t, call(t, e, "GET", "/first", ""), 200, "b")
}

func TestTemplating(t *testing.T) {
	e := engine(t, `
templates:
  base: { status: 418, headers: { X-Base: "1" }, json: { from: base } }
  child: { use: base, headers: { X-Child: "1" } }
partials:
  user: '{"id": {{ .params.id }}, "name": "{{ .query.name | upper }}"}'
routes:
  - path: /t/:id
    method: POST
    responses:
      - json:
          id: "{{= .params.id }}"
          idString: "{{ .params.id }}"
          tags: "{{= json .body.tags }}"
          notJSON: "{{= .query.word }}"
          header: '{{ index .headers "x-thing" }}'
          nested: { deep: ["{{ .body.tags | len }}"] }
          quote: '{{ .query.word }} "quoted" <b>'
  - path: /partial/:id
    responses: [{ contentType: application/json, body: '{{ template "user" . }}' }]
  - path: /use
    responses: [{ use: child, status: 200 }]
  - path: /use-override
    responses: [{ use: base, text: replaced }]
  - path: /fake
    responses:
      - json:
          uuid: "{{ uuid }}"
          email: "{{ email }}"
          n: "{{= number 5 5 }}"
          f: "{{= float 1 2 }}"
          d: '{{ date "-1d" "2006" }}'
          lorem: "{{ lorem 3 }}"
          pick: '{{ pick "x" "x" }}'
          via: '{{ fake "name" }}'
          list: '{{= json (list 1 2) }}'
          sum: "{{= add 1 2 }}"
  - path: /plain
    responses: [{ noTemplate: true, text: "{{ uuid }}" }]
`)
	r := call(t, e, "POST", "/t/42?word=hello", `{"tags":["a","b"]}`, "X-Thing: yes")
	expect(t, r, 200, `"id":42`, `"idString":"42"`, `"tags":["a","b"]`, `"notJSON":"hello"`, `"header":"yes"`, `"nested":{"deep":["2"]}`, `"quote":"hello \"quoted\" <b>"`)
	if !strings.HasPrefix(r.body, `{"id":42,"idString"`) {
		t.Fatalf("key order lost: %s", r.body)
	}
	expect(t, call(t, e, "GET", "/partial/7?name=ada", ""), 200, `{"id": 7, "name": "ADA"}`)
	r = call(t, e, "GET", "/use", "")
	expect(t, r, 200, `"from":"base"`)
	if r.Header().Get("X-Base") != "1" || r.Header().Get("X-Child") != "1" {
		t.Fatalf("merged headers %v", r.Header())
	}
	expect(t, call(t, e, "GET", "/use-override", ""), 418, "replaced")

	var f map[string]any
	r = call(t, e, "GET", "/fake", "")
	if err := json.Unmarshal([]byte(r.body), &f); err != nil {
		t.Fatalf("%v: %s", err, r.body)
	}
	if len(f["uuid"].(string)) != 36 || !strings.Contains(f["email"].(string), "@") || f["n"] != 5.0 || f["pick"] != "x" || f["sum"] != 3.0 || len(f["d"].(string)) != 4 {
		t.Fatalf("fake data %v", f)
	}
	if fl := f["f"].(float64); fl < 1 || fl >= 2 {
		t.Fatalf("float %v", fl)
	}
	expect(t, call(t, e, "GET", "/plain", ""), 200, "{{ uuid }}")
}
