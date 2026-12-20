package cmd

import (
	"os"
	"path/filepath"
	"testing"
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
		for _, f := range []string{name, "data/todos.json", "data/report.csv", "data/schemas/login.json"} {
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
