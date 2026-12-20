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

	"github.com/MayR-Labs/mockpit-go/internal/record"
	"github.com/MayR-Labs/mockpit-go/internal/utils"
)

var (
	recordTarget string
	recordOut    string
	recordPort   int
	recordHost   string
)

var recordCmd = &cobra.Command{
	Use:   "record --target <url>",
	Short: "Proxy a real API and save its responses as routes",
	Long: `Starts a proxy to the target API. Point your app (or curl) at it: every
answer is passed through and saved as a route in the output file (default
recorded.yaml), keyed by method, path and query. Calling the same endpoint
again updates its route. JSON bodies become json responses, other text is
kept as is (not templated), binary bodies are stored as base64; bodies over
4 MiB are passed through but not saved.

The proxy stands in for the target URL: with --target https://api.example.com/v1,
calling http://localhost:4011/users forwards to https://api.example.com/v1/users
and saves the route as /users. Review the file before committing it: it holds
whatever the real API returned.`,
	Args: cobra.NoArgs,
	RunE: func(cmd *cobra.Command, args []string) error {
		rec, err := record.New(recordTarget, recordOut)
		if err != nil {
			return err
		}
		rec.Logf = func(format string, a ...any) {
			plain("%s %s", utils.Colorize(utils.ColorGray, time.Now().Format("15:04:05")), fmt.Sprintf(format, a...))
		}
		ln, err := net.Listen("tcp", net.JoinHostPort(recordHost, strconv.Itoa(recordPort)))
		if err != nil {
			return err
		}
		hs := &http.Server{Handler: rec.Handler(), ReadHeaderTimeout: 10 * time.Second}
		success("Recording %s into %s", recordTarget, recordOut)
		plain("   Proxy  %s", utils.Colorize(utils.ColorCyan, "http://"+displayAddr(ln.Addr())))
		plain("   Stop with Ctrl+C, then: mockpit run %s", recordOut)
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
			sctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			_ = hs.Shutdown(sctx)
		}
		return nil
	},
}

func init() {
	recordCmd.Flags().StringVarP(&recordTarget, "target", "t", "", "the real API's base URL (required)")
	recordCmd.Flags().StringVarP(&recordOut, "output", "o", "recorded.yaml", "config file to add routes to (created if missing)")
	recordCmd.Flags().IntVarP(&recordPort, "port", "p", 4011, "port for the recording proxy")
	recordCmd.Flags().StringVar(&recordHost, "host", "127.0.0.1", "host for the recording proxy")
	_ = recordCmd.MarkFlagRequired("target")
	rootCmd.AddCommand(recordCmd)
}
