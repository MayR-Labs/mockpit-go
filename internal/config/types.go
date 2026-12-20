// Package config loads, validates and saves mockpit config files
// (mockpit.yaml or mockpit.json). The file is the single source of truth:
// everything mockpit serves comes from it, and the console writes back to it.
package config

import "encoding/json"

// SchemaURL is written into new files as "$schema" for editor completion
const SchemaURL = "https://raw.githubusercontent.com/MayR-Labs/mockpit-go/main/schema/mockpit.schema.json"

// File is one config file. Free-form values (JSON bodies, seeds, schemas)
// are kept as raw JSON so their key order survives a load/save round trip.
type File struct {
	Schema    string               `json:"$schema,omitempty"`
	Version   int                  `json:"version,omitempty"`
	Include   []string             `json:"include,omitempty"`
	Server    *Server              `json:"server,omitempty"`
	Templates map[string]*Response `json:"templates,omitempty"`
	Partials  map[string]string    `json:"partials,omitempty"`
	Resources []*Resource          `json:"resources,omitempty"`
	Routes    []*Route             `json:"routes,omitempty"`
}

// Server holds server-wide settings. Zero values mean "use the default".
type Server struct {
	Port         int               `json:"port,omitempty"`
	Host         string            `json:"host,omitempty"`
	BasePath     string            `json:"basePath,omitempty"`
	DataDir      string            `json:"dataDir,omitempty"`
	MaxBodyBytes int64             `json:"maxBodyBytes,omitempty"`
	Console      *Console          `json:"console,omitempty"`
	CORS         *CORS             `json:"cors,omitempty"`
	Headers      map[string]string `json:"headers,omitempty"`
	Errors       *ErrorFormat      `json:"errors,omitempty"`
	Proxy        *Proxy            `json:"proxy,omitempty"`
	History      *History          `json:"history,omitempty"`
	Controls
}

// Controls are behaviours set globally (server) and per route or resource.
// A route's value replaces the server's; auth type "none" turns auth off.
type Controls struct {
	Delay     *int       `json:"delay,omitempty"`  // milliseconds
	Jitter    *int       `json:"jitter,omitempty"` // up to this many extra milliseconds
	Auth      *Auth      `json:"auth,omitempty"`
	RateLimit *RateLimit `json:"rateLimit,omitempty"`
	Chaos     *Chaos     `json:"chaos,omitempty"`
}

// Console configures the admin console
type Console struct {
	Enabled *bool  `json:"enabled,omitempty"`
	Path    string `json:"path,omitempty"`
}

// CORS configures cross-origin headers (on by default)
type CORS struct {
	Enabled       *bool    `json:"enabled,omitempty"`
	Origins       []string `json:"origins,omitempty"`
	Methods       []string `json:"methods,omitempty"`
	Headers       []string `json:"headers,omitempty"`
	ExposeHeaders []string `json:"exposeHeaders,omitempty"`
	Credentials   bool     `json:"credentials,omitempty"`
	MaxAge        int      `json:"maxAge,omitempty"`
}

// ErrorFormat shapes the bodies mockpit writes itself (auth, validation,
// rate limit, chaos, not found)
type ErrorFormat struct {
	Format      string `json:"format,omitempty"` // simple (default), problem, custom
	Template    string `json:"template,omitempty"`
	ContentType string `json:"contentType,omitempty"`
}

// Proxy sends unmatched requests to a real API
type Proxy struct {
	Target  string            `json:"target"`
	Headers map[string]string `json:"headers,omitempty"`
	Timeout int               `json:"timeout,omitempty"` // milliseconds
}

// History configures the request/response log stored in .mockpit/
type History struct {
	Enabled      *bool `json:"enabled,omitempty"`
	MaxBodyBytes int   `json:"maxBodyBytes,omitempty"`
	Keep         int   `json:"keep,omitempty"`
}

// Auth checks credentials. Bad or missing credentials get 401; valid ones
// without the required claims or scopes get 403.
type Auth struct {
	Type        string            `json:"type"` // none, bearer, apiKey, basic, jwt
	Tokens      []string          `json:"tokens,omitempty"`
	Header      string            `json:"header,omitempty"`
	Query       string            `json:"query,omitempty"`
	Keys        []string          `json:"keys,omitempty"`
	Users       map[string]string `json:"users,omitempty"`
	Realm       string            `json:"realm,omitempty"`
	Secret      string            `json:"secret,omitempty"`
	Issuer      string            `json:"issuer,omitempty"`
	Audience    string            `json:"audience,omitempty"`
	Claims      map[string]any    `json:"claims,omitempty"`
	Scopes      []string          `json:"scopes,omitempty"`
	AllowExpiry bool              `json:"allowExpired,omitempty"`
}

// RateLimit allows Limit requests per Window for each client
type RateLimit struct {
	Limit  int    `json:"limit"`
	Window string `json:"window,omitempty"` // Go duration, default 1m
	By     string `json:"by,omitempty"`     // ip (default), global, header:<Name>
}

// Chaos injects failures, forced or with a probability from 0 to 1
type Chaos struct {
	Force       string  `json:"force,omitempty"` // error, timeout, drop
	ErrorRate   float64 `json:"errorRate,omitempty"`
	Status      int     `json:"status,omitempty"` // default 500
	TimeoutRate float64 `json:"timeoutRate,omitempty"`
	Timeout     int     `json:"timeout,omitempty"` // milliseconds before the 504, default 30000
	DropRate    float64 `json:"dropRate,omitempty"`
}

