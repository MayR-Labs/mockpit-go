// Package mock turns a loaded config into an http.Handler: route matching,
// response selection, templating, controls (delay, chaos, auth, validation,
// rate limits), stateful resources and the proxy for unmatched requests.
package mock

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"sync/atomic"

	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/fake"
)

// DefaultMaxBody is the largest request body read (32 MiB)
const DefaultMaxBody = 32 << 20

// Engine serves one loaded config. Build a new one on reload.
type Engine struct {
	set       *config.Set
	srv       *config.Server
	base      string
	dataDir   string
	tpl       *templates
	routes    []*route
	resources []*resource
	errs      *errorFormat
	cors      *corsPolicy
	global    *controls
	proxy     http.Handler
	maxBody   int64
	deps      []string
}

// Deps lists the data files the engine read while compiling (seed files,
// schemas), so a watcher can reload when they change
func (e *Engine) Deps() []string { return e.deps }

type route struct {
	label     string
	ref       config.RouteRef
	method    string
	pat       pattern
	match     *matcher
	strategy  string
	responses []*response
	counter   atomic.Uint64
	ctl       *controls
	valid     *validator
}

// Meta records what served a request, for the terminal log and history
type Meta struct {
	Kind     string // route, resource, proxy, cors, console, none
	Route    string
	Response string
	Doc      int
	Index    int
}

type metaKey struct{}

// WithMeta attaches an empty Meta to the request's context
func WithMeta(r *http.Request) (*http.Request, *Meta) {
	m := &Meta{Kind: "none", Doc: -1, Index: -1}
	return r.WithContext(context.WithValue(r.Context(), metaKey{}, m)), m
}

func metaFrom(ctx context.Context) *Meta {
	if m, ok := ctx.Value(metaKey{}).(*Meta); ok {
		return m
	}
	return &Meta{}
}

// New compiles a config into an engine
func New(set *config.Set) (*Engine, error) {
	srv := set.Server
	e := &Engine{set: set, srv: srv, dataDir: set.DataDir(), maxBody: DefaultMaxBody}
	if srv.MaxBodyBytes > 0 {
		e.maxBody = srv.MaxBodyBytes
	}
	if b := strings.Trim(srv.BasePath, "/"); b != "" {
		e.base = "/" + b
	}
	var err error
	if e.tpl, err = newTemplates(set.Partials); err != nil {
		return nil, err
	}
	if e.errs, err = newErrorFormat(srv.Errors, e.tpl); err != nil {
		return nil, fmt.Errorf("server.errors: %w", err)
	}
	e.cors = newCORS(srv.CORS)
	if e.global, err = e.compileControls(nil, srv.Controls); err != nil {
		return nil, fmt.Errorf("server: %w", err)
	}
	if srv.Proxy != nil {
		if e.proxy, err = newProxy(srv.Proxy); err != nil {
			return nil, fmt.Errorf("server.proxy: %w", err)
		}
	}
	for _, ref := range set.Routes {
		r := ref.Route
		if r.Disabled {
			continue
		}
		rt, err := e.compileRoute(ref)
		if err != nil {
			return nil, fmt.Errorf("%s: route %s: %w", set.Docs[ref.Doc].Path, routeLabel(r), err)
		}
		e.routes = append(e.routes, rt)
	}
	for _, ref := range set.Resources {
		if ref.Resource.Disabled {
			continue
		}
		res, err := e.newResource(ref)
		if err != nil {
			return nil, fmt.Errorf("%s: resource %s: %w", set.Docs[ref.Doc].Path, ref.Resource.Name, err)
		}
		e.resources = append(e.resources, res)
	}
	return e, nil
}

func routeLabel(r *config.Route) string {
	if r.ID != "" {
		return r.ID
	}
	return methodOf(r) + " " + r.Path
}

func methodOf(r *config.Route) string {
	m := strings.ToUpper(r.Method)
	switch m {
	case "":
		return http.MethodGet
	case "ANY":
		return "*"
	}
	return m
}

func (e *Engine) compileRoute(ref config.RouteRef) (*route, error) {
	r := ref.Route
	rt := &route{label: routeLabel(r), ref: ref, method: methodOf(r), pat: compilePattern(r.Path), strategy: r.Strategy}
	var err error
	if rt.match, err = compileMatch(r.Match); err != nil {
		return nil, fmt.Errorf("match: %w", err)
	}
	if rt.ctl, err = e.compileControls(e.global, r.Controls); err != nil {
		return nil, err
	}
	if rt.valid, err = e.compileValidate(r.Validate); err != nil {
		return nil, fmt.Errorf("validate: %w", err)
	}
	for i, cr := range r.Responses {
		resp, err := e.compileResponse(cr)
		if err != nil {
			return nil, fmt.Errorf("responses[%d]: %w", i, err)
		}
		if resp.name == "" {
			resp.name = fmt.Sprintf("#%d", i+1)
		}
		rt.responses = append(rt.responses, resp)
	}
	return rt, nil
}

