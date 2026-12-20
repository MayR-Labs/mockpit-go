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
	"strconv"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/console"
	"github.com/MayR-Labs/mockpit-go/internal/history"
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
	runReadOnly  bool
	runPrune     int
	runDB        string
	runRecord    string
	runTLS       config.TLS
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

Requests and responses are stored in .mockpit/db.sqlite next to the first
file; .mockpit/.gitignore keeps it out of git. See them in the console.

The console (default /__console) edits routes, responses, templates,
resources and server settings, writing back to the files in their own format,
and browses the history. It only answers this machine, and its API needs the
token in the printed link (new each run; set --token or MOCKPIT_TOKEN to fix
it, e.g. for scripts that reset resources). With server.console.auth: password
the console uses team accounts instead and answers other machines too.

For servers: --read-only stops the console changing the config, --auto-prune
deletes old history, --db stores everything in MySQL, PostgreSQL or MongoDB,
and --tls-domain serves HTTPS with free Let's Encrypt certificates.
/__health and /__metrics are there for load balancers and Prometheus.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		if len(args) == 0 {
			args = EmbeddedPaths
		}
		db := runDB
		if db == "" {
			db = os.Getenv("MOCKPIT_DATABASE_URL")
		}
		if db == "" && len(EmbeddedPaths) > 0 {
			db = embeddedDB()
		}
		record := ""
		if cmd.Flags().Changed("record") {
			record = runRecord
		}
		srv, err := server.New(server.Options{Paths: args, Log: os.Stderr, Quiet: runQuiet, NoHistory: runNoHistory,
			DB: db, ReadOnly: runReadOnly, PruneDays: runPrune, Record: record, Version: Version})
		if err != nil {
			return err
		}
		defer srv.Close()
		token := runToken
		if token == "" {
			token = os.Getenv("MOCKPIT_TOKEN")
		}
		if token == "" {
			token = console.NewToken()
		}
		con := console.New(srv, token, Version)
		srv.Console, srv.Docs = con, con.Docs()
		if pw := os.Getenv("MOCKPIT_DOCS_PASSWORD"); pw != "" && srv.History != nil {
			if err := srv.History.SetSetting("docs.password", pw); err != nil {
				return err
			}
		}
		tlsCfg := mergeTLS(srv.Set().Server.TLS, cmd)
		host, port := srv.Set().Server.Addr()
		if tlsCfg != nil && len(tlsCfg.Domains) > 0 {
			if s := srv.Set().Server; s == nil || s.Port == 0 {
				port = 443
			}
			if s := srv.Set().Server; s == nil || s.Host == "" {
				host = "0.0.0.0"
			}
		}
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
		serve := func() error { return hs.Serve(ln) }
		if tlsCfg != nil {
			if serve, err = setupTLS(hs, ln, tlsCfg, srv.Set()); err != nil {
				return err
			}
			base = "https://" + displayAddr(ln.Addr())
			if len(tlsCfg.Domains) > 0 {
				base = "https://" + tlsCfg.Domains[0]
				if port != 443 {
					base += ":" + strconv.Itoa(port)
				}
			}
		}

		success("mockpit %s serving %d endpoint(s)", Version, len(srv.Engine().Routes()))
		plain("   Mock API  %s", utils.Colorize(utils.ColorCyan, base+srv.Set().Server.BasePath))
		set := srv.Set().Server
		if set.ConsoleEnabled() {
			link := base + set.ConsolePath() + "/#token=" + url.PathEscape(token)
			if set.PasswordAuth() {
				link = base + set.ConsolePath() + "/"
				if n, err := srv.History.CountUsers(); err == nil && n == 0 {
					link = base + set.ConsolePath() + "/setup#token=" + url.PathEscape(token)
					plain("   Setup     %s", utils.Colorize(utils.ColorYellow, "no console account yet: open the link below to create the first one"))
				}
			}
			plain("   Console   %s", utils.Colorize(utils.ColorCyan, link))
		}
		if set.DocsAccess() != "off" {
			plain("   Docs      %s %s", utils.Colorize(utils.ColorCyan, base+set.DocsPath()), utils.Colorize(utils.ColorGray, "("+set.DocsAccess()+")"))
		}
		if srv.History != nil {
			where := srv.Set().HistoryPath()
			if db != "" {
				where = history.Redact(db)
			}
			plain("   Database  %s", utils.Colorize(utils.ColorGray, where))
		}
		if runReadOnly {
			plain("   Mode      %s", utils.Colorize(utils.ColorYellow, "read-only: the console can't change the config"))
		}
		if d := srv.PruneDays(); d > 0 && srv.History != nil {
			plain("   Prune     %s", utils.Colorize(utils.ColorGray, fmt.Sprintf("history older than %d day(s), hourly", d)))
		}
		if record != "" {
			plain("   Record    %s", utils.Colorize(utils.ColorGray, "unmatched requests go to "+set.Proxy.Target+" and are saved in "+record))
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
		go func() { errc <- serve() }()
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

func init() {
	runCmd.Flags().IntVarP(&runPort, "port", "p", 0, "port (overrides server.port; 0 picks a free one)")
	runCmd.Flags().StringVar(&runHost, "host", "", "host to listen on (overrides server.host)")
	runCmd.Flags().BoolVarP(&runQuiet, "quiet", "q", false, "don't log requests")
	runCmd.Flags().BoolVar(&runNoWatch, "no-watch", false, "don't reload when the files change")
	runCmd.Flags().StringVar(&runToken, "token", "", "console API token (default: $MOCKPIT_TOKEN, else random per run)")
	runCmd.Flags().BoolVar(&runNoHistory, "no-history", false, "don't store requests in .mockpit/db.sqlite")
	runCmd.Flags().BoolVar(&runReadOnly, "read-only", false, "serve the mock, but don't let the console change the config or data files")
	runCmd.Flags().IntVar(&runPrune, "auto-prune", 0, "delete history older than this many days (hourly; overrides server.history.pruneDays)")
	runCmd.Flags().StringVar(&runDB, "db", "", "database: a SQLite path, mysql://, postgres:// or mongodb:// URL (default: $MOCKPIT_DATABASE_URL, else .mockpit/db.sqlite)")
	runCmd.Flags().StringVar(&runRecord, "record", "recorded.yaml", "send unmatched requests to server.proxy.target and save the answers as routes in this file (served at once)")
	runCmd.Flags().Lookup("record").NoOptDefVal = "recorded.yaml"
	runCmd.Flags().StringSliceVar(&runTLS.Domains, "tls-domain", nil, "serve HTTPS for this domain with a Let's Encrypt certificate (repeatable)")
	runCmd.Flags().StringVar(&runTLS.Email, "tls-email", "", "email for Let's Encrypt expiry notices")
	runCmd.Flags().StringVar(&runTLS.Cert, "tls-cert", "", "certificate file (PEM) to serve HTTPS with your own certificate")
	runCmd.Flags().StringVar(&runTLS.Key, "tls-key", "", "private key file (PEM) for --tls-cert")
	rootCmd.AddCommand(runCmd)
}
