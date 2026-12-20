package cmd

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"text/tabwriter"

	"github.com/spf13/cobra"
)

var routesJSON bool

var routesCmd = &cobra.Command{
	Use:   "routes [file...]",
	Short: "List every endpoint in matching order",
	Long: `Prints a table of the endpoints the config serves, in the order requests are
matched: routes first (in file order), then resource endpoints. With --json,
prints them as JSON on stdout.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		_, e, err := load(args)
		if err != nil {
			return err
		}
		routes := e.Routes()
		if routesJSON {
			enc := json.NewEncoder(os.Stdout)
			enc.SetIndent("", "  ")
			return enc.Encode(routes)
		}
		tw := tabwriter.NewWriter(os.Stdout, 0, 0, 2, ' ', 0)
		fmt.Fprintln(tw, "METHOD\tPATH\tNAME\tRESPONSES\tCONTROLS\tSOURCE")
		for _, r := range routes {
			resp := "crud"
			if r.Kind == "route" {
				resp = fmt.Sprint(r.Responses)
			}
			ctl := r.Controls
			if ctl == "" {
				ctl = "-"
			}
			fmt.Fprintf(tw, "%s\t%s\t%s\t%s\t%s\t%s\n", r.Method, r.Path, r.Name, resp, ctl, filepath.Base(r.Source))
		}
		return tw.Flush()
	},
}

func init() {
	routesCmd.Flags().BoolVar(&routesJSON, "json", false, "print JSON")
	rootCmd.AddCommand(routesCmd)
}
