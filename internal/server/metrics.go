package server

import (
	"encoding/json"
	"fmt"
	"net/http"
	"sort"
	"strings"
	"sync"
	"sync/atomic"
	"time"
)

var buckets = []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10}

type counterKey struct{ kind, route, class string }

// metrics counts requests for /__metrics (Prometheus text format)
type metrics struct {
	mu     sync.Mutex
	counts map[counterKey]uint64
	hist   []uint64 // cumulative per bucket, then +Inf
	sum    float64
	n      uint64
	pruned atomic.Int64
}

func newMetrics() *metrics {
	return &metrics{counts: map[counterKey]uint64{}, hist: make([]uint64, len(buckets)+1)}
}

func (m *metrics) observe(kind, route string, status int, d time.Duration) {
	sec := d.Seconds()
	m.mu.Lock()
	defer m.mu.Unlock()
	m.counts[counterKey{kind, route, fmt.Sprintf("%dxx", status/100)}]++
	for i, b := range buckets {
		if sec <= b {
			m.hist[i]++
		}
	}
	m.hist[len(buckets)]++
	m.sum += sec
	m.n++
}

func (s *Server) serveMetrics(w http.ResponseWriter, r *http.Request) {
	if c := s.Set().Server.Metrics; c != nil && c.Token != "" && r.Header.Get("Authorization") != "Bearer "+c.Token {
		w.Header().Set("WWW-Authenticate", `Bearer realm="mockpit metrics"`)
		http.Error(w, "unauthorized", http.StatusUnauthorized)
		return
	}
	m := s.metrics
	var b strings.Builder
	b.WriteString("# HELP mockpit_up 1 while mockpit is serving.\n# TYPE mockpit_up gauge\nmockpit_up 1\n")
	fmt.Fprintf(&b, "# HELP mockpit_uptime_seconds Seconds since mockpit started.\n# TYPE mockpit_uptime_seconds gauge\nmockpit_uptime_seconds %.0f\n", time.Since(s.started).Seconds())
	fmt.Fprintf(&b, "# HELP mockpit_endpoints Endpoints being served.\n# TYPE mockpit_endpoints gauge\nmockpit_endpoints %d\n", len(s.Engine().Routes()))
	fmt.Fprintf(&b, "# HELP mockpit_history_pruned_total History entries deleted by auto-prune.\n# TYPE mockpit_history_pruned_total counter\nmockpit_history_pruned_total %d\n", m.pruned.Load())
	m.mu.Lock()
	keys := make([]counterKey, 0, len(m.counts))
	for k := range m.counts {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		a, c := keys[i], keys[j]
		return a.kind+a.route+a.class < c.kind+c.route+c.class
	})
	b.WriteString("# HELP mockpit_requests_total Requests answered, by kind, route and status class.\n# TYPE mockpit_requests_total counter\n")
	for _, k := range keys {
		fmt.Fprintf(&b, "mockpit_requests_total{kind=%s,route=%s,status=%s} %d\n", q(k.kind), q(k.route), q(k.class), m.counts[k])
	}
	b.WriteString("# HELP mockpit_request_duration_seconds Time to answer a request.\n# TYPE mockpit_request_duration_seconds histogram\n")
	for i, bk := range buckets {
		fmt.Fprintf(&b, "mockpit_request_duration_seconds_bucket{le=\"%g\"} %d\n", bk, m.hist[i])
	}
	fmt.Fprintf(&b, "mockpit_request_duration_seconds_bucket{le=\"+Inf\"} %d\nmockpit_request_duration_seconds_sum %g\nmockpit_request_duration_seconds_count %d\n", m.hist[len(buckets)], m.sum, m.n)
	m.mu.Unlock()
	w.Header().Set("Content-Type", "text/plain; version=0.0.4; charset=utf-8")
	_, _ = w.Write([]byte(b.String()))
}

func q(s string) string { b, _ := json.Marshal(s); return string(b) }

// health answers /__health for load balancers and uptime checks
func (s *Server) health(w http.ResponseWriter) {
	db, status, code := "off", "ok", http.StatusOK
	if s.History != nil {
		db = s.History.Kind()
		if _, err := s.History.Setting("health"); err != nil {
			db, status, code = "error: "+err.Error(), "degraded", http.StatusServiceUnavailable
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(code)
	_ = json.NewEncoder(w).Encode(map[string]any{
		"status": status, "version": s.opts.Version, "uptimeSeconds": int(time.Since(s.started).Seconds()),
		"endpoints": len(s.Engine().Routes()), "database": db, "readOnly": s.opts.ReadOnly,
	})
}
