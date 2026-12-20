package cmd

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/spf13/cobra"

	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/utils"
)

var (
	initJSON     bool
	initYes      bool
	initPort     int
	initBasePath string
)

var initCmd = &cobra.Command{
	Use:   "init",
	Short: "Write a starter mockpit.yaml (or mockpit.json) and data/ folder",
	Long: `Writes a commented starter config with example routes (templating, conditions,
validation, auth, sequences, uploads, file downloads, redirects) and a todos
resource with full CRUD, plus a data/ folder with the files they use.

Asks for the format, port and base path unless --yes is given or there is no
terminal (CI), in which case the defaults are used.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		if p, err := config.Find("."); err == nil {
			return fmt.Errorf("%s already exists", p)
		}
		opts := config.StarterOptions{Port: initPort, BasePath: initBasePath, Format: config.FormatYAML}
		if initJSON {
			opts.Format = config.FormatJSON
		}
		if !initYes && canPrompt() {
			if !cmd.Flags().Changed("json") {
				i, err := choose("Config format", []string{"YAML (mockpit.yaml, with comments)", "JSON (mockpit.json)"}, 0)
				if err != nil {
					return err
				}
				if i == 1 {
					opts.Format = config.FormatJSON
				}
			}
			port, err := askValid("Port", strconv.Itoa(opts.Port), func(s string) error {
				if n, err := strconv.Atoi(s); err != nil || n < 1 || n > 65535 {
					return fmt.Errorf("enter a port from 1 to 65535")
				}
				return nil
			})
			if err != nil {
				return err
			}
			opts.Port, _ = strconv.Atoi(port)
			if opts.BasePath, err = askValid("Base path (/ for none)", opts.BasePath, func(s string) error {
				if !strings.HasPrefix(s, "/") || strings.HasPrefix(s, config.ReservedPrefix) {
					return fmt.Errorf("start with / (and not %s)", config.ReservedPrefix)
				}
				return nil
			}); err != nil {
				return err
			}
		}
		name := "mockpit.yaml"
		if opts.Format == config.FormatJSON {
			name = "mockpit.json"
		}
		data, err := config.Starter(opts)
		if err != nil {
			return err
		}
		if _, err := config.Decode(data, opts.Format); err != nil {
			return fmt.Errorf("starter config is invalid (please report this): %w", err)
		}
		if err := utils.WriteFileAtomic(name, data, 0o644); err != nil {
			return err
		}
		success("Wrote %s", name)
		for file, content := range config.StarterData {
			p := filepath.Join(config.DefaultDataDir, file)
			if utils.FileExists(p) {
				continue
			}
			if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
				return err
			}
			if err := utils.WriteFileAtomic(p, []byte(content), 0o644); err != nil {
				return err
			}
		}
		success("Wrote example files in %s/", config.DefaultDataDir)
		if err := offerGitignore("."); err != nil {
			warn("%v", err)
		}
		plain("")
		plain("Next: %s", utils.Colorize(utils.ColorCyan, "mockpit run"))
		return nil
	},
}

// offerGitignore offers to list .mockpit/ in .gitignore. .mockpit/ ignores
// itself anyway (it holds its own .gitignore), so this is only tidiness.
func offerGitignore(dir string) error {
	data, err := os.ReadFile(filepath.Join(dir, ".gitignore"))
	if err != nil || utils.Gitignores(data, ".mockpit") {
		return nil
	}
	ok, err := confirmDefault("Add .mockpit/ (request history) to .gitignore?", true)
	if err != nil || !ok {
		return err
	}
	if _, err := utils.EnsureGitignored(dir, ".mockpit", "mockpit request history"); err != nil {
		return err
	}
	success("Added .mockpit/ to .gitignore")
	return nil
}

func init() {
	initCmd.Flags().BoolVar(&initJSON, "json", false, "write mockpit.json instead of mockpit.yaml")
	initCmd.Flags().BoolVarP(&initYes, "yes", "y", false, "accept the defaults without asking")
	initCmd.Flags().IntVar(&initPort, "port", config.DefaultPort, "port to serve on")
	initCmd.Flags().StringVar(&initBasePath, "base-path", "/api", "prefix for every route (/ for none)")
	rootCmd.AddCommand(initCmd)
}
