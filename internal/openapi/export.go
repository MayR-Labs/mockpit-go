package openapi

import (
	"encoding/json"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/rules"
)

// Generate describes the mock as an OpenAPI 3.0 document: routes and
// resources, path and query parameters, request bodies from validate
// schemas and rules, responses with their examples, and auth.
func Generate(set *config.Set, version string) map[string]any {
	srv := set.Server
	title, desc := "mockpit API", "Mock API served by mockpit."
	if srv != nil && srv.Docs != nil {
		if srv.Docs.Title != "" {
			title = srv.Docs.Title
		}
		if srv.Docs.Description != "" {
			desc = srv.Docs.Description
		}
	}
	base := ""
	if srv != nil {
		base = strings.TrimRight(srv.BasePath, "/")
	}
	g := &gen{set: set, paths: map[string]map[string]any{}, schemes: map[string]any{}}
	var global *config.Auth
	if srv != nil {
		global = srv.Auth
	}
	for _, ref := range set.Routes {
		r := ref.Route
		if r.Disabled {
			continue
		}
		auth := r.Auth
		if auth == nil {
			auth = global
		}
		ms := []string{strings.ToLower(r.Method)}
		switch ms[0] {
		case "":
			ms = []string{"get"}
		case "*", "any":
			ms = []string{"get", "post", "put", "patch", "delete"}
		}
		for _, m := range ms {
			g.add(base+r.Path, m, g.routeOp(r, m), auth)
		}
	}
	for _, ref := range set.Resources {
		res := ref.Resource
		if res.Disabled {
			continue
		}
		auth := res.Auth
		if auth == nil {
			auth = global
		}
		g.resource(base, res, auth)
	}
	doc := map[string]any{
		"openapi": "3.0.3",
		"info":    map[string]any{"title": title, "description": desc, "version": version},
		"paths":   g.paths,
	}
	if len(g.schemes) > 0 {
		doc["components"] = map[string]any{"securitySchemes": g.schemes}
	}
	return doc
}

type gen struct {
	set     *config.Set
	paths   map[string]map[string]any
	schemes map[string]any
}

// oaPath turns :id and {id} segments into {id} and lists the parameters
func oaPath(p string) (string, []string) {
	var params []string
	segs := strings.Split(strings.Trim(p, "/"), "/")
	for i, s := range segs {
		switch {
		case strings.HasPrefix(s, ":") && len(s) > 1:
			params = append(params, s[1:])
			segs[i] = "{" + s[1:] + "}"
		case strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}"):
			params = append(params, s[1:len(s)-1])
		}
	}
	return "/" + strings.Join(segs, "/"), params
}

func (g *gen) add(path, method string, op map[string]any, auth *config.Auth) {
	p, params := oaPath(path)
	var ps []any
	for _, name := range params {
		ps = append(ps, map[string]any{"name": name, "in": "path", "required": true, "schema": map[string]any{"type": "string"}})
	}
	if q, ok := op["parameters"].([]any); ok {
		ps = append(ps, q...)
	}
	if len(ps) > 0 {
		op["parameters"] = ps
	}
	if sec := g.security(auth); sec != nil {
		op["security"] = sec
	}
	if seg := strings.Split(strings.Trim(p, "/"), "/"); seg[0] != "" && !strings.HasPrefix(seg[0], "{") {
		op["tags"] = []string{seg[0]}
	}
	if g.paths[p] == nil {
		g.paths[p] = map[string]any{}
	}
	g.paths[p][method] = op
}

func (g *gen) security(a *config.Auth) []any {
	if a == nil || a.Type == "" || a.Type == "none" {
		return nil
	}
	var scheme map[string]any
	switch a.Type {
	case "bearer":
		scheme = map[string]any{"type": "http", "scheme": "bearer"}
	case "jwt":
		scheme = map[string]any{"type": "http", "scheme": "bearer", "bearerFormat": "JWT"}
	case "basic":
		scheme = map[string]any{"type": "http", "scheme": "basic"}
	case "apiKey":
		if a.Query != "" && a.Header == "" {
			scheme = map[string]any{"type": "apiKey", "in": "query", "name": a.Query}
		} else {
			scheme = map[string]any{"type": "apiKey", "in": "header", "name": or(a.Header, "X-API-Key")}
		}
	default:
		return nil
	}
	g.schemes[a.Type] = scheme
	return []any{map[string]any{a.Type: a.Scopes}}
}

