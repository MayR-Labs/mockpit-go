package cmd

import (
	"github.com/spf13/cobra"

	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/mock"
)

var validateCmd = &cobra.Command{
	Use:   "validate [file...]",
	Short: "Check config files against the schema and compile every route",
	Long: `Loads the files (default: mockpit.yaml, mockpit.yml or mockpit.json here)
and everything they include, checks them against the JSON Schema, then
compiles them as "run" would: templates, matchers, request schemas, seed
files. Exits non-zero on the first problem.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		set, e, err := load(args)
		if err != nil {
			return err
		}
		for _, d := range set.Docs {
			if d.File.Schema == "" {
				warn(`%s has no "$schema" key (add %q for editor completion)`, d.Path, config.SchemaURL)
			}
		}
		success("Valid: %d file(s), %d endpoint(s), %d template(s), %d partial(s)", len(set.Docs), len(e.Routes()), len(set.Templates), len(set.Partials))
		return nil
	},
}

// load reads the config and compiles it
func load(paths []string) (*config.Set, *mock.Engine, error) {
	set, err := config.Load(paths)
	if err != nil {
		return nil, nil, err
	}
	e, err := mock.New(set)
	if err != nil {
		return nil, nil, err
	}
	return set, e, nil
}

func init() {
	rootCmd.AddCommand(validateCmd)
}