// pick chooses a response; nil when none of the conditions pass
func (rt *route) pick(req *Request) *response {
	if len(rt.responses) == 0 {
		return emptyResponse
	}
	var cands []*response
	for _, r := range rt.responses {
		if r.when.ok(req) {
			cands = append(cands, r)
		}
	}
	if len(cands) == 0 {
		return nil
	}
	switch rt.strategy {
	case "sequence":
		return cands[int((rt.counter.Add(1)-1)%uint64(len(cands)))]
	case "random":
		total := 0
		for _, c := range cands {
			total += c.weight
		}
		if total <= 0 {
			return cands[fake.IntN(len(cands))]
		}
		n := fake.IntN(total)
		for _, c := range cands {
			if n < c.weight {
				return c
			}
			n -= c.weight
		}
	}
	return cands[0]
}

// Routes lists what the engine serves, in matching order
func (e *Engine) Routes() []RouteInfo {
	var out []RouteInfo
	for _, rt := range e.routes {
		out = append(out, RouteInfo{Method: rt.method, Path: e.base + rt.ref.Route.Path, Name: rt.label, Kind: "route",
			Responses: len(rt.responses), Source: e.set.Docs[rt.ref.Doc].Path, Doc: rt.ref.Doc, Index: rt.ref.Index, Controls: rt.ctl.describe()})
	}
	for _, res := range e.resources {
		out = append(out, res.info(e)...)
	}
	return out
}

// RouteInfo describes one served endpoint
type RouteInfo struct {
	Method    string `json:"method"`
	Path      string `json:"path"`
	Name      string `json:"name"`
	Kind      string `json:"kind"`
	Responses int    `json:"responses"`
	Source    string `json:"source"`
	Doc       int    `json:"doc"`
	Index     int    `json:"index"`
	Controls  string `json:"controls"`
}

func (e *Engine) stripBase(p string) (string, bool) {
	if e.base == "" {
		return p, true
	}
	if p == e.base {
		return "/", true
	}
	if strings.HasPrefix(p, e.base+"/") {
		return p[len(e.base):], true
	}
	return "", false
}

// ServeHTTP serves a mock request
func (e *Engine) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	meta := metaFrom(r.Context())
	if e.cors.apply(w, r) {
		meta.Kind = "cors"
		w.WriteHeader(http.StatusNoContent)
		return
	}
	for k, v := range e.srv.Headers {
		w.Header().Set(k, v)
	}
	path, ok := e.stripBase(r.URL.Path)
	if !ok {
		e.unmatched(w, r, nil)
		return
	}
	req, err := readRequest(r, path, e.maxBody)
	if err != nil {
		if errors.Is(err, errTooLarge) {
			e.writeError(w, r, nil, apiError{Status: http.StatusRequestEntityTooLarge, Code: "payload_too_large", Message: fmt.Sprintf("Request body is larger than %d bytes", e.maxBody)})
			return
		}
		e.writeError(w, r, nil, apiError{Status: http.StatusBadRequest, Code: "bad_request", Message: "Could not read the request body"})
		return
	}
	for _, rt := range e.routes {
		if rt.method != "*" && rt.method != r.Method && !(r.Method == http.MethodHead && rt.method == http.MethodGet) {
			continue
		}
		params, ok := rt.pat.match(path)
		if !ok {
			continue
		}
		req.Params = params
		if !rt.match.ok(req) {
			continue
		}
		resp := rt.pick(req)
		if resp == nil {
			continue
		}
		meta.Kind, meta.Route, meta.Doc, meta.Index = "route", rt.label, rt.ref.Doc, rt.ref.Index
		if e.guard(w, r, req, rt.ctl, rt.valid, resp.delay) {
			return
		}
		meta.Response = resp.name
		e.writeResponse(w, r, req, resp)
		return
	}
	for _, res := range e.resources {
		if res.serve(e, w, r, req, meta) {
			return
		}
	}
	e.unmatched(w, r, req)
}

// SetProxy replaces the handler for unmatched requests (record mode)
func (e *Engine) SetProxy(h http.Handler) { e.proxy = h }

func (e *Engine) unmatched(w http.ResponseWriter, r *http.Request, req *Request) {
	meta := metaFrom(r.Context())
	if e.proxy != nil {
		meta.Kind = "proxy"
		if req != nil {
			restoreBody(r, req.Raw)
		}
		e.proxy.ServeHTTP(w, r)
		return
	}
	e.writeError(w, r, req, apiError{Status: http.StatusNotFound, Code: "not_found", Message: fmt.Sprintf("No mock matches %s %s", r.Method, r.URL.Path)})
}

// ResetResources restores seeded collections; with names, only those.
// It reports how many were reset.
func (e *Engine) ResetResources(names ...string) int {
	n := 0
	for _, res := range e.resources {
		if len(names) == 0 || contains(names, res.cfg.Name) {
			res.reset()
			n++
		}
	}
	return n
}

// CarryState keeps the live data of resources whose definition is unchanged
// from a previous engine, so a hot reload doesn't wipe what clients created
func (e *Engine) CarryState(old *Engine) {
	if old == nil {
		return
	}
	for _, res := range e.resources {
		for _, o := range old.resources {
			if o.cfg.Name == res.cfg.Name && o.fingerprint == res.fingerprint {
				res.adopt(o)
			}
		}
	}
}

func contains(list []string, s string) bool {
	for _, v := range list {
		if v == s {
			return true
		}
	}
	return false
}
