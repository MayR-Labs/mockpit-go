package mock

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/MayR-Labs/mockpit-go/internal/config"
)

type corsPolicy struct {
	on          bool
	origins     []string
	methods     string
	headers     string
	expose      string
	credentials bool
	maxAge      int
}

var defaultExpose = "Content-Disposition, Content-Range, Link, Location, Retry-After, X-Total-Count, X-RateLimit-Limit, X-RateLimit-Remaining, X-RateLimit-Reset"

func newCORS(c *config.CORS) *corsPolicy {
	p := &corsPolicy{on: true, origins: []string{"*"}, methods: "GET, POST, PUT, PATCH, DELETE, HEAD, OPTIONS", expose: defaultExpose, maxAge: 600}
	if c == nil {
		return p
	}
	if c.Enabled != nil {
		p.on = *c.Enabled
	}
	if len(c.Origins) > 0 {
		p.origins = c.Origins
	}
	if len(c.Methods) > 0 {
		p.methods = strings.Join(c.Methods, ", ")
	}
	if len(c.Headers) > 0 {
		p.headers = strings.Join(c.Headers, ", ")
	}
	if len(c.ExposeHeaders) > 0 {
		p.expose = strings.Join(c.ExposeHeaders, ", ")
	}
	p.credentials = c.Credentials
	if c.MaxAge > 0 {
		p.maxAge = c.MaxAge
	}
	return p
}

// apply sets CORS headers and reports whether r was a preflight (answered
// by the caller with 204)
func (p *corsPolicy) apply(w http.ResponseWriter, r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if !p.on || origin == "" {
		return false
	}
	allowed := ""
	for _, o := range p.origins {
		if o == "*" {
			allowed = "*"
			if p.credentials {
				allowed = origin // * isn't allowed with credentials
			}
			break
		}
		if strings.EqualFold(o, origin) {
			allowed = origin
			break
		}
	}
	if allowed == "" {
		return false
	}
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", allowed)
	if allowed != "*" {
		h.Add("Vary", "Origin")
	}
	if p.credentials {
		h.Set("Access-Control-Allow-Credentials", "true")
	}
	if r.Method == http.MethodOptions && r.Header.Get("Access-Control-Request-Method") != "" {
		h.Set("Access-Control-Allow-Methods", p.methods)
		reqHeaders := p.headers
		if reqHeaders == "" {
			reqHeaders = r.Header.Get("Access-Control-Request-Headers")
		}
		if reqHeaders != "" {
			h.Set("Access-Control-Allow-Headers", reqHeaders)
		}
		h.Set("Access-Control-Max-Age", strconv.Itoa(p.maxAge))
		return true
	}
	h.Set("Access-Control-Expose-Headers", p.expose)
	return false
}
