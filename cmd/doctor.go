package cmd

import (
	"fmt"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/spf13/cobra"

	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/history"
	"github.com/MayR-Labs/mockpit-go/internal/mock"
	"github.com/MayR-Labs/mockpit-go/internal/utils"
)

var doctorOffline bool

var doctorCmd = &cobra.Command{
	Use:   "doctor [file...]",
	Short: "Check the config, data files, port, history and proxy in one go",
	Long: `Loads and compiles the config like run would, then checks: the "$schema" key,
the data folder, routes that can never match because an earlier route always
wins, whether the port is free, the .mockpit/ history database and .gitignore,
and (unless --offline) that the proxy target answers. Exits non-zero when
something would stop "mockpit run" from working.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		d := &doctor{}
		set, err := config.Load(args)
		if err != nil {
			d.fail("%v", err)
			return d.result()
		}
		names := make([]string, len(set.Docs))
		for i, doc := range set.Docs {
			names[i] = doc.Path
			if doc.File.Schema == "" {
				d.warn(`%s has no "$schema" key (add %q for editor completion)`, doc.Path, config.SchemaURL)
			}
		}
		d.ok("Config loads: %s", strings.Join(names, ", "))
		e, err := mock.New(set)
		if err != nil {
			d.fail("%v", err)
			return d.result()
		}
		d.ok("Compiles: %d endpoint(s), %d template(s), %d partial(s)", len(e.Routes()), len(set.Templates), len(set.Partials))

		if st, err := os.Stat(set.DataDir()); err != nil || !st.IsDir() {
			if old := filepath.Join(set.Dir, "data"); (set.Server == nil || set.Server.DataDir == "") && utils.FileExists(old) {
				d.warn("data folder %s/ doesn't exist, but %s/ does: move it into %s/, or set server.dataDir: data", set.DataDir(), old, config.StateDirName)
			} else {
				d.warn("data folder %s doesn't exist (needed for file responses, seedFile and schema files)", set.DataDir())
			}
		} else {
			d.ok("Data folder %s", set.DataDir())
		}
		for _, s := range shadowed(set) {
			d.warn("%s", s)
		}

		host, port := set.Server.Addr()
		if ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port))); err != nil {
			d.warn("port %d on %s is in use (is mockpit already running? use run --port)", port, host)
		} else {
			ln.Close()
			d.ok("Port %d on %s is free", port, host)
		}
		if !set.Server.ConsoleEnabled() {
			d.ok("Console is off")
		}

		if set.Server.HistoryEnabled() {
			p := set.HistoryPath()
			if utils.FileExists(p) {
				if st, err := history.Open(p, 0); err != nil {
					d.fail("history database %s: %v (delete it to start over)", p, err)
				} else {
					st.Close()
					d.ok("History database %s", p)
				}
			}
		}
		if gi, err := os.ReadFile(filepath.Join(set.Dir, ".gitignore")); err == nil && utils.Gitignores(gi, config.StateDirName) {
			if strings.HasPrefix(set.DataDir()+string(filepath.Separator), set.StateDir()+string(filepath.Separator)) {
				d.warn("%s/ is in .gitignore, so %s won't be committed: remove that line (%s/.gitignore already keeps the history database out)", config.StateDirName, set.DataDir(), config.StateDirName)
			}
		}

		if p := set.Server.Proxy; p != nil && !doctorOffline {
			client := &http.Client{Timeout: 5 * time.Second}
			if res, err := client.Head(p.Target); err != nil {
				d.warn("proxy target %s doesn't answer: %v", p.Target, err)
			} else {
				res.Body.Close()
				d.ok("Proxy target %s answers (%d)", p.Target, res.StatusCode)
			}
		}
		return d.result()
	},
}

// shadowed finds routes an earlier route always takes: same method and path
// shape, and the earlier one has no match conditions and an unconditional
// response
func shadowed(set *config.Set) []string {
	var out []string
	shape := func(p string) string {
		var parts []string
		for _, s := range strings.Split(strings.Trim(p, "/"), "/") {
			if strings.HasPrefix(s, ":") || (strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}")) {
				s = ":"
			}
			parts = append(parts, s)
		}
		return strings.Join(parts, "/")
	}
	method := func(r *config.Route) string {
		m := strings.ToUpper(r.Method)
		switch m {
		case "":
			return "GET"
		case "ANY":
			return "*"
		}
		return m
	}
	always := func(r *config.Route) bool {
		if r.Disabled || r.Match != nil {
			return false
		}
		if len(r.Responses) == 0 {
			return true
		}
		for _, resp := range r.Responses {
			if resp.When == nil {
				return true
			}
		}
		return false
	}
	label := func(r *config.Route) string {
		if r.ID != "" {
			return r.ID
		}
		return method(r) + " " + r.Path
	}
	for i, a := range set.Routes {
		if a.Route.Disabled {
			continue
		}
		for _, b := range set.Routes[:i] {
			if always(b.Route) && shape(a.Route.Path) == shape(b.Route.Path) && (method(b.Route) == "*" || method(b.Route) == method(a.Route)) {
				out = append(out, fmt.Sprintf("route %s never matches: %s comes first and always answers (add match conditions, or move it)", label(a.Route), label(b.Route)))
				break
			}
		}
	}
	return out
}

type doctor struct{ failed, warned int }

func (d *doctor) ok(format string, a ...any) {
	plain("%s %s", utils.Colorize(utils.ColorGreen, "✓"), fmt.Sprintf(format, a...))
}

func (d *doctor) warn(format string, a ...any) {
	d.warned++
	plain("%s %s", utils.Colorize(utils.ColorYellow, "!"), fmt.Sprintf(format, a...))
}

func (d *doctor) fail(format string, a ...any) {
	d.failed++
	plain("%s %s", utils.Colorize(utils.ColorRed, "✗"), fmt.Sprintf(format, a...))
}

func (d *doctor) result() error {
	plain("")
	if d.failed > 0 {
		return fmt.Errorf("%d problem(s), %d warning(s)", d.failed, d.warned)
	}
	if d.warned > 0 {
		warn("No problems, %d warning(s)", d.warned)
		return nil
	}
	success("All good")
	return nil
}

func init() {
	doctorCmd.Flags().BoolVar(&doctorOffline, "offline", false, "don't contact the proxy target")
	rootCmd.AddCommand(doctorCmd)
}
