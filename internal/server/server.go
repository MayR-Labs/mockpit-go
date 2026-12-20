// Package server runs mockpit: it serves the mock engine, reloads it when
// the config files change, records history and mounts the console.
package server

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/fake"
	"github.com/MayR-Labs/mockpit-go/internal/history"
	"github.com/MayR-Labs/mockpit-go/internal/mock"
	"github.com/MayR-Labs/mockpit-go/internal/record"
	"github.com/MayR-Labs/mockpit-go/internal/utils"
)

// Options configure a Server
type Options struct {
	Paths     []string
	Log       io.Writer
	Quiet     bool // don't log requests
	NoHistory bool
	DB        string // database path or URL (default .mockpit/db.sqlite)
	ReadOnly  bool   // the console can't change the config or data files
	PruneDays int    // delete history older than this (overrides the config)
	Record    string // save proxied answers as routes in this file
	Version   string
}

// Server is the live mockpit server
type Server struct {
	opts    Options
	engine  atomic.Pointer[mock.Engine]
	set     atomic.Pointer[config.Set]
	reload  sync.Mutex
	snap    map[string]string
	History history.Store // nil when no database is open
	hist    chan *history.Entry
	done    chan struct{}
	stop    chan struct{}
	rec     *record.Recorder
	metrics *metrics
	started time.Time

	// Console serves the console path, Docs the docs path; set by the
	// caller before serving
	Console http.Handler
	Docs    http.Handler
}

// New loads the config, builds the first engine and opens the database
func New(opts Options) (*Server, error) {
	if opts.Log == nil {
		opts.Log = io.Discard
	}
	s := &Server{opts: opts, metrics: newMetrics(), started: time.Now(), stop: make(chan struct{})}
	if opts.Record != "" {
		if err := s.prepareRecord(); err != nil {
			return nil, err
		}
	}
	if err := s.Reload(); err != nil {
		return nil, err
	}
	set := s.Set()
	srv := set.Server
	recordHistory := !opts.NoHistory && srv.HistoryEnabled()
	if recordHistory || srv.PasswordAuth() || srv.DocsAccess() == "password" || opts.DB != "" {
		dsn := opts.DB
		if dsn == "" {
			if err := EnsureStateDir(set.StateDir()); err != nil {
				return nil, err
			}
			dsn = set.HistoryPath()
		}
		keep := 0
		if srv.History != nil {
			keep = srv.History.Keep
		}
		st, err := history.Open(dsn, keep)
		if err != nil {
			return nil, err
		}
		s.History = st
	}
	if recordHistory && s.History != nil {
		s.hist = make(chan *history.Entry, 1024)
		s.done = make(chan struct{})
		go s.writeHistory()
	}
	if days := s.PruneDays(); days > 0 && s.History != nil {
		go s.pruneLoop(days)
	}
	return s, nil
}

// ReadOnly reports whether config changes from the console are refused
func (s *Server) ReadOnly() bool { return s.opts.ReadOnly }

// Version is the mockpit version
func (s *Server) Version() string { return s.opts.Version }

// PruneDays is how many days of history are kept (0: no age limit)
func (s *Server) PruneDays() int {
	if s.opts.PruneDays > 0 {
		return s.opts.PruneDays
	}
	if h := s.Set().Server.History; h != nil {
		return h.PruneDays
	}
	return 0
}

// pruneLoop deletes old history now and then hourly
func (s *Server) pruneLoop(days int) {
	t := time.NewTicker(time.Hour)
	defer t.Stop()
	for {
		n, err := s.History.Prune(time.Now().AddDate(0, 0, -days))
		if err != nil {
			fmt.Fprintf(s.opts.Log, "%s\n", utils.Colorize(utils.ColorRed, "prune: "+err.Error()))
		} else if n > 0 {
			s.metrics.pruned.Add(n)
			if !s.opts.Quiet {
				s.Logf("Pruned %d history entries older than %d day(s)", n, days)
			}
		}
		select {
		case <-s.stop:
			return
		case <-t.C:
		}
	}
}

