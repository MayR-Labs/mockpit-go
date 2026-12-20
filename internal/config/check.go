package config

import (
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/MayR-Labs/mockpit-go/internal/jsonschema"
	"github.com/MayR-Labs/mockpit-go/schema"
)

// Errors is a list of problems found in a config
type Errors []error

func (e Errors) Error() string {
	parts := make([]string, len(e))
	for i, err := range e {
		parts[i] = err.Error()
	}
	return strings.Join(parts, "\n")
}

var (
	schemaOnce sync.Once
	compiled   *jsonschema.Schema
	schemaErr  error
)

// CheckSchema validates config JSON against schema/mockpit.schema.json
func CheckSchema(js []byte) error {
	schemaOnce.Do(func() { compiled, schemaErr = jsonschema.Compile("mockpit.schema.json", schema.JSON) })
	if schemaErr != nil {
		return schemaErr
	}
	details, err := compiled.ValidateJSON(js)
	if err != nil {
		return fmt.Errorf("invalid JSON: %w", err)
	}
	if len(details) == 0 {
		return nil
	}
	var errs Errors
	for _, d := range details {
		loc := d.Location
		if loc == "" {
			loc = "/"
		}
		msg := d.Message
		if msg == "'not' failed" { // the only "not" in the schema
			msg = "set only one body: json, text, html, xml, body, base64 or file"
		}
		errs = append(errs, fmt.Errorf("at %s: %s", loc, msg))
	}
	return errs
}

// Check finds problems the schema can't: references, duplicates and the
// reserved /__ prefix
func (s *Set) Check() Errors {
	var errs Errors
	bad := func(format string, a ...any) { errs = append(errs, fmt.Errorf(format, a...)) }
	base := ""
	if s.Server != nil {
		base = "/" + trimSlashes(s.Server.BasePath)
		if base == "/" {
			base = ""
		}
		if strings.HasPrefix(base, ReservedPrefix) {
			bad("server.basePath: %s is reserved for mockpit", ReservedPrefix)
		}
	}
	checkPath := func(where, p string) {
		if strings.HasPrefix(base+p, ReservedPrefix) {
			bad("%s: path %s: %s is reserved for mockpit", where, p, ReservedPrefix)
		}
		segs := strings.Split(strings.Trim(p, "/"), "/")
		for i, seg := range segs {
			if seg == "**" && i != len(segs)-1 {
				bad("%s: path %s: ** may only be the last segment", where, p)
			}
		}
	}
	for name, t := range s.Templates {
		if err := s.checkUse(t, map[string]bool{name: true}); err != nil {
			bad("templates.%s: %v", name, err)
		}
	}
	ids := map[string]bool{}
	for _, ref := range s.Routes {
		r := ref.Route
		where := fmt.Sprintf("%s: routes[%d]", s.Docs[ref.Doc].Path, ref.Index)
		if r.ID != "" {
			if ids[r.ID] {
				bad("%s: id %q is used twice", where, r.ID)
			}
			ids[r.ID] = true
		}
		checkPath(where, r.Path)
		if m := strings.ToUpper(r.Method); m != "" && m != "*" && m != "ANY" && !knownMethod(m) {
			bad("%s: unknown method %q", where, r.Method)
		}
		for i, resp := range r.Responses {
			if err := s.checkUse(resp, map[string]bool{}); err != nil {
				bad("%s.responses[%d]: %v", where, i, err)
			}
		}
	}
	names := map[string]bool{}
	for _, ref := range s.Resources {
		r := ref.Resource
		where := fmt.Sprintf("%s: resources[%d]", s.Docs[ref.Doc].Path, ref.Index)
		if names[r.Name] {
			bad("%s: resource %q is defined twice", where, r.Name)
		}
		names[r.Name] = true
		checkPath(where, r.Path)
		if len(r.Seed) > 0 && r.SeedFile != "" {
			bad("%s: set seed or seedFile, not both", where)
		}
	}
	return errs
}

func (s *Set) checkUse(r *Response, seen map[string]bool) error {
	for r != nil && r.Use != "" {
		if seen[r.Use] {
			return fmt.Errorf("template %q uses itself", r.Use)
		}
		seen[r.Use] = true
		t, ok := s.Templates[r.Use]
		if !ok {
			return fmt.Errorf("no template named %q", r.Use)
		}
		r = t
	}
	return nil
}

func knownMethod(m string) bool {
	switch m {
	case http.MethodGet, http.MethodHead, http.MethodPost, http.MethodPut, http.MethodPatch,
		http.MethodDelete, http.MethodOptions, http.MethodTrace, http.MethodConnect:
		return true
	}
	return false
}
