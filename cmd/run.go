package cmd

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"syscall"
	"time"

	"github.com/spf13/cobra"

	"github.com/MayR-Labs/mockpit-go/internal/server"
	"github.com/MayR-Labs/mockpit-go/internal/utils"
)

var (
	runPort  int
	runHost  string
	runQuiet bool
)

var runCmd = &cobra.Command{
	Use:   "run [file...]",
	Short: "Serve the mock API (and the console at /__console)",
	Long: `Serves the mock API described by the files (default: mockpit.yaml, mockpit.yml
or mockpit.json here) and logs each request to the terminal.`,
	RunE: func(cmd *cobra.Command, args []string) error {
		srv, err := server.New(args, os.Stderr)
		if err != nil {
			return err
		}
		srv.Quiet = runQuiet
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
		plain("")

		ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
		defer stop()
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

func init() {
	runCmd.Flags().IntVarP(&runPort, "port", "p", 0, "port (overrides server.port; 0 picks a free one)")
	runCmd.Flags().StringVar(&runHost, "host", "", "host to listen on (overrides server.host)")
	runCmd.Flags().BoolVarP(&runQuiet, "quiet", "q", false, "don't log requests")
	rootCmd.AddCommand(runCmd)
}