// prepareRecord makes sure the record file exists and is served, so what
// is recorded answers the next identical request
func (s *Server) prepareRecord() error {
	out := s.opts.Record
	if !utils.FileExists(out) {
		data, err := config.Encode(&config.File{Schema: config.SchemaURL, Version: 1}, config.FormatOf(out))
		if err != nil {
			return err
		}
		if err := utils.WriteFileAtomic(out, data, 0o644); err != nil {
			return err
		}
	}
	paths := s.opts.Paths
	if len(paths) == 0 {
		for _, n := range config.DefaultNames {
			if utils.FileExists(n) {
				paths = []string{n}
				break
			}
		}
	}
	for _, p := range paths {
		if a, b := absPath(p), absPath(out); a == b {
			return nil
		}
	}
	s.opts.Paths = append(paths, out)
	return nil
}

func absPath(p string) string {
	a, err := filepath.Abs(p)
	if err != nil {
		return p
	}
	return a
}

// StateGitignore is .mockpit/.gitignore: the history database stays local,
// everything else in .mockpit/ (the data folder) is committed
const StateGitignore = "# mockpit: the request history database is local. Commit everything else here.\n" +
	config.HistoryFile + "\n" + config.HistoryFile + "-*\n"

// v0.1.0 kept the database as history.db and ignored the whole folder
const oldStateGitignore = "# mockpit's local state (request history). Never commit it.\n*\n"

// EnsureStateDir creates .mockpit/ with its .gitignore, and moves a v0.1.0
// state folder to the current layout
func EnsureStateDir(dir string) error {
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	gi := filepath.Join(dir, ".gitignore")
	if old, err := os.ReadFile(gi); err == nil && string(old) != oldStateGitignore {
		return nil // the user's own, or already current
	}
	db := filepath.Join(dir, config.HistoryFile)
	if !utils.FileExists(db) && utils.FileExists(filepath.Join(dir, "history.db")) {
		for _, suffix := range []string{"", "-wal", "-shm"} {
			if err := os.Rename(filepath.Join(dir, "history.db"+suffix), db+suffix); err != nil && !errors.Is(err, os.ErrNotExist) {
				return err
			}
		}
	}
	_ = os.Remove(filepath.Join(dir, "gitignore-asked"))
	return utils.WriteFileAtomic(gi, []byte(StateGitignore), 0o644)
}

// Close flushes and closes the database
func (s *Server) Close() error {
	close(s.stop)
	if s.History == nil {
		return nil
	}
	if s.hist != nil {
		close(s.hist)
		<-s.done
	}
	return s.History.Close()
}

func (s *Server) writeHistory() {
	defer close(s.done)
	for e := range s.hist {
		if err := s.History.Add(e); err != nil {
			fmt.Fprintf(s.opts.Log, "%s\n", utils.Colorize(utils.ColorRed, "history: "+err.Error()))
		}
	}
}

// Reload reads the files again and swaps in a new engine. On error the
// running engine stays.
func (s *Server) Reload() error {
	s.reload.Lock()
	defer s.reload.Unlock()
	paths := s.opts.Paths
	set, err := config.Load(paths)
	if err != nil {
		s.snap = s.snapshot(nil, nil) // don't retry until something changes
		return err
	}
	e, err := mock.New(set)
	if err != nil {
		s.snap = s.snapshot(set, nil)
		return err
	}
	e.CarryState(s.engine.Load())
	if set.Server.FakeSeed != nil {
		fake.Seed(*set.Server.FakeSeed)
	}
	if s.opts.Record != "" {
		if set.Server.Proxy == nil {
			return errors.New("--record needs server.proxy.target: the API to record")
		}
		if s.rec == nil || s.rec.Target() != set.Server.Proxy.Target {
			rec, err := record.New(set.Server.Proxy.Target, s.opts.Record)
			if err != nil {
				return err
			}
			rec.Logf = func(format string, a ...any) { s.Logf("record: "+format, a...) }
			s.rec = rec
		}
		e.SetProxy(s.rec.Handler())
	}
	s.set.Store(set)
	s.engine.Store(e)
	s.snap = s.snapshot(set, e)
	return nil
}

// Set returns the loaded config
func (s *Server) Set() *config.Set { return s.set.Load() }