func or(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

func (g *gen) routeOp(r *config.Route, method string) map[string]any {
	op := map[string]any{"summary": or(r.Description, strings.ToUpper(method)+" "+r.Path)}
	if r.ID != "" {
		op["operationId"] = r.ID + map[bool]string{true: "", false: "_" + method}[r.Method != "*" && !strings.EqualFold(r.Method, "any")]
	}
	responses := map[string]any{}
	for _, resp := range r.Responses {
		resp = g.resolve(resp)
		code := resp.Status
		if code == 0 {
			code = 200
			if resp.Redirect != "" {
				code = 302
			}
		}
		key := strconv.Itoa(code)
		if _, seen := responses[key]; seen {
			continue
		}
		responses[key] = response(resp, code)
	}
	if len(responses) == 0 {
		responses["200"] = map[string]any{"description": "OK"}
	}
	op["responses"] = responses
	if v := r.Validate; v != nil {
		body := g.schema(v.Body)
		if q := g.schema(v.Query); q != nil {
			op["parameters"] = queryParams(q)
		}
		if len(v.Rules) > 0 {
			if set, err := rules.Compile(v.Rules, v.Messages); err == nil {
				op["x-mockpit-rules"] = rulesList(set, method)
				rs := rulesSchema(set)
				if method == "get" || method == "delete" || method == "head" {
					qs, _ := op["parameters"].([]any)
					op["parameters"] = append(qs, queryParams(rs)...)
				} else if body == nil {
					body = rs
				}
			}
		}
		if body != nil {
			op["requestBody"] = map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{"schema": body}}}
		}
		if _, ok := responses["422"]; !ok && (body != nil || len(v.Rules) > 0) {
			responses[strconv.Itoa(or0(v.Status, 422))] = map[string]any{"description": "The request is invalid"}
		}
	}
	return op
}

func or0(a, b int) int {
	if a != 0 {
		return a
	}
	return b
}

func (g *gen) resolve(r *config.Response) *config.Response {
	if r.Use == "" {
		return r
	}
	if base, ok := g.set.Templates[r.Use]; ok && r.JSON == nil && r.Text == "" && r.Body == "" {
		cp := *base
		if r.Status != 0 {
			cp.Status = r.Status
		}
		if r.Name != "" {
			cp.Name = r.Name
		}
		return &cp
	}
	return r
}

func response(r *config.Response, code int) map[string]any {
	out := map[string]any{"description": or(r.Name, http.StatusText(code))}
	ct, example := r.ContentType, any(nil)
	switch {
	case len(r.JSON) > 0:
		ct = or(ct, "application/json")
		var v any
		if !strings.Contains(string(r.JSON), "{{") && json.Unmarshal(r.JSON, &v) == nil {
			example = v
		}
	case r.Text != "":
		ct, example = or(ct, "text/plain"), r.Text
	case r.HTML != "":
		ct, example = or(ct, "text/html"), r.HTML
	case r.XML != "":
		ct, example = or(ct, "application/xml"), r.XML
	case r.Body != "":
		ct, example = or(ct, "text/plain"), r.Body
	case r.File != "" || r.Base64 != "":
		ct = or(ct, "application/octet-stream")
	}
	if ct != "" {
		media := map[string]any{}
		if example != nil {
			if s, ok := example.(string); ok && strings.Contains(s, "{{") {
				example = nil
			}
		}
		if example != nil {
			media["example"] = example
		}
		out["content"] = map[string]any{ct: media}
	}
	return out
}

// schema reads an inline schema or a file in the data folder
func (g *gen) schema(raw json.RawMessage) map[string]any {
	if len(raw) == 0 {
		return nil
	}
	var file string
	if json.Unmarshal(raw, &file) == nil {
		data, err := os.ReadFile(filepath.Join(g.set.DataDir(), file))
		if err != nil {
			return nil
		}
		raw = data
	}
	var m map[string]any
	if json.Unmarshal(raw, &m) != nil {
		return nil
	}
	delete(m, "$schema")
	return m
}

