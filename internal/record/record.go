// Package record proxies a real API and saves what it answers as mockpit
// routes, so a mock can start from real traffic.
package record

import (
	"bytes"
	"compress/gzip"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strings"
	"sync"
	"unicode/utf8"

	"github.com/MayR-Labs/mockpit-go/internal/config"
)

// MaxBody is the largest response body recorded (larger ones are skipped)
const MaxBody = 4 << 20

// keptHeaders are response headers worth replaying; the rest (dates,
// lengths, cookies set by the real backend's infrastructure) are dropped
var keptHeaders = []string{"Cache-Control", "Content-Disposition", "ETag", "Link", "Location", "X-Total-Count"}

// Recorder is a reverse proxy that writes each answer into a config file
type Recorder struct {
	target *url.URL
	path   string
	mu     sync.Mutex
	file   *config.File
	Logf   func(format string, a ...any)
}

// New loads (or starts) the output file and returns the recorder
func New(target, out string) (*Recorder, error) {
	u, err := url.Parse(target)
	if err != nil || u.Host == "" || (u.Scheme != "http" && u.Scheme != "https") {
		return nil, fmt.Errorf("target %q is not an http(s) URL", target)
	}
	f := &config.File{Schema: config.SchemaURL, Version: 1}
	if _, err := os.Stat(out); out != "" && err == nil {
		d, err := config.ReadDoc(out)
		if err != nil {
			return nil, err
		}
		f = d.File
	}
	return &Recorder{target: u, path: out, file: f, Logf: func(string, ...any) {}}, nil
}

// Target is the recorded API's URL
func (rec *Recorder) Target() string { return rec.target.String() }

// Handler returns the proxy
func (rec *Recorder) Handler() http.Handler {
	return &httputil.ReverseProxy{
		Rewrite: func(pr *httputil.ProxyRequest) {
			pr.SetURL(rec.target)
			pr.Out.Header.Del("Accept-Encoding") // let the transport handle gzip so bodies are readable
		},
		ModifyResponse: rec.capture,
	}
}

var slug = regexp.MustCompile(`[^a-z0-9]+`)

func (rec *Recorder) capture(res *http.Response) error {
	orig := res.Body
	body, err := io.ReadAll(io.LimitReader(orig, MaxBody+1))
	if err != nil {
		return err
	}
	if len(body) > MaxBody {
		rec.Logf("skipped %s %s: body over %d bytes", res.Request.Method, res.Request.URL.Path, MaxBody)
		res.Body = struct {
			io.Reader
			io.Closer
		}{io.MultiReader(bytes.NewReader(body), orig), orig}
		return nil
	}
	orig.Close()
	res.Body = io.NopCloser(bytes.NewReader(body))
	if res.Header.Get("Content-Encoding") == "gzip" { // the server compressed anyway
		if zr, err := gzip.NewReader(bytes.NewReader(body)); err == nil {
			if plain, err := io.ReadAll(zr); err == nil {
				body = plain
			}
		}
	}
	r := rec.route(res, body)
	rec.mu.Lock()
	defer rec.mu.Unlock()
	replaced := false
	for i, old := range rec.file.Routes {
		if old.ID == r.ID {
			rec.file.Routes[i], replaced = r, true
		}
	}
	if !replaced {
		rec.file.Routes = append(rec.file.Routes, r)
	}
	if err := config.Save(rec.path, rec.file); err != nil {
		rec.Logf("could not save %s: %v", rec.path, err)
		return nil
	}
	verb := "recorded"
	if replaced {
		verb = "updated"
	}
	shown := r.Path
	if q := res.Request.URL.RawQuery; q != "" {
		shown += "?" + q
	}
	rec.Logf("%s %s %s → %d as %s", verb, res.Request.Method, shown, res.StatusCode, r.ID)
	return nil
}

func (rec *Recorder) route(res *http.Response, body []byte) *config.Route {
	req := res.Request
	path := strings.TrimPrefix(req.URL.Path, strings.TrimRight(rec.target.Path, "/"))
	if path == "" {
		path = "/"
	}
	r := &config.Route{Method: req.Method, Path: path}
	if r.Method == http.MethodGet {
		r.Method = ""
	}
	id := strings.ToLower(req.Method) + "-" + path
	if q := req.URL.Query(); len(q) > 0 {
		r.Match = &config.Match{Query: map[string]any{}}
		keys := make([]string, 0, len(q))
		for k := range q {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			r.Match.Query[k] = q.Get(k)
			id += "-" + k + "-" + q.Get(k)
		}
	}
	r.ID = strings.Trim(slug.ReplaceAllString(strings.ToLower(id), "-"), "-")
	resp := &config.Response{Status: res.StatusCode}
	for _, h := range keptHeaders {
		if v := res.Header.Get(h); v != "" {
			if resp.Headers == nil {
				resp.Headers = map[string]string{}
			}
			resp.Headers[h] = v
		}
	}
	ct := res.Header.Get("Content-Type")
	mt, _, _ := mime.ParseMediaType(ct)
	switch {
	case len(body) == 0:
	case (mt == "application/json" || strings.HasSuffix(mt, "+json")) && json.Valid(body):
		var buf bytes.Buffer
		if json.Compact(&buf, body) == nil {
			resp.JSON = buf.Bytes()
		}
		if mt != "application/json" {
			resp.ContentType = ct
		}
	case utf8.Valid(body):
		resp.Body, resp.ContentType = string(body), ct
		resp.NoTemplate = bytes.Contains(body, []byte("{{"))
	default:
		resp.Base64, resp.ContentType = base64.StdEncoding.EncodeToString(body), ct
	}
	r.Responses = []*config.Response{resp}
	return r
}
