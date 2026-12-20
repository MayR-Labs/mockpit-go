package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/openapi"
	"github.com/MayR-Labs/mockpit-go/internal/utils"
)

var (
	importOut   string
	importForce bool
)

var importCmd = &cobra.Command{
	Use:   "import",
	Short: "Create a config from another format",
}

var importOpenAPICmd = &cobra.Command{
	Use:   "openapi <spec>",
	Short: "Create a config from an OpenAPI 3 or Swagger 2 document (JSON or YAML)",
	Long: `Writes one route per operation. Each route answers with its lowest 2xx
response, using the spec's example, else a sample built from the schema. The
other documented responses answer when the request sends
"Prefer: code=<status>" (for example Prefer: code=404).

Required query and header parameters and the request body schema become
validate rules (422 on a mismatch), the base path comes from the first server
URL, and bearer, basic, API key and OAuth security becomes auth.

Writes mockpit.yaml by default (-o to choose; .json for JSON, - for stdout).
An existing file is only replaced with --force.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		res, err := openapi.Import(args[0])
		if err != nil {
			return err
		}
		for _, n := range res.Notes {
			warn("%s", n)
		}
		if importOut == "-" {
			data, err := config.Encode(res.File, config.FormatYAML)
			if err != nil {
				return err
			}
			_, err = os.Stdout.Write(data)
			return err
		}
		if utils.FileExists(importOut) && !importForce {
			return fmt.Errorf("%s already exists (use --force to replace it, or -o another file)", importOut)
		}
		data, err := config.Encode(res.File, config.FormatOf(importOut))
		if err != nil {
			return err
		}
		if _, err := config.Decode(data, config.FormatOf(importOut)); err != nil {
			return fmt.Errorf("the converted config is invalid (please report this): %w", err)
		}
		if err := utils.WriteFileAtomic(importOut, data, 0o644); err != nil {
			return err
		}
		success("Wrote %s with %d route(s)", importOut, len(res.File.Routes))
		plain("Next: %s", utils.Colorize(utils.ColorCyan, "mockpit run "+importOut))
		return nil
	},
}

func init() {
	importOpenAPICmd.Flags().StringVarP(&importOut, "output", "o", "mockpit.yaml", "file to write (- for stdout)")
	importOpenAPICmd.Flags().BoolVar(&importForce, "force", false, "replace the output file if it exists")
	importCmd.AddCommand(importOpenAPICmd)
	rootCmd.AddCommand(importCmd)
}
