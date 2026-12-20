package mock

import (
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MayR-Labs/mockpit-go/internal/config"
)

// engine builds an engine from YAML, with files written to the data folder
func engine(t *testing.T, yaml string, files ...string) *Engine {
	t.Helper()
	dir := t.TempDir()
	for i := 0; i+1 < len(files); i += 2 {
		p := filepath.Join(dir, ".mockpit", "data", files[i])
		_ = os.MkdirAll(filepath.Dir(p), 0o755)
		if err := os.WriteFile(p, []byte(files[i+1]), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	p := filepath.Join(dir, "mockpit.yaml")
	if err := os.WriteFile(p, []byte(yaml), 0o644); err != nil {
		t.Fatal(err)
	}
	set, err := config.Load([]string{p})
	if err != nil {
		t.Fatal(err)
	}
	e, err := New(set)
	if err != nil {
		t.Fatal(err)
	}
	return e
}

type res struct {
	*httptest.ResponseRecorder
	body string
}

// call sends a request; headers come as "Name: value" strings
func call(t *testing.T, h http.Handler, method, target, body string, headers ...string) res {
	t.Helper()
	var rd io.Reader
	if body != "" {
		rd = strings.NewReader(body)
	}
	r := httptest.NewRequest(method, target, rd)
	for _, hv := range headers {
		k, v, _ := strings.Cut(hv, ":")
		r.Header.Add(strings.TrimSpace(k), strings.TrimSpace(v))
	}
	if body != "" && r.Header.Get("Content-Type") == "" {
		r.Header.Set("Content-Type", "application/json")
	}
	r, _ = WithMeta(r)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	return res{w, w.Body.String()}
}

func expect(t *testing.T, got res, status int, contains ...string) {
	t.Helper()
	if got.Code != status {
		t.Fatalf("status %d, want %d; body %s", got.Code, status, got.body)
	}
	for _, c := range contains {
		if !strings.Contains(got.body, c) {
			t.Fatalf("body %q does not contain %q", got.body, c)
		}
	}
}
