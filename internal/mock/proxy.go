package mock

import (
	"encoding/json"
	"fmt"
	"log"
	"net"
	"net/http"
	"net/http/httputil"
	"net/url"
	"time"

	"github.com/MayR-Labs/mockpit-go/internal/config"
)

// newProxy forwards requests to the target, keeping the request path
func newProxy(c *config.Proxy) (*httputil.ReverseProxy, error) {
	u, err := url.Parse(c.Target)
	if err != nil || u.Host == "" {
		return nil, fmt.Errorf("target %q is not a URL", c.Target)
	}
	timeout := 30 * time.Second
	if c.Timeout > 0 {
		timeout = time.Duration(c.Timeout) * time.Millisecond
	}
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(u)
			pr.SetXForwarded()
			for k, v := range c.Headers {
				pr.Out.Header.Set(k, v)
			}
		},
		Transport: &http.Transport{
			Proxy:                 http.ProxyFromEnvironment,
			DialContext:           (&net.Dialer{Timeout: 10 * time.Second}).DialContext,
			ResponseHeaderTimeout: timeout,
			TLSHandshakeTimeout:   10 * time.Second,
		},
		ModifyResponse: func(res *http.Response) error {
			// mockpit sets its own CORS headers
			for _, h := range []string{"Access-Control-Allow-Origin", "Access-Control-Allow-Credentials", "Access-Control-Expose-Headers"} {
				res.Header.Del(h)
			}
			return nil
		},
		ErrorHandler: func(w http.ResponseWriter, r *http.Request, err error) {
			log.Printf("proxy: %v", err)
			body, _ := json.Marshal(map[string]string{"error": "bad_gateway", "message": "The proxy target " + u.Host + " could not be reached: " + err.Error()})
			w.Header().Set("Content-Type", "application/json")
			w.WriteHeader(http.StatusBadGateway)
			_, _ = w.Write(body)
		},
	}, nil
}
