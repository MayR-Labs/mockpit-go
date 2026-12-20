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
	// replace a file in one step, with a modification time that moves even
	// on coarse clocks; writing then touching it would be two changes, and
	// the watcher could report two reloads
	replace := func(path, content string, mtime time.Time) {
		t.Helper()
		tmp := path + ".tmp"
		if err := os.WriteFile(tmp, []byte(content), 0o644); err != nil {
			t.Fatal(err)
		}
		_ = os.Chtimes(tmp, mtime, mtime)
		if err := os.Rename(tmp, path); err != nil {
			t.Fatal(err)
		}
	}
	write := func(content string) {
		t.Helper()
		replace(cfg, content, time.Now().Add(time.Duration(time.Now().UnixNano()%1000+1)*time.Millisecond))
	}
	write("routes:\n  - { path: /a, responses: [{ text: one }] }\nresources:\n  - { name: s, path: /s, seedFile: seed.json }\n")
	_ = os.MkdirAll(filepath.Join(dir, ".mockpit", "data"), 0o755)
	seed := filepath.Join(dir, ".mockpit", "data", "seed.json")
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
	replace(seed, `[{"id":1},{"id":2}]`, time.Now().Add(2*time.Second))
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
	if gi, err := os.ReadFile(filepath.Join(dir, ".mockpit", ".gitignore")); err != nil || string(gi) != StateGitignore {
		t.Fatalf(".mockpit/.gitignore: %v %q", err, gi)
	}
	st, err := history.Open(filepath.Join(dir, ".mockpit", "db.sqlite"), 0)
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

func TestStateDirMigratesV010(t *testing.T) {
	dir := filepath.Join(t.TempDir(), ".mockpit")
	_ = os.MkdirAll(dir, 0o755)
	_ = os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(oldStateGitignore), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "history.db"), []byte("db"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "history.db-wal"), []byte("wal"), 0o644)
	_ = os.WriteFile(filepath.Join(dir, "gitignore-asked"), nil, 0o644)
	if err := EnsureStateDir(dir); err != nil {
		t.Fatal(err)
	}
	if gi, _ := os.ReadFile(filepath.Join(dir, ".gitignore")); string(gi) != StateGitignore {
		t.Fatalf(".gitignore not updated: %q", gi)
	}
	for name, want := range map[string]bool{"db.sqlite": true, "db.sqlite-wal": true, "history.db": false, "gitignore-asked": false} {
		if _, err := os.Stat(filepath.Join(dir, name)); (err == nil) != want {
			t.Errorf("%s exists=%v, want %v", name, err == nil, want)
		}
	}

	// a .gitignore the user wrote is left alone
	custom := "db.sqlite*\nscratch/\n"
	_ = os.WriteFile(filepath.Join(dir, ".gitignore"), []byte(custom), 0o644)
	if err := EnsureStateDir(dir); err != nil {
		t.Fatal(err)
	}
	if gi, _ := os.ReadFile(filepath.Join(dir, ".gitignore")); string(gi) != custom {
		t.Fatalf("custom .gitignore changed: %q", gi)
	}
}
