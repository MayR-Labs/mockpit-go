package server

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/MayR-Labs/mockpit-go/internal/history"
)

func get(t *testing.T, url string) (int, string) {
	t.Helper()
	res, err := http.Get(url)
	if err != nil {
		t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return res.StatusCode, string(b)
}

func TestReloadHistoryAndReserved(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "mockpit.yaml")
	write := func(content string) {
		t.Helper()
		// make sure the modification time moves even on coarse clocks
		_ = os.WriteFile(cfg, []byte(content), 0o644)
		future := time.Now().Add(time.Duration(time.Now().UnixNano()%1000+1) * time.Millisecond)
		_ = os.Chtimes(cfg, future, future)
	}
	write("routes:\n  - { path: /a, responses: [{ text: one }] }\nresources:\n  - { name: s, path: /s, seedFile: seed.json }\n")
	_ = os.MkdirAll(filepath.Join(dir, "data"), 0o755)
	seed := filepath.Join(dir, "data", "seed.json")
	_ = os.WriteFile(seed, []byte(`[{"id":1}]`), 0o644)

	s, err := New(Options{Paths: []string{cfg}})
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(s)
	defer ts.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	reloads := make(chan error, 10)
	go s.Watch(ctx, 20*time.Millisecond, func(err error) { reloads <- err })
	wait := func() error {
		t.Helper()
		select {
		case err := <-reloads:
			return err
		case <-time.After(3 * time.Second):
			t.Fatal("no reload")
		}
		return nil
	}

	if _, body := get(t, ts.URL+"/a"); body != "one" {
		t.Fatalf("body %q", body)
	}
	write("routes:\n  - { path: /a, responses: [{ text: two }] }\nresources:\n  - { name: s, path: /s, seedFile: seed.json }\n")
	if err := wait(); err != nil {
		t.Fatal(err)
	}
	if _, body := get(t, ts.URL+"/a"); body != "two" {
		t.Fatalf("after reload %q", body)
	}
	write("routes:\n  - { path: /a, responses: [{ txet: broken }] }\n")
	if err := wait(); err == nil {
		t.Fatal("broken config should fail to reload")
	}
	if _, body := get(t, ts.URL+"/a"); body != "two" {
		t.Fatalf("last good config should keep serving, got %q", body)
	}
	write("routes:\n  - { path: /a, responses: [{ text: three }] }\nresources:\n  - { name: s, path: /s, seedFile: seed.json }\n")
	if err := wait(); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(seed, []byte(`[{"id":1},{"id":2}]`), 0o644)
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(seed, future, future)
	if err := wait(); err != nil {
		t.Fatal(err)
	}
	if _, body := get(t, ts.URL+"/s"); !strings.Contains(body, `"id":2`) {
		t.Fatalf("seed change not picked up: %s", body)
	}

	if code, _ := get(t, ts.URL+"/__anything"); code != 404 {
		t.Fatalf("reserved path answered %d", code)
	}
	res, err := http.Post(ts.URL+"/a?x=1", "application/json", strings.NewReader(`{"hello":"world"}`))
	if err != nil {
		t.Fatal(err)
	}
	res.Body.Close()

	if err := s.Close(); err != nil { // flushes history
		t.Fatal(err)
	}
	if gi, err := os.ReadFile(filepath.Join(dir, ".mockpit", ".gitignore")); err != nil || !strings.Contains(string(gi), "*") {
		t.Fatalf(".mockpit/.gitignore: %v %q", err, gi)
	}
	st, err := history.Open(filepath.Join(dir, ".mockpit", "history.db"), 0)
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	list, _ := st.List(history.Filter{Method: "POST"})
	if len(list) != 1 || list[0].Status != 404 || list[0].Query != "x=1" {
		t.Fatalf("history %+v", list)
	}
	e, _ := st.Get(list[0].ID)
	if e.ReqBodyText != `{"hello":"world"}` || !strings.Contains(e.ResBodyText, "not_found") || e.ReqHeaders.Get("Content-Type") != "application/json" {
		t.Fatalf("entry %+v", e)
	}
}
