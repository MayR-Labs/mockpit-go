package config

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func write(t *testing.T, dir, name, content string) string {
	t.Helper()
	p := filepath.Join(dir, name)
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
	return p
}

func TestYAMLToJSONKeepsOrder(t *testing.T) {
	js, err := ToJSON([]byte("b: 1\na:\n  z: true\n  y: [1, 2.5, null, \"x\"]\nbase: &b {k: v}\nmerged:\n  <<: *b\n  n: 1\n"), FormatYAML)
	if err != nil {
		t.Fatal(err)
	}
	want := `{"b":1,"a":{"z":true,"y":[1,2.5,null,"x"]},"base":{"k":"v"},"merged":{"k":"v","n":1}}`
	if string(js) != want {
		t.Fatalf("got %s\nwant %s", js, want)
	}
}

func TestRoundTripBothFormats(t *testing.T) {
	src := `routes:
  - path: /a
    responses:
      - json:
          zeta: 1
          alpha: "{{ .params.id }}"
  - path: /b
    responses:
      - body: |
          line one
          line two
`
	f, err := Decode([]byte(src), FormatYAML)
	if err != nil {
		t.Fatal(err)
	}
	if got := string(f.Routes[0].Responses[0].JSON); got != `{"zeta":1,"alpha":"{{ .params.id }}"}` {
		t.Fatalf("json body order lost: %s", got)
	}
	for _, format := range []string{FormatYAML, FormatJSON} {
		out, err := Encode(f, format)
		if err != nil {
			t.Fatal(err)
		}
		back, err := Decode(out, format)
		if err != nil {
			t.Fatalf("%s: %v\n%s", format, err, out)
		}
		if string(back.Routes[0].Responses[0].JSON) != `{"zeta":1,"alpha":"{{ .params.id }}"}` && format == FormatYAML {
			t.Fatalf("%s order lost: %s", format, back.Routes[0].Responses[0].JSON)
		}
		if back.Routes[1].Responses[0].Body != "line one\nline two\n" {
			t.Fatalf("%s: body %q", format, back.Routes[1].Responses[0].Body)
		}
	}
	y, _ := Encode(f, FormatYAML)
	if !strings.Contains(string(y), "body: |") {
		t.Errorf("multi-line strings should be literal blocks:\n%s", y)
	}
}

func TestSchemaErrors(t *testing.T) {
	cases := map[string]string{
		"unknown key":   "routes:\n  - path: /a\n    respones: []\n",
		"bad path":      "routes:\n  - path: a\n",
		"two bodies":    "routes:\n  - path: /a\n    responses:\n      - json: {}\n        text: hi\n",
		"bad auth type": "server:\n  auth:\n    type: magic\n",
		"bad window":    "server:\n  rateLimit:\n    limit: 1\n    window: soon\n",
	}
	for name, src := range cases {
		if _, err := Decode([]byte(src), FormatYAML); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestLoadIncludesAndChecks(t *testing.T) {
	dir := t.TempDir()
	main := write(t, dir, "mockpit.yaml", "server:\n  port: 5000\ninclude: [more/*.json]\nroutes:\n  - id: a\n    path: /a\n")
	write(t, dir, "more/b.json", `{"templates": {"t": {"status": 201}}, "routes": [{"id": "b", "path": "/b", "responses": [{"use": "t"}]}]}`)
	set, err := Load([]string{main})
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Docs) != 2 || len(set.Routes) != 2 || set.Routes[1].Doc != 1 || set.Server.Port != 5000 {
		t.Fatalf("unexpected merge: docs=%d routes=%d", len(set.Docs), len(set.Routes))
	}
	if set.DataDir() != filepath.Join(dir, ".mockpit", "data") {
		t.Fatalf("data dir %s", set.DataDir())
	}

	bad := map[string]string{
		"reserved":          "routes:\n  - path: /__x\n",
		"reserved via base": "server:\n  basePath: /__\n",
		"missing use":       "routes:\n  - path: /a\n    responses:\n      - use: nope\n",
		"duplicate id":      "routes:\n  - id: x\n    path: /a\n  - id: x\n    path: /b\n",
		"rest not last":     "routes:\n  - path: /a/**/b\n",
	}
	for name, src := range bad {
		p := write(t, t.TempDir(), "mockpit.yaml", src)
		if _, err := Load([]string{p}); err == nil {
			t.Errorf("%s: expected an error", name)
		}
	}
}

func TestStarterIsValid(t *testing.T) {
	for _, f := range []string{FormatYAML, FormatJSON} {
		for _, base := range []string{"/api", "/"} {
			data, err := Starter(StarterOptions{Port: 4010, BasePath: base, Format: f})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := Decode(data, f); err != nil {
				t.Fatalf("%s %s: %v", f, base, err)
			}
		}
	}
}

func TestSaveKeepsFormat(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "mockpit.json", `{"routes": [{"path": "/a"}]}`)
	doc, err := ReadDoc(p)
	if err != nil {
		t.Fatal(err)
	}
	doc.File.Routes = append(doc.File.Routes, &Route{Path: "/b", Responses: []*Response{{Text: "<b>&</b>"}}})
	if err := Save(p, doc.File); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p)
	if !strings.HasPrefix(string(data), "{\n  \"routes\"") || !strings.Contains(string(data), "<b>&</b>") {
		t.Fatalf("unexpected JSON output:\n%s", data)
	}
}

func TestSaveKeepsComments(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "mockpit.yaml", `# yaml-language-server: $schema=x
# top comment
server:
  port: 4010 # the port
routes:
  # health check
  - id: health
    path: /health
  # second
  - id: two
    path: /two
`)
	doc, err := ReadDoc(p)
	if err != nil {
		t.Fatal(err)
	}
	doc.File.Routes = append([]*Route{{ID: "new", Path: "/new"}}, doc.File.Routes...) // shift positions
	doc.File.Server.Port = 5000
	if err := Save(p, doc.File); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p)
	for _, c := range []string{"# yaml-language-server", "# top comment", "port: 5000 # the port", "# health check\n  - id: health", "# second\n  - id: two"} {
		if !strings.Contains(string(data), c) {
			t.Fatalf("lost %q:\n%s", c, data)
		}
	}
}

func TestSaveKeepsKeyOrder(t *testing.T) {
	dir := t.TempDir()
	p := write(t, dir, "mockpit.yaml", `routes:
  - path: /login
    method: POST
    validate:
      rules:
        email: required|email
        password: required|min:8
        age: integer
`)
	doc, err := ReadDoc(p)
	if err != nil {
		t.Fatal(err)
	}
	r := doc.File.Routes[0]
	r.Validate.Rules["code"] = "digits:6" // a new key
	r.Validate.Rules["password"] = "required|min:12"
	r.Validate.Status = 400
	if err := Save(p, doc.File); err != nil {
		t.Fatal(err)
	}
	data, _ := os.ReadFile(p)
	want := `  - path: /login
    method: POST
    validate:
      rules:
        email: required|email
        password: required|min:12
        age: integer
        code: digits:6
      status: 400
`
	if !strings.Contains(string(data), want) {
		t.Fatalf("key order changed:\n%s", data)
	}
}
