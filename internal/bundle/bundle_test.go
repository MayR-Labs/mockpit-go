package bundle

import (
	"os"
	"path/filepath"
	"testing"
)

func TestRoundTrip(t *testing.T) {
	dir := t.TempDir()
	cfg := filepath.Join(dir, "mockpit.yaml")
	if err := os.WriteFile(cfg, []byte("routes: []\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	payload, err := Zip(map[string]string{cfg: "mockpit.yaml"}, Manifest{Files: []string{"mockpit.yaml"}, Args: []string{"--read-only"}})
	if err != nil {
		t.Fatal(err)
	}
	out, isMachO, err := Build([]byte("\x7fELF pretend binary"), payload)
	if err != nil || isMachO {
		t.Fatal(err, isMachO)
	}
	exe := filepath.Join(dir, "app")
	if err := os.WriteFile(exe, append(out, make([]byte, 16)...), 0o755); err != nil { // padding, as codesign adds
		t.Fatal(err)
	}
	got, err := Find(exe)
	if err != nil || string(got) != string(payload) {
		t.Fatalf("find: %v (%d bytes)", err, len(got))
	}
	t.Setenv("XDG_CACHE_HOME", dir)
	t.Setenv("HOME", dir)
	m, _, err := Extract(got)
	if err != nil || len(m.Files) != 1 || m.Args[0] != "--read-only" {
		t.Fatal(m, err)
	}
	if b, err := os.ReadFile(m.Files[0]); err != nil || string(b) != "routes: []\n" {
		t.Fatal(string(b), err)
	}
	if none, err := Find(cfg); none != nil || err != nil {
		t.Fatal("plain file has no bundle")
	}
}
