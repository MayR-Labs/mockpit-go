package cmd

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"

	"github.com/spf13/cobra"

	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/utils"
)

var (
	exportFormat string
	exportOut    string
)

var exportCmd = &cobra.Command{
	Use:   "export [file...]",
	Short: "Write the merged config as one JSON or YAML file",
	Long: `Merges the files and everything they include into a single config and
prints it on stdout (or writes it with -o). Formats: json (indented), yaml,
min-json (one line).`,
	RunE: func(cmd *cobra.Command, args []string) error {
		set, _, err := load(args)
		if err != nil {
			return err
		}
		f := merged(set)
		var data []byte
		switch exportFormat {
		case "json", "yaml":
			data, err = config.Encode(f, exportFormat)
		case "min-json":
			if data, err = config.Encode(f, config.FormatJSON); err == nil {
				var buf bytes.Buffer
				if err = json.Compact(&buf, data); err == nil {
					data = append(buf.Bytes(), '\n')
				}
			}
		default:
			return fmt.Errorf("unknown format %q (want json, yaml or min-json)", exportFormat)
		}
		if err != nil {
			return err
		}
		if exportOut == "" {
			_, err = os.Stdout.Write(data)
			return err
		}
		if err := utils.WriteFileAtomic(exportOut, data, 0o644); err != nil {
			return err
		}
		success("Wrote %s", exportOut)
		return nil
	},
}

// merged folds a loaded set into one file
func merged(set *config.Set) *config.File {
	f := &config.File{Schema: config.SchemaURL, Version: 1, Templates: set.Templates, Partials: set.Partials}
	if set.Server != nil && !isZeroServer(set.Server) {
		f.Server = set.Server
	}
	for _, r := range set.Resources {
		f.Resources = append(f.Resources, r.Resource)
	}
	for _, r := range set.Routes {
		f.Routes = append(f.Routes, r.Route)
	}
	return f
}

func isZeroServer(s *config.Server) bool {
	b, _ := json.Marshal(s)
	return string(b) == "{}"
}

func init() {
	exportCmd.Flags().StringVarP(&exportFormat, "format", "f", "json", "json, yaml or min-json")
	exportCmd.Flags().StringVarP(&exportOut, "output", "o", "", "write to this file instead of stdout")
	rootCmd.AddCommand(exportCmd)
}