// Route is a method and path with its responses
type Route struct {
	ID          string      `json:"id,omitempty"`
	Description string      `json:"description,omitempty"`
	Disabled    bool        `json:"disabled,omitempty"`
	Method      string      `json:"method,omitempty"` // default GET; * or ANY for any
	Path        string      `json:"path"`
	Match       *Match      `json:"match,omitempty"`
	Strategy    string      `json:"strategy,omitempty"` // first (default), sequence, random
	Validate    *Validate   `json:"validate,omitempty"`
	Responses   []*Response `json:"responses,omitempty"`
	Controls
}

// Match lists conditions on a request. Each value is a literal (equals), a
// list (one of) or an operator object such as {"regex": "^a"}.
type Match struct {
	Params  map[string]any `json:"params,omitempty"`
	Query   map[string]any `json:"query,omitempty"`
	Headers map[string]any `json:"headers,omitempty"`
	Cookies map[string]any `json:"cookies,omitempty"`
	Body    map[string]any `json:"body,omitempty"` // JSON paths such as user.email or items.0.id
	Form    map[string]any `json:"form,omitempty"`
	Text    any            `json:"text,omitempty"` // the raw body as text
}

// Response is one possible answer for a route, or a named template
type Response struct {
	Name        string            `json:"name,omitempty"`
	Use         string            `json:"use,omitempty"` // a named template to start from
	When        *Match            `json:"when,omitempty"`
	Weight      int               `json:"weight,omitempty"`
	Status      int               `json:"status,omitempty"`
	Headers     map[string]string `json:"headers,omitempty"`
	Cookies     []Cookie          `json:"cookies,omitempty"`
	ContentType string            `json:"contentType,omitempty"`
	JSON        json.RawMessage   `json:"json,omitempty"`
	Text        string            `json:"text,omitempty"`
	HTML        string            `json:"html,omitempty"`
	XML         string            `json:"xml,omitempty"`
	Body        string            `json:"body,omitempty"`
	Base64      string            `json:"base64,omitempty"`
	File        string            `json:"file,omitempty"` // path inside the data folder
	Download    bool              `json:"download,omitempty"`
	Filename    string            `json:"filename,omitempty"`
	Redirect    string            `json:"redirect,omitempty"`
	Delay       *int              `json:"delay,omitempty"`
	NoTemplate  bool              `json:"noTemplate,omitempty"`
}

// Cookie is set on a response
type Cookie struct {
	Name     string `json:"name"`
	Value    string `json:"value"`
	Path     string `json:"path,omitempty"`
	Domain   string `json:"domain,omitempty"`
	MaxAge   int    `json:"maxAge,omitempty"`
	HTTPOnly bool   `json:"httpOnly,omitempty"`
	Secure   bool   `json:"secure,omitempty"`
	SameSite string `json:"sameSite,omitempty"` // lax, strict, none
}

// Validate checks requests against JSON Schemas. Each schema is inline or
// a path to a JSON file in the data folder.
type Validate struct {
	Body    json.RawMessage `json:"body,omitempty"`
	Query   json.RawMessage `json:"query,omitempty"`
	Headers json.RawMessage `json:"headers,omitempty"`
	Status  int             `json:"status,omitempty"` // default 422
}

// Resource is a seeded collection served with full CRUD
type Resource struct {
	Name     string          `json:"name"`
	Path     string          `json:"path"`
	IDField  string          `json:"idField,omitempty"`
	IDType   string          `json:"idType,omitempty"` // int or uuid; inferred from the seed
	Seed     json.RawMessage `json:"seed,omitempty"`
	SeedFile string          `json:"seedFile,omitempty"`
	Envelope bool            `json:"envelope,omitempty"`
	Disabled bool            `json:"disabled,omitempty"`
	Controls
}

// Defaults
const (
	DefaultPort        = 4010
	DefaultHost        = "127.0.0.1"
	DefaultConsolePath = "/__console"
	DefaultDataDir     = ".mockpit/data"
	ReservedPrefix     = "/__"
)

// ConsoleEnabled reports whether the console is served
func (s *Server) ConsoleEnabled() bool {
	return s == nil || s.Console == nil || s.Console.Enabled == nil || *s.Console.Enabled
}

// ConsolePath returns the console mount path
func (s *Server) ConsolePath() string {
	if s != nil && s.Console != nil && s.Console.Path != "" {
		return "/" + trimSlashes(s.Console.Path)
	}
	return DefaultConsolePath
}

// HistoryEnabled reports whether requests are stored
func (s *Server) HistoryEnabled() bool {
	return s == nil || s.History == nil || s.History.Enabled == nil || *s.History.Enabled
}

// Addr returns host and port with defaults applied
func (s *Server) Addr() (string, int) {
	host, port := DefaultHost, DefaultPort
	if s != nil && s.Host != "" {
		host = s.Host
	}
	if s != nil && s.Port != 0 {
		port = s.Port
	}
	return host, port
}

func trimSlashes(p string) string {
	for len(p) > 0 && p[0] == '/' {
		p = p[1:]
	}
	for len(p) > 0 && p[len(p)-1] == '/' {
		p = p[:len(p)-1]
	}
	return p
}
