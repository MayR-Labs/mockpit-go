package cmd

import (
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/openapi"
	"github.com/MayR-Labs/mockpit-go/internal/record"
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
		return writeImport(res.File, res.Notes)
	},
}

var importPostmanCmd = &cobra.Command{
	Use:   "postman <collection.json>",
	Short: "Create a config from a Postman collection (v2.0 or v2.1)",
	Long: `Writes one route per request. Saved example responses become its
responses: a 2xx example answers by default, the others when the request
sends "Prefer: code=<status>". {{variable}} path segments become :variable
parameters; the host (often {{baseUrl}}) is dropped. Requests without a
saved example answer {}.`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		res, err := openapi.ImportPostman(args[0])
		if err != nil {
			return err
		}
		return writeImport(res.File, res.Notes)
	},
}

var importHARBase string

var importHARCmd = &cobra.Command{
	Use:   "har <file.har>",
	Short: "Create a config from a browser HAR export (DevTools → Network → Save all as HAR)",
	Long: `Writes one route per method, path and query seen in the capture, with
the response the browser received (the last one wins), as mockpit record
would have saved it. Only requests under --base are kept (default: the host
of the first request).`,
	Args: cobra.ExactArgs(1),
	RunE: func(cmd *cobra.Command, args []string) error {
		f, notes, err := record.FromHAR(args[0], importHARBase)
		if err != nil {
			return err
		}
		return writeImport(f, notes)
	},
}

func writeImport(f *config.File, notes []string) error {
	for _, n := range notes {
		warn("%s", n)
	}
	if importOut == "-" {
		data, err := config.Encode(f, config.FormatYAML)
		if err != nil {
			return err
		}
		_, err = os.Stdout.Write(data)
		return err
	}
	if utils.FileExists(importOut) && !importForce {
		return fmt.Errorf("%s already exists (use --force to replace it, or -o another file)", importOut)
	}
	data, err := config.Encode(f, config.FormatOf(importOut))
	if err != nil {
		return err
	}
	if _, err := config.Decode(data, config.FormatOf(importOut)); err != nil {
		return fmt.Errorf("the converted config is invalid (please report this): %w", err)
	}
	if err := utils.WriteFileAtomic(importOut, data, 0o644); err != nil {
		return err
	}
	success("Wrote %s with %d route(s)", importOut, len(f.Routes))
	plain("Next: %s", utils.Colorize(utils.ColorCyan, "mockpit run "+importOut))
	return nil
}

func init() {
	importCmd.PersistentFlags().StringVarP(&importOut, "output", "o", "mockpit.yaml", "file to write (- for stdout)")
	importCmd.PersistentFlags().BoolVar(&importForce, "force", false, "replace the output file if it exists")
	importHARCmd.Flags().StringVar(&importHARBase, "base", "", "keep requests under this URL, e.g. https://api.example.com/v1")
	importCmd.AddCommand(importOpenAPICmd, importPostmanCmd, importHARCmd)
	rootCmd.AddCommand(importCmd)
}
