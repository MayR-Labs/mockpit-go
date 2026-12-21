package console

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MayR-Labs/mockpit-go/internal/server"
)

const tok = "t0k"

func setup(t *testing.T) (*httptest.Server, string) {
	t.Helper()
	dir := t.TempDir()
	cfg := filepath.Join(dir, "mockpit.yaml")
	src := "# a comment\nserver:\n  basePath: /api\nresources:\n  - { name: n, path: /n, seed: [{ id: 1 }] }\nroutes:\n  - id: hello\n    path: /hello\n    responses:\n      - text: hi\n"
	if err := os.WriteFile(cfg, []byte(src), 0o644); err != nil {
		t.Fatal(err)
	}
	srv, err := server.New(server.Options{Paths: []string{cfg}})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { srv.Close() })
	srv.Console = New(srv, tok, "test")
	ts := httptest.NewServer(srv)
	t.Cleanup(ts.Close)
	return ts, cfg
}

func req(t *testing.T, method, url, body string, headers map[string]string) (int, string) {
	t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	r, _ := http.NewRequest(method, url, rd)
	for k, v := range headers {
		if k == "Host" {
			r.Host = v
			continue
		}
		r.Header.Set(k, v)
	}
	res, err := http.DefaultClient.Do(r)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func TestConsoleUIAndAuth(t *testing.T) {
	ts, _ := setup(t)
	if code, body := req(t, "GET", ts.URL+"/__console/", "", nil); code != 200 || !strings.Contains(body, "<title>mockpit · console</title>") {
		t.Fatalf("UI: %d %s", code, body)
	}
	if code, _ := req(t, "GET", ts.URL+"/__console/api/info", "", nil); code != 401 {
		t.Fatalf("no token: %d", code)
	}
	auth := map[string]string{TokenHeader: tok}
	if code, _ := req(t, "GET", ts.URL+"/__console/api/info", "", auth); code != 200 {
		t.Fatalf("token: %d", code)
	}
	if code, _ := req(t, "GET", ts.URL+"/__console/api/info", "", map[string]string{TokenHeader: tok, "Host": "evil.example:80"}); code != 401 {
		t.Fatalf("DNS rebinding host accepted: %d", code)
	}
	if code, _ := req(t, "GET", ts.URL+"/__console/api/info", "", map[string]string{TokenHeader: tok, "Origin": "http://evil.example"}); code != 401 {
		t.Fatalf("cross origin accepted: %d", code)
	}
	if code, _ := req(t, "GET", ts.URL+"/__other", "", nil); code != 404 {
		t.Fatalf("reserved: %d", code)
	}
}

func TestConsoleEditsFileAndServesWithoutRestart(t *testing.T) {
	ts, cfg := setup(t)
	auth := map[string]string{TokenHeader: tok}
	api := ts.URL + "/__console/api"

	code, body := req(t, "GET", api+"/files/0", "", auth)
	if code != 200 {
		t.Fatalf("get file: %d %s", code, body)
	}
	var f struct {
		Hash   string         `json:"hash"`
		Format string         `json:"format"`
		Doc    map[string]any `json:"doc"`
	}
	if err := json.Unmarshal([]byte(body), &f); err != nil || f.Format != "yaml" {
		t.Fatalf("%v %s", err, body)
	}

	// edit the route as the UI would
	routes := f.Doc["routes"].([]any)
	routes[0].(map[string]any)["responses"] = []any{map[string]any{"status": 201, "json": json.RawMessage(`{"z":1,"a":"{{ .query.x }}"}`)}}
	routes = append(routes, map[string]any{"method": "POST", "path": "/new", "responses": []any{map[string]any{"text": "created"}}})
	f.Doc["routes"] = routes
	put := func(hash string, doc any) (int, string) {
		b, _ := json.Marshal(map[string]any{"hash": hash, "doc": doc})
		return req(t, "PUT", api+"/files/0", string(b), auth)
	}
	if code, body := put("stale", f.Doc); code != 409 {
		t.Fatalf("stale hash: %d %s", code, body)
	}
	if code, body := put(f.Hash, map[string]any{"routes": []any{map[string]any{"path": "no-slash"}}}); code != 422 {
		t.Fatalf("invalid doc: %d %s", code, body)
	}
	if code, body := put(f.Hash, map[string]any{"routes": []any{map[string]any{"path": "/x", "responses": []any{map[string]any{"use": "missing"}}}}}); code != 422 {
		t.Fatalf("semantic error: %d %s", code, body)
	}
	if code, body := put(f.Hash, f.Doc); code != 200 {
		t.Fatalf("save: %d %s", code, body)
	}

	// served at once, no restart
	if code, body := req(t, "GET", ts.URL+"/api/hello?x=yo", "", nil); code != 201 || body != `{"z":1,"a":"yo"}` {
		t.Fatalf("edited route: %d %s", code, body)
	}
	if code, body := req(t, "POST", ts.URL+"/api/new", "", nil); code != 200 || body != "created" {
		t.Fatalf("new route: %d %s", code, body)
	}
	data, _ := os.ReadFile(cfg)
	if !strings.Contains(string(data), "routes:\n  - id: hello") || strings.Contains(string(data), "{\"") {
		t.Fatalf("file should stay block YAML:\n%s", data)
	}

	// history saw the requests, the console's own calls are not in it
	time.Sleep(100 * time.Millisecond)
	code, body = req(t, "GET", api+"/history?method=POST", "", auth)
	var list []struct {
		ID    int64  `json:"id"`
		Route string `json:"route"`
	}
	_ = json.Unmarshal([]byte(body), &list)
	if code != 200 || len(list) != 1 || list[0].Route != "POST /new" {
		t.Fatalf("history: %d %s", code, body)
	}
	if code, body := req(t, "GET", api+"/history/"+jsonInt(list[0].ID), "", auth); code != 200 || !strings.Contains(body, `"responseBody":"created"`) {
		t.Fatalf("history entry: %d %s", code, body)
	}
	if code, body := req(t, "GET", api+"/history?path=__console", "", auth); code != 200 || body != "[]\n" {
		t.Fatalf("console calls leaked into history: %s", body)
	}

	// resources reset
	req(t, "POST", ts.URL+"/api/n", `{"x":1}`, map[string]string{"Content-Type": "application/json"})
	if code, body := req(t, "POST", api+"/resources/reset?name=n", "", auth); code != 200 || !strings.Contains(body, `"reset":1`) {
		t.Fatalf("reset: %d %s", code, body)
	}
	if _, body := req(t, "GET", ts.URL+"/api/n", "", nil); body != `[{"id":1}]` {
		t.Fatalf("after reset: %s", body)
	}
}

func jsonInt(i int64) string { b, _ := json.Marshal(i); return string(b) }

func TestDataFolderUploadAndList(t *testing.T) {
	ts, cfg := setup(t)
	auth := map[string]string{TokenHeader: tok}
	api := ts.URL + "/__console/api/data"

	code, body := req(t, "GET", api, "", auth)
	if code != 200 || !strings.Contains(body, `"files":[]`) {
		t.Fatalf("empty list: %d %s", code, body)
	}
	if code, body := req(t, "PUT", api+"?path=seeds/users.json", `[{"id":1}]`, auth); code != 201 || !strings.Contains(body, `"path":"seeds/users.json"`) {
		t.Fatalf("upload: %d %s", code, body)
	}
	got, err := os.ReadFile(filepath.Join(filepath.Dir(cfg), ".mockpit", "data", "seeds", "users.json"))
	if err != nil || string(got) != `[{"id":1}]` {
		t.Fatalf("written file: %v %q", err, got)
	}
	if code, _ := req(t, "PUT", api+"?path=seeds/users.json", `[]`, auth); code != 409 {
		t.Fatalf("overwrite without asking: %d", code)
	}
	if code, _ := req(t, "PUT", api+"?path=seeds/users.json&overwrite=1", `[]`, auth); code != 201 {
		t.Fatalf("overwrite: %d", code)
	}
	if code, body := req(t, "GET", api, "", auth); code != 200 || !strings.Contains(body, `"path":"seeds/users.json","size":2`) {
		t.Fatalf("list: %d %s", code, body)
	}
	for _, bad := range []string{"", "../escape.txt", "/etc/x", "a/../../x", ".hidden", "dir/.git/config"} {
		if code, _ := req(t, "PUT", api+"?path="+bad, "x", auth); code != 400 {
			t.Errorf("path %q: got %d, want 400", bad, code)
		}
	}
	if code, _ := req(t, "PUT", api+"?path=x.txt", "x", nil); code != 401 {
		t.Fatalf("no token: %d", code)
	}
}

func TestDataUploadTooLarge(t *testing.T) {
	ts, _ := setup(t)
	big := strings.Repeat("a", MaxUpload+1)
	if code, _ := req(t, "PUT", ts.URL+"/__console/api/data?path=big.bin", big, map[string]string{TokenHeader: tok}); code != 413 {
		t.Fatalf("got %d, want 413", code)
	}
}

func TestCatalogAndPreview(t *testing.T) {
	ts, _ := setup(t)
	auth := map[string]string{TokenHeader: tok}
	if code, _ := req(t, "GET", ts.URL+"/__console/api/catalog", "", nil); code != 401 {
		t.Fatalf("catalog without a token: %d", code)
	}
	code, body := req(t, "GET", ts.URL+"/__console/api/catalog", "", auth)
	var cat struct {
		Rules []struct{ Name, Group string }
		Fake  []struct {
			Name    string
			Example any
		}
	}
	if err := json.Unmarshal([]byte(body), &cat); code != 200 || err != nil || len(cat.Rules) < 100 || len(cat.Fake) < 80 {
		t.Fatalf("catalog: %d %d rules %d kinds %v", code, len(cat.Rules), len(cat.Fake), err)
	}
	code, body = req(t, "POST", ts.URL+"/__console/api/preview", `{"template":"{{ .params.id }}-{{ upper .body.name }}"}`, auth)
	if code != 200 || body != `{"output":"42-ADA LOVELACE"}`+"\n" {
		t.Fatalf("preview: %d %q", code, body)
	}
	if code, body = req(t, "POST", ts.URL+"/__console/api/preview", `{"template":"{{ nope }}"}`, auth); code != 422 || !strings.Contains(body, "nope") {
		t.Fatalf("bad template: %d %s", code, body)
	}
}

func TestTryRunsTheMockButSkipsHistory(t *testing.T) {
	ts, _ := setup(t)
	auth := map[string]string{TokenHeader: tok}
	code, body := req(t, "POST", ts.URL+"/__console/api/try", `{"method":"GET","path":"/api/hello?x=1"}`, auth)
	var out struct {
		Status      int
		Body, Route string
		Kind        string
		Headers     map[string][]string
		Ms          float64
	}
	if err := json.Unmarshal([]byte(body), &out); code != 200 || err != nil || out.Status != 200 || out.Body != "hi" || out.Route != "hello" || out.Kind != "route" {
		t.Fatalf("try: %d %s", code, body)
	}
	// resource changes are real
	code, body = req(t, "POST", ts.URL+"/__console/api/try", `{"method":"POST","path":"/api/n","headers":{"Content-Type":"application/json"},"body":"{\"name\":\"x\"}"}`, auth)
	if code != 200 || !strings.Contains(body, `"status":201`) {
		t.Fatalf("try create: %d %s", code, body)
	}
	if code, body = req(t, "GET", ts.URL+"/api/n", "", nil); code != 200 || !strings.Contains(body, `"name":"x"`) {
		t.Fatalf("the created item is missing: %d %s", code, body)
	}
	for _, p := range []string{"/__console/api/info", "/__docs/openapi.json"} {
		if code, _ := req(t, "POST", ts.URL+"/__console/api/try", `{"path":"`+p+`"}`, auth); code != 400 {
			t.Errorf("try %s: %d, want 400", p, code)
		}
	}
	// only the real GET /api/n reaches the history
	var hist []struct{ Path, Method string }
	for i := 0; i < 50; i++ {
		_, body = req(t, "GET", ts.URL+"/__console/api/history", "", auth)
		_ = json.Unmarshal([]byte(body), &hist)
		if len(hist) > 0 {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	time.Sleep(100 * time.Millisecond)
	_, body = req(t, "GET", ts.URL+"/__console/api/history", "", auth)
	_ = json.Unmarshal([]byte(body), &hist)
	if len(hist) != 1 || hist[0].Path != "/api/n" || hist[0].Method != "GET" {
		t.Fatalf("history should hold only the real request: %s", body)
	}
}
