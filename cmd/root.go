// Package cmd defines mockpit's CLI commands (Cobra). Commands stay thin:
// the logic lives in internal/.
package cmd

import (
	"os"
	"strings"

	"github.com/spf13/cobra"
)

var (
	// Version is set at build time with -ldflags "-X .../cmd.Version=vX.Y.Z";
	// see useModuleVersion for `go install` builds.
	Version = "dev"

	// Global flags
	nonInteractive bool
)

var rootCmd = &cobra.Command{
	Use:   "mockpit",
	Short: "mockpit - a local mock API server configured from JSON or YAML",
	Long: `mockpit serves a mock API from mockpit.yaml (or mockpit.json), with an
admin console beside it.

  mockpit init         write a starter mockpit.yaml and .mockpit/data/ folder
  mockpit run          serve the mocks at localhost:4010 and the console at /__console

The config file is the single source of truth: commit it and your team gets
the same mock API. The console edits it in place, and mockpit reloads it
whenever it changes. Request history lives in .mockpit/ (gitignored).`,
	Version:       Version,
	SilenceUsage:  true,
	SilenceErrors: true, // Execute prints the error itself
	PersistentPreRun: func(cmd *cobra.Command, args []string) {
		if truthy(os.Getenv("CI")) {
			nonInteractive = true
		}
	},
}

// Execute runs the root command
func Execute() {
	useModuleVersion()
	rootCmd.Version = Version
	if err := loadEmbedded(); err != nil {
		printError(err)
		os.Exit(1)
	}
	if err := rootCmd.Execute(); err != nil {
		printError(err)
		os.Exit(1)
	}
}

func init() {
	rootCmd.PersistentFlags().BoolVar(&nonInteractive, "non-interactive", false, "never prompt (on automatically when CI=true)")
	rootCmd.SetVersionTemplate("mockpit {{.Version}}\n")
}

func truthy(s string) bool {
	switch strings.ToLower(s) {
	case "1", "true", "yes":
		return true
	}
	return false
}