func queryParams(s map[string]any) []any {
	props, _ := s["properties"].(map[string]any)
	req := map[string]bool{}
	if list, ok := s["required"].([]any); ok {
		for _, x := range list {
			if n, ok := x.(string); ok {
				req[n] = true
			}
		}
	}
	names := make([]string, 0, len(props))
	for k := range props {
		names = append(names, k)
	}
	sort.Strings(names)
	var out []any
	for _, n := range names {
		out = append(out, map[string]any{"name": n, "in": "query", "required": req[n], "schema": props[n]})
	}
	return out
}

// rulesList describes each field's rules for the docs, in the order they
// were written, each with a sentence saying what it checks
func rulesList(set *rules.Set, method string) []any {
	where := "query or body"
	if method == "get" || method == "delete" || method == "head" {
		where = "query"
	}
	var describe func(us []rules.Use) []any
	describe = func(us []rules.Use) []any {
		out := make([]any, 0, len(us))
		for _, u := range us {
			m := map[string]any{"rule": u.Name, "text": u.String()}
			if len(u.Args) > 0 {
				m["args"] = u.Args
			}
			if info, ok := rules.Lookup(u.Name); ok {
				m["summary"] = info.Summary
			}
			for _, a := range u.Alts {
				alts, _ := m["alternatives"].([]any)
				m["alternatives"] = append(alts, describe(a))
			}
			out = append(out, m)
		}
		return out
	}
	var out []any
	for _, f := range set.Fields() {
		out = append(out, map[string]any{"field": f.Path, "in": where, "rules": describe(f.List)})
	}
	return out
}

// rulesSchema turns validation rules into a JSON Schema
func rulesSchema(set *rules.Set) map[string]any {
	root := map[string]any{"type": "object", "properties": map[string]any{}}
	for _, f := range set.Fields() {
		node := root
		segs := strings.Split(f.Path, ".")
		for i, seg := range segs {
			last := i == len(segs)-1
			if seg == "*" {
				if node["type"] != "array" {
					node["type"] = "array"
					delete(node, "properties")
				}
				items, _ := node["items"].(map[string]any)
				if items == nil {
					items = map[string]any{}
					node["items"] = items
				}
				node = items
				if last {
					applyRules(node, f.Rules)
				}
				continue
			}
			if node["type"] == nil {
				node["type"] = "object"
			}
			props, _ := node["properties"].(map[string]any)
			if props == nil {
				props = map[string]any{}
				node["properties"] = props
			}
			child, _ := props[seg].(map[string]any)
			if child == nil {
				child = map[string]any{}
				props[seg] = child
			}
			if last {
				applyRules(child, f.Rules)
				if _, ok := f.Rules["required"]; ok {
					req, _ := node["required"].([]any)
					node["required"] = append(req, seg)
				}
			}
			node = child
		}
	}
	return root
}