// Engine returns the running engine
func (s *Server) Engine() *mock.Engine { return s.engine.Load() }

// snapshot records size and modification time of every file the config
// depends on: the named files, included files (globs are expanded again, so
// new matches count) and data files read while compiling
func (s *Server) snapshot(set *config.Set, e *mock.Engine) map[string]string {
	files := map[string]bool{}
	for _, p := range s.opts.Paths {
		files[p] = true
	}
	if len(s.opts.Paths) == 0 {
		for _, n := range config.DefaultNames {
			files[n] = true
		}
	}
	cur := s.set.Load()
	if set == nil {
		set = cur
	}
	if set != nil {
		for _, d := range set.Docs {
			files[d.Path] = true
			for _, inc := range d.File.Include {
				pattern := inc
				if !filepath.IsAbs(pattern) {
					pattern = filepath.Join(filepath.Dir(d.Path), inc)
				}
				matches, _ := filepath.Glob(pattern)
				for _, m := range matches {
					files[m] = true
				}
				files["glob:"+pattern] = true
			}
		}
	}
	if e == nil {
		e = s.engine.Load()
	}
	if e != nil {
		for _, d := range e.Deps() {
			files[d] = true
		}
	}
	snap := map[string]string{}
	for f := range files {
		if strings.HasPrefix(f, "glob:") {
			m, _ := filepath.Glob(f[5:])
			sort.Strings(m)
			snap[f] = strings.Join(m, "\x00")
			continue
		}
		if st, err := os.Stat(f); err == nil {
			snap[f] = fmt.Sprintf("%d/%d", st.Size(), st.ModTime().UnixNano())
		} else {
			snap[f] = "missing"
		}
	}
	return snap
}

func (s *Server) changed() bool {
	s.reload.Lock()
	old := s.snap
	s.reload.Unlock()
	now := s.snapshot(nil, nil)
	if len(now) != len(old) {
		return true
	}
	for k, v := range now {
		if old[k] != v {
			return true
		}
	}
	return false
}

// Watch polls the config files and reloads when one changes. Polling works
// the same everywhere and copes with editors that save by renaming.
func (s *Server) Watch(ctx context.Context, every time.Duration, report func(error)) {
	t := time.NewTicker(every)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			if s.changed() {
				report(s.Reload())
			}
		}
	}
}

// ServeHTTP dispatches: the console path goes to the console, other /__
// paths are reserved, the rest is the mock API
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	r, meta := mock.WithMeta(r)
	set := s.Set()
	srv := set.Server
	if cp := srv.ConsolePath(); s.Console != nil && srv.ConsoleEnabled() && under(r.URL.Path, cp) {
		if !isLoopback(r.RemoteAddr) && !srv.PasswordAuth() && (srv.Console == nil || !srv.Console.Remote) {
			http.Error(w, "the mockpit console only answers this machine (set server.console.auth: password for team access)", http.StatusForbidden)
			return
		}
		s.Console.ServeHTTP(w, r)
		return
	}
	switch {
	case r.URL.Path == "/__health":
		s.health(w)
		return
	case r.URL.Path == "/__metrics" && srv.MetricsEnabled():
		s.serveMetrics(w, r)
		return
	case s.Docs != nil && srv.DocsAccess() != "off" && under(r.URL.Path, srv.DocsPath()):
		s.Docs.ServeHTTP(w, r)
		return
	}
	maxBody := 64 << 10
	if h := set.Server.History; h != nil && h.MaxBodyBytes > 0 {
		maxBody = h.MaxBodyBytes
	}
	rec := &recorder{ResponseWriter: w, status: http.StatusOK, maxBody: maxBody}
	var reqBody *capture
	if s.hist != nil && r.Body != nil {
		reqBody = &capture{r: r.Body, max: maxBody}
		r.Body = reqBody
	}
	defer func() {
		d := time.Since(start)
		s.metrics.observe(meta.Kind, meta.Route, rec.status, d)
		if !s.opts.Quiet {
			s.logLine(r, rec, meta, d)
		}
		if s.hist != nil {
			e := &history.Entry{Time: start, Method: r.Method, Path: r.URL.Path, Query: r.URL.RawQuery, Status: rec.status,
				DurationMs: float64(d.Microseconds()) / 1000, Kind: meta.Kind, Route: meta.Route, Response: meta.Response,
				RemoteIP: hostOf(r.RemoteAddr), ReqHeaders: r.Header.Clone(), ResHeaders: rec.Header().Clone(), ResBody: rec.body, ResSize: rec.size}
			if reqBody != nil {
				e.ReqBody, e.ReqSize = reqBody.buf.Bytes(), reqBody.n
			}
			select {
			case s.hist <- e:
			default: // the writer is behind: drop rather than slow the mock down
			}
		}
	}()
	if strings.HasPrefix(r.URL.Path, config.ReservedPrefix) {
		meta.Kind = "reserved"
		http.Error(rec, "404 page not found: "+config.ReservedPrefix+" paths are reserved for mockpit", http.StatusNotFound)
		return
	}
	s.Engine().ServeHTTP(rec, r)
}

