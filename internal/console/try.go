package console

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/mock"
)

// tryMaxBody caps the response body sent back to the playground
const tryMaxBody = 2 << 20

type tryRequest struct {
	Method  string            `json:"method"`
	Path    string            `json:"path"` // with the base path and query, e.g. /api/users/7?x=1
	Headers map[string]string `json:"headers"`
	Body    string            `json:"body"`
}

type tryResponse struct {
	Status     int                 `json:"status"`
	StatusText string              `json:"statusText"`
	Headers    map[string][]string `json:"headers"`
	Body       string              `json:"body"`
	Base64     bool                `json:"base64,omitempty"`
	Size       int                 `json:"size"`
	Truncated  bool                `json:"truncated,omitempty"`
	Ms         float64             `json:"ms"`
	Kind       string              `json:"kind"`
	Route      string              `json:"route,omitempty"`
	Response   string              `json:"response,omitempty"`
	Dropped    bool                `json:"dropped,omitempty"`
}

// try sends a request through the mock without the server around it: the
// playground's calls run every route control (auth, validation, delays,
// chaos, webhooks, resource changes) but stay out of the history, the
// metrics and the request log
func (c *Console) try(w http.ResponseWriter, r *http.Request) {
	var in tryRequest
	if err := json.NewDecoder(io.LimitReader(r.Body, 8<<20)).Decode(&in); err != nil {
		fail(w, http.StatusBadRequest, "bad_request", "send {method, path, headers, body}")
		return
	}
	in.Method = strings.ToUpper(strings.TrimSpace(in.Method))
	if in.Method == "" {
		in.Method = http.MethodGet
	}
	srv := c.srv.Set().Server
	path := in.Path
	if !strings.HasPrefix(path, "/") {
		path = "/" + path
	}
	bare, _, _ := strings.Cut(path, "?")
	for _, p := range []string{config.ReservedPrefix, srv.ConsolePath(), srv.DocsPath()} {
		if strings.HasPrefix(bare, strings.TrimSuffix(p, "/")) {
			fail(w, http.StatusBadRequest, "bad_path", "the playground only calls the mock API, not "+p)
			return
		}
	}
	req, err := http.NewRequestWithContext(r.Context(), in.Method, path, strings.NewReader(in.Body))
	if err != nil {
		fail(w, http.StatusBadRequest, "bad_request", err.Error())
		return
	}
	for k, v := range in.Headers {
		if k = strings.TrimSpace(k); k != "" {
			req.Header.Set(k, v)
		}
	}
	req.Host = r.Host
	if h := req.Header.Get("Host"); h != "" {
		req.Host = h
	}
	req.RemoteAddr = r.RemoteAddr
	req, meta := mock.WithMeta(req)

	rec := httptest.NewRecorder()
	start := time.Now()
	dropped := serveCatching(c.srv.Engine(), rec, req)
	out := tryResponse{
		Ms:       float64(time.Since(start).Microseconds()) / 1000,
		Kind:     meta.Kind,
		Route:    meta.Route,
		Response: meta.Response,
		Dropped:  dropped,
	}
	if !dropped {
		res := rec.Result()
		out.Status, out.StatusText = res.StatusCode, http.StatusText(res.StatusCode)
		out.Headers = res.Header
		body := rec.Body.Bytes()
		out.Size = len(body)
		if len(body) > tryMaxBody {
			body, out.Truncated = body[:tryMaxBody], true
		}
		if utf8.Valid(body) && !bytes.ContainsRune(body, 0) {
			out.Body = string(body)
		} else {
			out.Body, out.Base64 = base64.StdEncoding.EncodeToString(body), true
		}
	}
	writeJSON(w, http.StatusOK, out)
}

// serveCatching runs the engine and reports a dropped connection (chaos
// "drop" aborts the handler when it can't close a real connection)
func serveCatching(h http.Handler, w http.ResponseWriter, r *http.Request) (dropped bool) {
	defer func() {
		if v := recover(); v != nil {
			if err, ok := v.(error); ok && errors.Is(err, http.ErrAbortHandler) {
				dropped = true
				return
			}
			panic(v)
		}
	}()
	h.ServeHTTP(w, r)
	return false
}
