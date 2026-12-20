package cmd

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"path/filepath"
	"strconv"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/MayR-Labs/mockpit-go/internal/console"
	"github.com/MayR-Labs/mockpit-go/internal/server"
	"github.com/MayR-Labs/mockpit-go/internal/utils"
)

var (
	runPort      int
	runHost      string
	runQuiet     bool
	runNoWatch   bool
	runNoHistory bool
	runToken     string
)

var runCmd = &cobra.Command{
	Use:   "run [file...]",
	Short: "Serve the mock API (and the console at /__console)",
	Long: `Serves the mock API described by the files (default: mockpit.yaml, mockpit.yml
or mockpit.json here) and logs each request to the terminal.

The files (and the data files they use) are watched: when one changes, mockpit
reloads it without a restart. A broken edit is reported and the last good
config keeps serving. Stateful resources keep their data across reloads unless
their definition changed.

Requests and responses are stored in .mockpit/history.db (SQLite) next to the
first file, which ignores itself in git; see them in the console.

The console (default /__console) edits routes, responses, templates,
resources and server settings, writing back to the files in their own format,
and browses the history. It only answers this machine, and its API needs the
token in the printed link (new each run; set --token or MOCKPIT_TOKEN to fix
it, e.g. for scripts that reset resources).`,
	RunE: func(cmd *cobra.Command, args []string) error {
		srv, err := server.New(server.Options{Paths: args, Log: os.Stderr, Quiet: runQuiet, NoHistory: runNoHistory})
		if err != nil {
			return err
		}
		defer srv.Close()
		if srv.History != nil {
			if err := offerGitignoreOnce(srv.Set().Dir, srv.Set().StateDir()); err != nil {
				warn("%v", err)
			}
		}
		token := runToken
		if token == "" {
			token = os.Getenv("MOCKPIT_TOKEN")
		}
		if token == "" {
			token = console.NewToken()
		}
		srv.Console = console.New(srv, token, Version)
		host, port := srv.Set().Server.Addr()
		if cmd.Flags().Changed("host") {
			host = runHost
		}
		if cmd.Flags().Changed("port") {
			port = runPort
		}
		ln, err := net.Listen("tcp", net.JoinHostPort(host, strconv.Itoa(port)))
		if err != nil {
			return fmt.Errorf("can't listen on %s:%d: %w", host, port, err)
		}
		base := "http://" + displayAddr(ln.Addr())
		hs := &http.Server{Handler: srv, ReadHeaderTimeout: 10 * time.Second}

		success("mockpit %s serving %d endpoint(s)", Version, len(srv.Engine().Routes()))
		plain("   Mock API  %s", utils.Colorize(utils.ColorCyan, base+srv.Set().Server.BasePath))
		if set := srv.Set().Server; set.ConsoleEnabled() {
			plain("   Console   %s", utils.Colorize(utils.ColorCyan, base+set.ConsolePath()+"/#token="+url.PathEscape(token)))
		}
		if srv.History != nil {
			plain("   History   %s", utils.Colorize(utils.ColorGray, filepath.Join(srv.Set().StateDir(), "history.db")))
		}
		plain("")

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
		if !runNoWatch {
			go srv.Watch(ctx, 500*time.Millisecond, func(err error) {
				if err != nil {
					printError(fmt.Errorf("reload failed, still serving the last good config:\n%w", err))
					return
				}
				h, p := srv.Set().Server.Addr()
				if (h != host && !cmd.Flags().Changed("host")) || (p != port && !cmd.Flags().Changed("port")) {
					warn("the host or port changed: restart mockpit to use it")
				}
				success("Reloaded: %d endpoint(s)", len(srv.Engine().Routes()))
			})
		}
		errc := make(chan error, 1)
		go func() { errc <- hs.Serve(ln) }()
		select {
		case err := <-errc:
			if !errors.Is(err, http.ErrServerClosed) {
				return err
			}
		case <-ctx.Done():
			plain("")
			info("Stopping…")
			sctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = hs.Shutdown(sctx)
		}
		return nil
	},
}

// displayAddr shows 0.0.0.0 / :: listeners as localhost
func displayAddr(a net.Addr) string {
	tcp, ok := a.(*net.TCPAddr)
	if !ok {
		return a.String()
	}
	host := tcp.IP.String()
	if tcp.IP.IsUnspecified() || tcp.IP.IsLoopback() {
		host = "localhost"
	}
	return net.JoinHostPort(host, strconv.Itoa(tcp.Port))
}

// offerGitignoreOnce asks (once per project) to list .mockpit/ in .gitignore
func offerGitignoreOnce(dir, stateDir string) error {
	marker := filepath.Join(stateDir, "gitignore-asked")
	if utils.FileExists(marker) || !canPrompt() {
		return nil
	}
	if err := offerGitignore(dir); err != nil {
		return err
	}
	return os.WriteFile(marker, nil, 0o644)
}

func init() {
	runCmd.Flags().IntVarP(&runPort, "port", "p", 0, "port (overrides server.port; 0 picks a free one)")
	runCmd.Flags().StringVar(&runHost, "host", "", "host to listen on (overrides server.host)")
	runCmd.Flags().BoolVarP(&runQuiet, "quiet", "q", false, "don't log requests")
	runCmd.Flags().BoolVar(&runNoWatch, "no-watch", false, "don't reload when the files change")
	runCmd.Flags().StringVar(&runToken, "token", "", "console API token (default: $MOCKPIT_TOKEN, else random per run)")
	runCmd.Flags().BoolVar(&runNoHistory, "no-history", false, "don't store requests in .mockpit/history.db")
	rootCmd.AddCommand(runCmd)
}
