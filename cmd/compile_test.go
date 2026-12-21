package cmd

import (
	"archive/zip"
	"crypto/sha256"
	"encoding/hex"
	"io"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCompileAllWritesAZipWithChecksums(t *testing.T) {
	dir := t.TempDir()
	cfg := "routes:\n  - { path: /hello, responses: [{ json: { hi: there } }] }\n"
	if err := os.WriteFile(filepath.Join(dir, "shop.yaml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	bases := filepath.Join(dir, "bases")
	_ = os.Mkdir(bases, 0o755)
	for _, tg := range releaseTargets {
		n := "mockpit-" + tg[0] + "-" + tg[1]
		if tg[0] == "windows" {
			n += ".exe"
		}
		// plain bytes, not real executables: enough to check the packing
		if err := os.WriteFile(filepath.Join(bases, n), []byte("base for "+n), 0o755); err != nil {
			t.Fatal(err)
		}
	}
	defer func() { compileAll, compileBaseDir, compileOut = false, "", "" }()
	if err := run(t, dir, "compile", "shop.yaml", "--all", "--base-dir", bases); err != nil {
		t.Fatal(err)
	}
	zr, err := zip.OpenReader(filepath.Join(dir, "shop.zip"))
	if err != nil {
		t.Fatal(err)
	}
	defer zr.Close()
	got := map[string][]byte{}
	for _, f := range zr.File {
		rc, _ := f.Open()
		b, _ := io.ReadAll(rc)
		rc.Close()
		got[f.Name] = b
		if f.Name != "SHA256SUMS" && f.Mode().Perm() != 0o755 {
			t.Errorf("%s has mode %v, want 0755", f.Name, f.Mode())
		}
	}
	want := []string{"shop-linux-amd64", "shop-linux-arm64", "shop-darwin-amd64", "shop-darwin-arm64", "shop-windows-amd64.exe", "SHA256SUMS"}
	if len(got) != len(want) {
		t.Fatalf("zip holds %d files, want %d", len(got), len(want))
	}
	for _, n := range want[:5] {
		b, ok := got[n]
		if !ok {
			t.Fatalf("zip lacks %s", n)
		}
		if !strings.HasPrefix(string(b), "base for mockpit-") {
			t.Errorf("%s doesn't start with its base binary", n)
		}
		sum := sha256.Sum256(b)
		if !checksumListed(string(got["SHA256SUMS"]), n, hex.EncodeToString(sum[:])) {
			t.Errorf("SHA256SUMS doesn't list %s with its hash", n)
		}
	}
	if err := run(t, dir, "compile", "shop.yaml", "--all", "--base-dir", bases, "-o", "x.tar"); err == nil {
		t.Error("--all -o x.tar should be refused")
	}
}

func TestChecksumListed(t *testing.T) {
	list := "abc123  mockpit-linux-amd64\nDEF456 *mockpit-windows-amd64.exe\n"
	if !checksumListed(list, "mockpit-linux-amd64", "ABC123") || !checksumListed(list, "mockpit-windows-amd64.exe", "def456") {
		t.Error("listed hashes not found")
	}
	if checksumListed(list, "mockpit-linux-amd64", "000") || checksumListed(list, "mockpit-darwin-arm64", "abc123") {
		t.Error("wrong hash or file accepted")
	}
}