func applyRules(s map[string]any, rs map[string][]string) {
	types := map[string]string{"string": "string", "integer": "integer", "numeric": "number", "decimal": "number", "boolean": "boolean",
		"array": "array", "list": "array", "accepted": "boolean", "declined": "boolean", "json": "string"}
	formats := map[string]string{"email": "email", "url": "uri", "uuid": "uuid", "date": "date-time", "ip": "ip", "ipv4": "ipv4", "ipv6": "ipv6"}
	for name := range rs {
		if t, ok := types[name]; ok {
			s["type"] = t
		}
		if f, ok := formats[name]; ok {
			s["format"] = f
			if s["type"] == nil {
				s["type"] = "string"
			}
		}
	}
	if _, ok := rs["nullable"]; ok {
		s["nullable"] = true
	}
	for _, name := range []string{"file", "image", "mimes", "mimetypes", "extensions", "dimensions"} {
		if _, ok := rs[name]; ok {
			s["type"], s["format"] = "string", "binary"
		}
	}
	lo, hi := "minimum", "maximum"
	switch s["type"] {
	case "string", nil:
		lo, hi = "minLength", "maxLength"
	case "array":
		lo, hi = "minItems", "maxItems"
	}
	num := func(a string) any { f, _ := strconv.ParseFloat(a, 64); return f }
	if s["format"] == "binary" {
		lo, hi = "", "" // file sizes are kilobytes, which JSON Schema can't say
	}
	if a := rs["min"]; len(a) > 0 && lo != "" {
		s[lo] = num(a[0])
	}
	if a := rs["max"]; len(a) > 0 && hi != "" {
		s[hi] = num(a[0])
	}
	if a := rs["between"]; len(a) > 1 && lo != "" {
		s[lo], s[hi] = num(a[0]), num(a[1])
	}
	if a := rs["size"]; len(a) > 0 && lo != "" {
		s[lo], s[hi] = num(a[0]), num(a[0])
	}
	if a := append(rs["in"], rs["enum"]...); len(a) > 0 {
		enum := make([]any, len(a))
		for i, x := range a {
			enum[i] = x
		}
		s["enum"] = enum
	}
	if a := rs["regex"]; len(a) > 0 {
		p := a[0]
		if len(p) > 2 && p[0] == '/' {
			if end := strings.LastIndexByte(p, '/'); end > 0 {
				p = p[1:end]
			}
		}
		s["pattern"] = p
	}
	var desc []string
	for name, args := range rs {
		if len(args) > 0 {
			name += ":" + strings.Join(args, ",")
		}
		desc = append(desc, name)
	}
	sort.Strings(desc)
	s["description"] = "Rules: " + strings.Join(desc, " | ")
}

func (g *gen) resource(base string, res *config.Resource, auth *config.Auth) {
	path := base + "/" + strings.Trim(res.Path, "/")
	id := or(res.IDField, "id")
	var example any
	var seed []any
	if json.Unmarshal(res.Seed, &seed) == nil && len(seed) > 0 {
		example = seed[0]
	}
	item := map[string]any{"content": map[string]any{"application/json": map[string]any{}}}
	if example != nil {
		item["content"].(map[string]any)["application/json"].(map[string]any)["example"] = example
	}
	body := map[string]any{"required": true, "content": map[string]any{"application/json": map[string]any{"schema": map[string]any{"type": "object"}}}}
	notFound := map[string]any{"description": "Not found"}
	ok := func(desc string) map[string]any {
		m := map[string]any{"description": desc}
		for k, v := range item {
			m[k] = v
		}
		return m
	}
	tag := []string{res.Name}
	list := map[string]any{"description": "The " + res.Name}
	if example != nil {
		list["content"] = map[string]any{"application/json": map[string]any{"example": []any{example}}}
	}
	g.add(path, "get", map[string]any{"summary": "List " + res.Name, "tags": tag, "responses": map[string]any{"200": list},
		"parameters": []any{
			map[string]any{"name": "_page", "in": "query", "schema": map[string]any{"type": "integer"}},
			map[string]any{"name": "_limit", "in": "query", "schema": map[string]any{"type": "integer"}},
			map[string]any{"name": "_sort", "in": "query", "schema": map[string]any{"type": "string"}},
		}}, auth)
	g.add(path, "post", map[string]any{"summary": "Create a " + res.Name + " item", "tags": tag, "requestBody": body, "responses": map[string]any{"201": ok("Created")}}, auth)
	one := path + "/{" + id + "}"
	g.add(one, "get", map[string]any{"summary": "Get one " + res.Name + " item", "tags": tag, "responses": map[string]any{"200": ok("OK"), "404": notFound}}, auth)
	g.add(one, "put", map[string]any{"summary": "Replace a " + res.Name + " item", "tags": tag, "requestBody": body, "responses": map[string]any{"200": ok("OK"), "404": notFound}}, auth)
	g.add(one, "patch", map[string]any{"summary": "Update a " + res.Name + " item", "tags": tag, "requestBody": body, "responses": map[string]any{"200": ok("OK"), "404": notFound}}, auth)
	g.add(one, "delete", map[string]any{"summary": "Delete a " + res.Name + " item", "tags": tag, "responses": map[string]any{"204": map[string]any{"description": "Deleted"}, "404": notFound}}, auth)
}
