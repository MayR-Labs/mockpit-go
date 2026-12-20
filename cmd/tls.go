package cmd

import (
	"crypto/tls"
	"errors"
	"fmt"
	"net"
	"net/http"
	"path/filepath"
	"time"

	"github.com/spf13/cobra"
	"golang.org/x/crypto/acme/autocert"

	"github.com/MayR-Labs/mockpit-go/internal/config"
)

// mergeTLS combines server.tls with the --tls-* flags (flags win); nil
// means plain HTTP
func mergeTLS(c *config.TLS, cmd *cobra.Command) *config.TLS {
	out := config.TLS{}
	if c != nil {
		out = *c
	}
	if cmd.Flags().Changed("tls-domain") {
		out.Domains = runTLS.Domains
	}
	for _, f := range []struct {
		name string
		dst  *string
		val  string
	}{{"tls-email", &out.Email, runTLS.Email}, {"tls-cert", &out.Cert, runTLS.Cert}, {"tls-key", &out.Key, runTLS.Key}} {
		if cmd.Flags().Changed(f.name) {
			*f.dst = f.val
		}
	}
	if len(out.Domains) == 0 && out.Cert == "" {
		return nil
	}
	return &out
}

// setupTLS returns how to serve HTTPS: with the given certificate files, or
// with certificates Let's Encrypt issues for the domains (TLS-ALPN on this
// port; port 80 also answers HTTP challenges and redirects to HTTPS)
func setupTLS(hs *http.Server, ln net.Listener, c *config.TLS, set *config.Set) (func() error, error) {
	if c.Cert != "" || c.Key != "" {
		if c.Cert == "" || c.Key == "" {
			return nil, errors.New("HTTPS with your own certificate needs both --tls-cert and --tls-key")
		}
		if _, err := tls.LoadX509KeyPair(c.Cert, c.Key); err != nil {
			return nil, fmt.Errorf("TLS certificate: %w", err)
		}
		return func() error { return hs.ServeTLS(ln, c.Cert, c.Key) }, nil
	}
	cache := c.CacheDir
	if cache == "" {
		cache = filepath.Join(set.StateDir(), "certs")
	} else if !filepath.IsAbs(cache) {
		cache = filepath.Join(set.Dir, cache)
	}
	m := &autocert.Manager{Prompt: autocert.AcceptTOS, HostPolicy: autocert.HostWhitelist(c.Domains...), Cache: autocert.DirCache(cache), Email: c.Email}
	hs.TLSConfig = m.TLSConfig()
	go func() {
		redirect := &http.Server{Addr: ":80", Handler: m.HTTPHandler(nil), ReadHeaderTimeout: 10 * time.Second}
		if err := redirect.ListenAndServe(); err != nil {
			warn("port 80 is not available (%v): certificates still renew over port 443, but HTTP won't redirect", err)
		}
	}()
	info("HTTPS for %v: certificates from Let's Encrypt are cached in %s", c.Domains, cache)
	return func() error { return hs.ServeTLS(ln, "", "") }, nil
}
