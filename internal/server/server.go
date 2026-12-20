// Package server runs mockpit: it serves the mock engine, reloads it when
// the config files change, records history and mounts the console.
package server

import (
	"fmt"
	"io"
	"net/http"
	"strings"
	"sync/atomic"
	"time"

	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/mock"
	"github.com/MayR-Labs/mockpit-go/internal/utils"
)

// Server is the live mockpit server
type Server struct {
	paths  []string
	engine atomic.Pointer[mock.Engine]
	set    atomic.Pointer[config.Set]
	log    io.Writer
	Quiet  bool
}

// New loads the config and builds the first engine
func New(paths []string, log io.Writer) (*Server, error) {
	s := &Server{paths: paths, log: log}
	if err := s.Reload(); err != nil {
		return nil, err
	}
	return s, nil
}

// Reload reads the files again and swaps in a new engine. On error the
// running engine stays.
func (s *Server) Reload() error {
	set, err := config.Load(s.paths)
	if err != nil {
		return err
	}
	e, err := mock.New(set)
	if err != nil {
		return err
	}
	e.CarryState(s.engine.Load())
	s.set.Store(set)
	s.engine.Store(e)
	return nil
}

// Set returns the loaded config
func (s *Server) Set() *config.Set { return s.set.Load() }

// Engine returns the running engine
func (s *Server) Engine() *mock.Engine { return s.engine.Load() }

// ServeHTTP dispatches: /__ paths are mockpit's own, the rest is the mock API
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	start := time.Now()
	r, meta := mock.WithMeta(r)
	rec := &recorder{ResponseWriter: w, status: http.StatusOK}
	defer func() {
		if !s.Quiet && meta.Kind != "console" {
			s.logLine(r, rec, meta, time.Since(start))
		}
	}()
	if strings.HasPrefix(r.URL.Path, config.ReservedPrefix) {
		meta.Kind = "console"
		http.NotFound(rec, r)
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
	fmt.Fprintf(s.log, "%s %-6s %s %s %s\n",
		utils.Colorize(utils.ColorGray, time.Now().Format("15:04:05")),
		r.Method, r.URL.RequestURI(),
		utils.Colorize(color, fmt.Sprint(rec.status)),
		utils.Colorize(utils.ColorGray, fmt.Sprintf("%s %.1fms", what, float64(d.Microseconds())/1000)))
}

// recorder captures the status and body of a response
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
