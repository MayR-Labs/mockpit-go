package cmd

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MayR-Labs/mockpit-go/internal/config"
)

// run executes the CLI with args in dir
func run(t *testing.T, dir string, args ...string) error {
	t.Helper()
	wd, _ := os.Getwd()
	if err := os.Chdir(dir); err != nil {
		t.Fatal(err)
	}
	defer os.Chdir(wd)
	nonInteractive = true
	rootCmd.SetArgs(args)
	return rootCmd.Execute()
}

func TestInitThenValidateAndExport(t *testing.T) {
	for _, json := range []bool{false, true} {
		dir := t.TempDir()
		args := []string{"init", "--yes"}
		name := "mockpit.yaml"
		if json {
			args, name = append(args, "--json"), "mockpit.json"
		}
		initJSON = false
		if err := run(t, dir, args...); err != nil {
			t.Fatal(err)
		}
		for _, f := range []string{name, ".mockpit/data/todos.json", ".mockpit/data/report.csv", ".mockpit/data/schemas/login.json", ".mockpit/.gitignore"} {
			if _, err := os.Stat(filepath.Join(dir, f)); err != nil {
				t.Fatalf("missing %s", f)
			}
		}
		if err := run(t, dir, "init", "--yes"); err == nil {
			t.Fatal("init over an existing config should fail")
		}
		if err := run(t, dir, "validate"); err != nil {
			t.Fatal(err)
		}
		out := filepath.Join(dir, "out.yaml")
		if err := run(t, dir, "export", "--format", "yaml", "-o", out); err != nil {
			t.Fatal(err)
		}
		if err := run(t, dir, "validate", out); err != nil {
			t.Fatalf("exported file is invalid: %v", err)
		}
	}
}

func TestDoctorFindsShadowedRoutes(t *testing.T) {
	dir := t.TempDir()
	cfg := "server: { port: 0 }\nroutes:\n  - { id: any, path: /users/:id }\n  - { id: me, path: \"/users/{x}\" }\n  - { id: post, method: POST, path: /users/:id }\n"
	if err := os.WriteFile(filepath.Join(dir, "mockpit.yaml"), []byte(cfg), 0o644); err != nil {
		t.Fatal(err)
	}
	set, err := config.Load([]string{filepath.Join(dir, "mockpit.yaml")})
	if err != nil {
		t.Fatal(err)
	}
	got := shadowed(set)
	if len(got) != 1 || !strings.Contains(got[0], "route me never matches") {
		t.Fatalf("shadowed: %v", got)
	}
	if err := run(t, dir, "doctor", "--offline"); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "mockpit.yaml"), []byte("routes: [{ path: nope }]\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := run(t, dir, "doctor", "--offline"); err == nil {
		t.Fatal("doctor should fail on an invalid config")
	}
}