func (s *Server) logLine(r *http.Request, rec *recorder, meta *mock.Meta, d time.Duration) {
	color := utils.ColorGreen
	switch {
	case rec.status >= 500:
		color = utils.ColorRed
	case rec.status >= 400:
		color = utils.ColorYellow
	case rec.status >= 300:
		color = utils.ColorCyan
	}
	what := meta.Kind
	if meta.Route != "" {
		what = meta.Route
		if meta.Response != "" {
			what += " › " + meta.Response
		}
	}
	fmt.Fprintf(s.opts.Log, "%s %-6s %s %s %s\n",
		utils.Colorize(utils.ColorGray, time.Now().Format("15:04:05")),
		r.Method, r.URL.RequestURI(),
		utils.Colorize(color, fmt.Sprint(rec.status)),
		utils.Colorize(utils.ColorGray, fmt.Sprintf("%s %.1fms", what, float64(d.Microseconds())/1000)))
}

func under(p, prefix string) bool { return p == prefix || strings.HasPrefix(p, prefix+"/") }

func hostOf(addr string) string {
	if h, _, err := net.SplitHostPort(addr); err == nil {
		return h
	}
	return addr
}

func isLoopback(addr string) bool {
	ip := net.ParseIP(hostOf(addr))
	return ip != nil && ip.IsLoopback()
}

// capture keeps the first max bytes of a request body as it is read
type capture struct {
	r   io.ReadCloser
	buf bytes.Buffer
	n   int
	max int
}

func (c *capture) Read(p []byte) (int, error) {
	n, err := c.r.Read(p)
	if room := c.max - c.buf.Len(); room > 0 {
		c.buf.Write(p[:min(n, room)])
	}
	c.n += n
	return n, err
}

func (c *capture) Close() error { return c.r.Close() }

// recorder captures the status and the start of the body of a response
type recorder struct {
	http.ResponseWriter
	status  int
	wrote   bool
	size    int
	body    []byte
	maxBody int
}

func (r *recorder) WriteHeader(code int) {
	if !r.wrote {
		r.status, r.wrote = code, true
	}
	r.ResponseWriter.WriteHeader(code)
}

func (r *recorder) Write(b []byte) (int, error) {
	r.wrote = true
	if room := r.maxBody - len(r.body); room > 0 {
		r.body = append(r.body, b[:min(room, len(b))]...)
	}
	n, err := r.ResponseWriter.Write(b)
	r.size += n
	return n, err
}

// Unwrap lets http.ResponseController reach Flush and Hijack
func (r *recorder) Unwrap() http.ResponseWriter { return r.ResponseWriter }

// ReadFrom keeps io.Copy (file responses) going through Write
func (r *recorder) ReadFrom(src io.Reader) (int64, error) {
	return io.Copy(struct{ io.Writer }{r}, src)
}

// Paths returns the files named on the command line (empty: the default file)
func (s *Server) Paths() []string { return s.opts.Paths }

// Logf writes a status line to the terminal log
func (s *Server) Logf(format string, a ...any) {
	fmt.Fprintln(s.opts.Log, utils.Colorize(utils.ColorBlue, fmt.Sprintf(format, a...)))
}
