// Package openapi turns an OpenAPI 3 (or Swagger 2) document into a mockpit
// config: one route per operation, with example or schema-generated bodies,
// request validation from the parameters and body schema, and auth from the
// security schemes.
package openapi

import (
	"encoding/json"
	"fmt"
	"net/url"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/MayR-Labs/mockpit-go/internal/config"
)

// Result is the converted config plus notes about what was skipped
type Result struct {
	File  *config.File
	Notes []string
}

type doc struct {
	root map[string]any
}

// Import reads a spec file (JSON or YAML)
func Import(path string) (*Result, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	js, err := config.ToJSON(data, config.FormatOf(path))
	if err != nil {
		return nil, fmt.Errorf("%s: %w", path, err)
	}
	return Convert(js)
}

var methods = []string{"get", "post", "put", "patch", "delete", "head", "options"}

// Convert converts a spec given as JSON
func Convert(js []byte) (*Result, error) {
	var root map[string]any
	if err := json.Unmarshal(js, &root); err != nil {
		return nil, err
	}
	_, v3 := root["openapi"].(string)
	_, v2 := root["swagger"].(string)
	if !v3 && !v2 {
		return nil, fmt.Errorf("not an OpenAPI document (no \"openapi\" or \"swagger\" key)")
	}
	d := &doc{root: root}
	res := &Result{File: &config.File{Schema: config.SchemaURL, Version: 1, Server: &config.Server{}}}
	res.File.Server.BasePath = d.basePath(v2)
	if a := d.auth(root["security"], &res.Notes); a != nil && a.Type != "none" {
		res.File.Server.Auth = a
	}
	paths, _ := root["paths"].(map[string]any)
	keys := make([]string, 0, len(paths))
	for k := range paths {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	ids := map[string]bool{}
	for _, p := range keys {
		item, _ := d.deref(paths[p]).(map[string]any)
		shared, _ := item["parameters"].([]any)
		for _, m := range methods {
			op, ok := item[m].(map[string]any)
			if !ok {
				continue
			}
			r, err := d.route(p, m, op, shared, v2, &res.Notes)
			if err != nil {
				return nil, fmt.Errorf("%s %s: %w", strings.ToUpper(m), p, err)
			}
			for base, n := r.ID, 2; ids[r.ID]; n++ {
				r.ID = fmt.Sprintf("%s-%d", base, n)
			}
			ids[r.ID] = true
			res.File.Routes = append(res.File.Routes, r)
		}
	}
	if res.File.Server.BasePath == "" && res.File.Server.Auth == nil {
		res.File.Server = nil
	}
	return res, nil
}

func (d *doc) basePath(v2 bool) string {
	var p string
	if v2 {
		p, _ = d.root["basePath"].(string)
	} else if servers, ok := d.root["servers"].([]any); ok && len(servers) > 0 {
		if s, ok := servers[0].(map[string]any); ok {
			raw, _ := s["url"].(string)
			raw = regexp.MustCompile(`\{[^}]*\}`).ReplaceAllString(raw, "x")
			if u, err := url.Parse(raw); err == nil {
				p = u.Path
			}
		}
	}
	p = strings.TrimRight(p, "/")
	if p != "" && !strings.HasPrefix(p, "/") {
		p = "/" + p
	}
	return p
}

var nonID = regexp.MustCompile(`[^A-Za-z0-9_.-]+`)

func (d *doc) route(path, method string, op map[string]any, shared []any, v2 bool, notes *[]string) (*config.Route, error) {
	r := &config.Route{Method: strings.ToUpper(method), Path: path}
	if r.Method == "GET" {
		r.Method = ""
	}
	if id, _ := op["operationId"].(string); id != "" {
		r.ID = strings.Trim(nonID.ReplaceAllString(id, "-"), "-")
	} else {
		r.ID = strings.Trim(nonID.ReplaceAllString(method+"-"+path, "-"), "-")
	}
	r.Description, _ = op["summary"].(string)
	if sec, ok := op["security"]; ok {
		r.Auth = d.auth(sec, notes)
	}

	// validation from parameters and the request body
	v := &config.Validate{}
	params := append(append([]any{}, shared...), asList(op["parameters"])...)
	query := map[string]any{"type": "object", "properties": map[string]any{}}
	headers := map[string]any{"type": "object", "properties": map[string]any{}}
	var qreq, hreq []string
	for _, raw := range params {
		p, _ := d.deref(raw).(map[string]any)
		name, _ := p["name"].(string)
		in, _ := p["in"].(string)
		required, _ := p["required"].(bool)
		schema := d.resolve(p["schema"], 0)
		if v2 && schema == nil {
			schema = map[string]any{}
			for _, k := range []string{"type", "format", "enum", "minimum", "maximum", "items", "pattern"} {
				if x, ok := p[k]; ok {
					schema.(map[string]any)[k] = x
				}
			}
		}
		if schema == nil {
			schema = map[string]any{}
		}
		switch in {
		case "query":
			query["properties"].(map[string]any)[name] = schema
			if required {
				qreq = append(qreq, name)
			}
		case "header":
			lower := strings.ToLower(name)
			headers["properties"].(map[string]any)[lower] = schema
			if required {
				hreq = append(hreq, lower)
			}
		case "body": // Swagger 2
			v.Body = raw2(schema)
		}
	}
	if len(qreq) > 0 {
		query["required"] = qreq
		v.Query = raw2(query)
	}
	if len(hreq) > 0 {
		headers["required"] = hreq
		v.Headers = raw2(headers)
	}
	if rb, ok := d.deref(op["requestBody"]).(map[string]any); ok {
		if s := d.mediaSchema(rb["content"]); s != nil {
			v.Body = raw2(s)
			if req, _ := rb["required"].(bool); !req {
				*notes = append(*notes, fmt.Sprintf("%s %s: the request body is optional in the spec, but validate.body makes mockpit answer 400 without one; remove it if that matters", strings.ToUpper(method), path))
			}
		}
	}
	if len(v.Body) > 0 || len(v.Query) > 0 || len(v.Headers) > 0 {
		r.Validate = v
	}

	// responses: the lowest 2xx is the default; others answer to
	// "Prefer: code=<status>" (as Prism does)
	resps, _ := op["responses"].(map[string]any)
	codes := make([]string, 0, len(resps))
	for c := range resps {
		codes = append(codes, c)
	}
	sort.Strings(codes)
	def := ""
	for _, c := range codes {
		if strings.HasPrefix(c, "2") {
			def = c
			break
		}
	}
	if def == "" && len(codes) > 0 {
		def = codes[0]
	}
	var conditional []*config.Response
	var fallback *config.Response
	for _, c := range codes {
		resp := d.response(c, d.deref(resps[c]), v2)
		if c == def {
			fallback = resp
			continue
		}
		resp.When = &config.Match{Headers: map[string]any{"Prefer": map[string]any{"contains": "code=" + c}}}
		conditional = append(conditional, resp)
	}
	r.Responses = conditional
	if fallback != nil {
		r.Responses = append(r.Responses, fallback)
	}
	return r, nil
}

func (d *doc) response(code string, raw any, v2 bool) *config.Response {
	resp := &config.Response{Name: code}
	if n, err := strconv.Atoi(code); err == nil {
		resp.Status = n
	} else {
		resp.Status = 500 // "default"
		resp.Name = "default"
	}
	r, _ := raw.(map[string]any)
	if desc, _ := r["description"].(string); desc != "" && len(desc) < 80 {
		resp.Name = code + " " + strings.TrimSpace(desc)
	}
	var body any
	found := false
	if v2 {
		if ex, ok := r["examples"].(map[string]any); ok {
			for _, v := range ex {
				body, found = v, true
				break
			}
		}
		if !found {
			if s := d.resolve(r["schema"], 0); s != nil {
				body, found = d.sample(s, 0), true
			}
		}
	} else if content, ok := r["content"].(map[string]any); ok {
		mt, media := pickMedia(content)
		if media != nil {
			if !strings.Contains(mt, "json") {
				resp.ContentType = mt
			}
			switch {
			case media["example"] != nil:
				body, found = media["example"], true
			case media["examples"] != nil:
				for _, e := range sortedValues(media["examples"]) {
					if ex, ok := d.deref(e).(map[string]any); ok && ex["value"] != nil {
						body, found = ex["value"], true
						break
					}
				}
			}
			if !found {
				if s := d.resolve(media["schema"], 0); s != nil {
					body, found = d.sample(s, 0), true
				}
			}
			if found && !strings.Contains(mt, "json") {
				if s, ok := body.(string); ok {
					resp.Body = s
					return resp
				}
			}
		}
	}
	if found {
		resp.JSON = raw2(body)
	}
	return resp
}

func pickMedia(content map[string]any) (string, map[string]any) {
	keys := make([]string, 0, len(content))
	for k := range content {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if strings.Contains(k, "json") {
			m, _ := content[k].(map[string]any)
			return k, m
		}
	}
	if len(keys) > 0 {
		m, _ := content[keys[0]].(map[string]any)
		return keys[0], m
	}
	return "", nil
}

func (d *doc) mediaSchema(content any) any {
	c, _ := content.(map[string]any)
	_, m := pickMedia(c)
	if m == nil {
		return nil
	}
	return d.resolve(m["schema"], 0)
}

func (d *doc) auth(security any, notes *[]string) *config.Auth {
	list, ok := security.([]any)
	if !ok {
		return nil
	}
	if len(list) == 0 {
		return &config.Auth{Type: "none"}
	}
	req, _ := list[0].(map[string]any)
	schemes := map[string]any{}
	if c, ok := d.root["components"].(map[string]any); ok {
		schemes, _ = c["securitySchemes"].(map[string]any)
	} else if s, ok := d.root["securityDefinitions"].(map[string]any); ok {
		schemes = s
	}
	for name := range req {
		s, _ := d.deref(schemes[name]).(map[string]any)
		typ, _ := s["type"].(string)
		scheme, _ := s["scheme"].(string)
		switch {
		case typ == "http" && strings.EqualFold(scheme, "bearer"):
			if f, _ := s["bearerFormat"].(string); strings.EqualFold(f, "jwt") {
				return &config.Auth{Type: "jwt"}
			}
			return &config.Auth{Type: "bearer"}
		case (typ == "http" && strings.EqualFold(scheme, "basic")) || typ == "basic":
			return &config.Auth{Type: "basic"}
		case typ == "apiKey":
			in, _ := s["in"].(string)
			n, _ := s["name"].(string)
			if in == "query" {
				return &config.Auth{Type: "apiKey", Query: n, Header: "X-API-Key"}
			}
			if in == "header" {
				return &config.Auth{Type: "apiKey", Header: n}
			}
		case typ == "oauth2" || typ == "openIdConnect":
			return &config.Auth{Type: "bearer"}
		}
		*notes = append(*notes, fmt.Sprintf("security scheme %q (%s) has no mockpit equivalent; skipped", name, typ))
	}
	return nil
}

// deref follows a local $ref
func (d *doc) deref(v any) any {
	for i := 0; i < 20; i++ {
		m, ok := v.(map[string]any)
		if !ok {
			return v
		}
		ref, ok := m["$ref"].(string)
		if !ok || !strings.HasPrefix(ref, "#/") {
			return v
		}
		var cur any = d.root
		for _, part := range strings.Split(ref[2:], "/") {
			part = strings.NewReplacer("~1", "/", "~0", "~").Replace(part)
			cm, _ := cur.(map[string]any)
			cur = cm[part]
		}
		v = cur
	}
	return v
}

// resolve inlines every $ref in a schema (to a depth limit for recursive
// schemas) and drops OpenAPI-only keywords JSON Schema doesn't know
func (d *doc) resolve(v any, depth int) any {
	if v == nil {
		return nil
	}
	if depth > 12 {
		return map[string]any{}
	}
	v = d.deref(v)
	switch t := v.(type) {
	case map[string]any:
		out := map[string]any{}
		for k, x := range t {
			switch k {
			case "nullable":
				continue
			case "example", "discriminator", "xml", "externalDocs", "readOnly", "writeOnly", "deprecated":
				if k == "example" {
					out[k] = x
				}
				continue
			}
			out[k] = d.resolve(x, depth+1)
		}
		// OpenAPI 3.0 (draft 4) boolean exclusive bounds → JSON Schema 2020-12
		for _, b := range [][2]string{{"exclusiveMinimum", "minimum"}, {"exclusiveMaximum", "maximum"}} {
			if ex, ok := out[b[0]].(bool); ok {
				delete(out, b[0])
				if ex {
					out[b[0]] = out[b[1]]
					delete(out, b[1])
				}
			}
		}
		if n, _ := t["nullable"].(bool); n {
			if typ, ok := out["type"].(string); ok {
				out["type"] = []any{typ, "null"}
			}
		}
		return out
	case []any:
		out := make([]any, len(t))
		for i, x := range t {
			out[i] = d.resolve(x, depth+1)
		}
		return out
	}
	return v
}

// sample makes a value that fits a (resolved) schema
func (d *doc) sample(v any, depth int) any {
	s, _ := v.(map[string]any)
	if s == nil || depth > 8 {
		return nil
	}
	for _, k := range []string{"example", "default", "const"} {
		if x, ok := s[k]; ok {
			return x
		}
	}
	if e, ok := s["enum"].([]any); ok && len(e) > 0 {
		return e[0]
	}
	if all, ok := s["allOf"].([]any); ok {
		out := map[string]any{}
		for _, part := range all {
			if m, ok := d.sample(part, depth+1).(map[string]any); ok {
				for k, x := range m {
					out[k] = x
				}
			}
		}
		return out
	}
	for _, k := range []string{"oneOf", "anyOf"} {
		if l, ok := s[k].([]any); ok && len(l) > 0 {
			return d.sample(l[0], depth+1)
		}
	}
	typ := s["type"]
	if l, ok := typ.([]any); ok && len(l) > 0 {
		typ = l[0]
	}
	if typ == nil {
		if _, ok := s["properties"]; ok {
			typ = "object"
		} else if _, ok := s["items"]; ok {
			typ = "array"
		}
	}
	switch typ {
	case "object":
		out := map[string]any{}
		props, _ := s["properties"].(map[string]any)
		for k, p := range props {
			out[k] = d.sample(p, depth+1)
		}
		return out
	case "array":
		return []any{d.sample(s["items"], depth+1)}
	case "integer":
		if m, ok := s["minimum"].(float64); ok {
			return m
		}
		return 1
	case "number":
		if m, ok := s["minimum"].(float64); ok {
			return m
		}
		return 1.5
	case "boolean":
		return true
	case "string":
		switch s["format"] {
		case "date-time":
			return "2026-01-01T12:00:00Z"
		case "date":
			return "2026-01-01"
		case "email":
			return "user@example.com"
		case "uuid":
			return "3fa85f64-5717-4562-b3fc-2c963f66afa6"
		case "uri", "url":
			return "https://example.com"
		case "ipv4":
			return "192.0.2.1"
		}
		return "string"
	}
	return nil
}

func asList(v any) []any {
	l, _ := v.([]any)
	return l
}

func sortedValues(v any) []any {
	m, _ := v.(map[string]any)
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	out := make([]any, len(keys))
	for i, k := range keys {
		out[i] = m[k]
	}
	return out
}

func raw2(v any) json.RawMessage {
	b, _ := json.Marshal(v)
	return b
}
