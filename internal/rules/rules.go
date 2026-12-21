// Package rules checks request input against Laravel-style validation rules
// such as "required|string|min:12|max:60". Field names are dot paths into
// the input (user.email, items.*.qty); * matches every element of a list.
package rules

import (
	"encoding/json"
	"fmt"
	"regexp"
	"slices"
	"sort"
	"strconv"
	"strings"
)

// Error is one failed rule
type Error struct {
	Field   string `json:"field"`
	Rule    string `json:"rule"`
	Message string `json:"message"`
}

type rule struct {
	name string
	args []string
	re   *regexp.Regexp // regex, not_regex
	fmts []string       // date_format as Go layouts
	dims map[string]float64
	raw  []any    // any_of alternatives as written
	alts []*field // any_of alternatives, compiled
}

type field struct {
	path      string
	rules     []rule
	nullable  bool
	sometimes bool
	bail      bool
	numeric   bool // size rules compare the value, not its length
	distinct  bool
}

// Set is a compiled list of field rules
type Set struct {
	fields   []*field
	messages map[string]string
}

// Env answers what the input alone can't: the records of a resource (for
// exists and unique) and the password of the signed-in user (for
// current_password). A nil Env makes those rules fail.
type Env interface {
	// Records returns the items of the named resource and its id field
	Records(resource string) (items []map[string]any, idField string, ok bool)
	// Password is the password the client signed in with, if any
	Password() (string, bool)
}

// File is an uploaded file in the input. Size rules measure it in
// kilobytes, as the file rules expect.
type File struct {
	Name        string
	ContentType string // as the client declared it
	Size        int
	Content     []byte
}

// Field describes one field's rules for documentation (OpenAPI)
type Field struct {
	Path  string
	Rules map[string][]string
	// List holds the same rules in the order they were written
	List []Use
}

// Use is one rule as applied to a field: any_of carries its alternatives
type Use struct {
	Name string   `json:"rule"`
	Args []string `json:"args,omitempty"`
	Alts [][]Use  `json:"alternatives,omitempty"`
}

// Compile parses each field's rules. A value is a "a|b:1,2" string, a list
// of rules, or an object such as {type: string, required: true, min: 12}.
// messages override the default text, keyed "field.rule" or "rule".
func Compile(spec map[string]any, messages map[string]string) (*Set, error) {
	s := &Set{messages: messages}
	keys := make([]string, 0, len(spec))
	for k := range spec {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		rs, err := parseValue(spec[k])
		if err != nil {
			return nil, fmt.Errorf("rules.%s: %w", k, err)
		}
		f, err := newField(k, rs)
		if err != nil {
			return nil, fmt.Errorf("rules.%s: %w", k, err)
		}
		s.fields = append(s.fields, f)
	}
	return s, nil
}

func newField(path string, rs []rule) (*field, error) {
	f := &field{path: path}
	for _, r := range rs {
		if err := compileRule(&r); err != nil {
			return nil, fmt.Errorf("%s: %w", r.name, err)
		}
		switch r.name {
		case "nullable":
			f.nullable = true
		case "sometimes":
			f.sometimes = true
		case "bail":
			f.bail = true
		case "distinct":
			f.distinct = true
		case "numeric", "integer", "decimal":
			f.numeric = true
		}
		f.rules = append(f.rules, r)
	}
	return f, nil
}

// Resources lists the resources that exists and unique rules look in
func (s *Set) Resources() []string {
	var out []string
	var walk func(fs []*field)
	walk = func(fs []*field) {
		for _, f := range fs {
			for _, r := range f.rules {
				if (r.name == "exists" || r.name == "unique") && !slices.Contains(out, r.args[0]) {
					out = append(out, r.args[0])
				}
				walk(r.alts)
			}
		}
	}
	walk(s.fields)
	return out
}

// Fields lists the compiled rules (for docs)
func (s *Set) Fields() []Field {
	out := make([]Field, 0, len(s.fields))
	for _, f := range s.fields {
		m := map[string][]string{}
		for _, r := range f.rules {
			m[r.name] = r.args
		}
		out = append(out, Field{Path: f.path, Rules: m, List: uses(f)})
	}
	return out
}

func uses(f *field) []Use {
	out := make([]Use, 0, len(f.rules))
	for _, r := range f.rules {
		u := Use{Name: r.name, Args: r.args}
		for _, a := range r.alts {
			u.Alts = append(u.Alts, uses(a))
		}
		if len(u.Alts) > 0 {
			u.Args = nil
		}
		out = append(out, u)
	}
	return out
}

// String writes the rule as it reads in a config: name:arg1,arg2, or for
// any_of the alternatives joined by " or "
func (u Use) String() string {
	if len(u.Alts) > 0 {
		alts := make([]string, len(u.Alts))
		for i, a := range u.Alts {
			parts := make([]string, len(a))
			for j, x := range a {
				parts[j] = x.String()
			}
			alts[i] = strings.Join(parts, "|")
		}
		return u.Name + ": " + strings.Join(alts, " or ")
	}
	if len(u.Args) == 0 {
		return u.Name
	}
	return u.Name + ":" + strings.Join(u.Args, ",")
}

func parseValue(v any) ([]rule, error) {
	switch t := v.(type) {
	case string:
		var out []rule
		for _, p := range strings.Split(t, "|") {
			if p = strings.TrimSpace(p); p != "" {
				out = append(out, parseRule(p))
			}
		}
		return out, nil
	case []any:
		var out []rule
		for _, x := range t {
			switch y := x.(type) {
			case string:
				if y = strings.TrimSpace(y); y != "" {
					out = append(out, parseRule(y))
				}
			case map[string]any:
				more, err := parseValue(y)
				if err != nil {
					return nil, err
				}
				out = append(out, more...)
			default:
				return nil, fmt.Errorf("a rule list holds rule strings or objects, got %v", x)
			}
		}
		return out, nil
	case map[string]any:
		var out []rule
		if typ, ok := t["type"].(string); ok {
			out = append(out, parseRule(typ))
		}
		keys := make([]string, 0, len(t))
		for k := range t {
			if k != "type" && k != "rules" {
				keys = append(keys, k)
			}
		}
		sort.Slice(keys, func(i, j int) bool {
			return order(keys[i]) < order(keys[j]) || (order(keys[i]) == order(keys[j]) && keys[i] < keys[j])
		})
		for _, k := range keys {
			if k == "any_of" {
				alts, ok := t[k].([]any)
				if !ok {
					return nil, fmt.Errorf("any_of takes a list of alternatives, each a rule string or list")
				}
				out = append(out, rule{name: k, raw: alts})
				continue
			}
			switch x := t[k].(type) {
			case bool:
				if x {
					out = append(out, rule{name: k})
				}
			case []any:
				r := rule{name: k}
				for _, a := range x {
					r.args = append(r.args, toString(a))
				}
				out = append(out, r)
			case nil:
			default:
				out = append(out, rule{name: k, args: []string{toString(x)}})
			}
		}
		if extra, ok := t["rules"]; ok {
			more, err := parseValue(extra)
			if err != nil {
				return nil, err
			}
			out = append(out, more...)
		}
		return out, nil
	}
	return nil, fmt.Errorf("expected a rule string, list or object, got %T", v)
}

// order puts modifiers and presence rules first, as people write them
func order(k string) int {
	switch k {
	case "bail", "sometimes", "nullable":
		return 0
	case "required", "present", "filled":
		return 1
	}
	return 2
}

func parseRule(s string) rule {
	name, arg, has := strings.Cut(s, ":")
	r := rule{name: strings.TrimSpace(name)}
	if !has {
		return r
	}
	switch r.name {
	case "regex", "not_regex":
		r.args = []string{arg}
	default:
		for _, a := range strings.Split(arg, ",") {
			r.args = append(r.args, strings.TrimSpace(a))
		}
	}
	return r
}

func compileRule(r *rule) error {
	spec, ok := checks[r.name]
	if !ok {
		return fmt.Errorf("unknown rule (see the docs for the list)")
	}
	if r.name == "any_of" {
		if len(r.raw) == 0 {
			return fmt.Errorf("needs at least one alternative, written as a list: any_of: [\"email\", \"uuid\"]")
		}
		for i, a := range r.raw {
			rs, err := parseValue(a)
			if err != nil {
				return fmt.Errorf("alternative %d: %w", i+1, err)
			}
			f, err := newField("", rs)
			if err != nil {
				return fmt.Errorf("alternative %d: %w", i+1, err)
			}
			r.alts = append(r.alts, f)
		}
		return nil
	}
	if len(r.args) < spec.minArgs {
		return fmt.Errorf("needs %d argument(s), e.g. %s", spec.minArgs, spec.example)
	}
	switch r.name {
	case "regex", "not_regex":
		re, err := phpRegex(r.args[0])
		if err != nil {
			return err
		}
		r.re = re
	case "date_format":
		for _, a := range r.args {
			r.fmts = append(r.fmts, phpLayout(a))
		}
	case "size", "min", "max", "between", "digits", "digits_between", "min_digits", "max_digits", "multiple_of", "decimal":
		for _, a := range r.args {
			if _, err := strconv.ParseFloat(a, 64); err != nil {
				return fmt.Errorf("%q is not a number", a)
			}
		}
	case "dimensions":
		r.dims = map[string]float64{}
		for _, a := range r.args {
			k, v, ok := strings.Cut(a, "=")
			if !ok || !slices.Contains(dimensionKeys, k) {
				return fmt.Errorf("%q: write key=value with a key among %s", a, strings.Join(dimensionKeys, ", "))
			}
			n, err := ratio(v)
			if err != nil {
				return fmt.Errorf("%s: %q is not a number", k, v)
			}
			r.dims[k] = n
		}
	case "uuid":
		if len(r.args) > 0 && !slices.Contains([]string{"1", "2", "3", "4", "5", "6", "7", "8", "max"}, r.args[0]) {
			return fmt.Errorf("version %q: use 1 to 8 or max", r.args[0])
		}
	case "email":
		for _, a := range r.args {
			if !slices.Contains(emailStyles, a) {
				return fmt.Errorf("%q: use %s", a, strings.Join(emailStyles, ", "))
			}
		}
	case "encoding":
		if _, err := decoderFor(r.args[0]); err != nil {
			return err
		}
	case "distinct":
		if len(r.args) > 0 && !slices.Contains([]string{"strict", "ignore_case"}, r.args[0]) {
			return fmt.Errorf("%q: use strict or ignore_case", r.args[0])
		}
	case "exists", "unique":
		if strings.TrimSpace(r.args[0]) == "" {
			return fmt.Errorf("name the resource, e.g. %s", spec.example)
		}
	}
	return nil
}

// phpRegex accepts "/pattern/flags" (Laravel style) or a bare Go pattern
func phpRegex(s string) (*regexp.Regexp, error) {
	if len(s) >= 2 {
		d := s[0]
		if !(d >= 'a' && d <= 'z' || d >= 'A' && d <= 'Z' || d >= '0' && d <= '9' || d == '\\' || d == '^' || d == '(' || d == '[') {
			if end := strings.LastIndexByte(s, d); end > 0 {
				pat, flags := s[1:end], s[end+1:]
				var f string
				for _, c := range flags {
					if c == 'i' || c == 'm' || c == 's' {
						f += string(c)
					}
				}
				if f != "" {
					pat = "(?" + f + ")" + pat
				}
				return regexp.Compile(pat)
			}
		}
	}
	return regexp.Compile(s)
}

// Validate checks the input (usually a JSON object) and returns every failure
func (s *Set) Validate(data any) []Error { return s.ValidateEnv(data, nil) }

// ValidateEnv is Validate with resources and the signed-in user available
func (s *Set) ValidateEnv(data any, env Env) []Error {
	var out []Error
	for _, f := range s.fields {
		paths := expand(data, f.path)
		var dupes map[string]int
		if f.distinct {
			dupes = map[string]int{}
			for _, p := range paths {
				if v, ok := lookup(data, p); ok && v != nil {
					dupes[distinctKey(v, f)]++
				}
			}
		}
		for _, p := range paths {
			v, present := lookup(data, p)
			c := &ctx{s: s, f: f, env: env, data: data, path: p, val: v, present: present, dupes: dupes}
			out = append(out, c.run()...)
		}
	}
	return out
}

// distinctKey is what distinct compares: loosely (1 equals "1") unless
// strict, and without case with ignore_case
func distinctKey(v any, f *field) string {
	mode := ""
	for _, r := range f.rules {
		if r.name == "distinct" && len(r.args) > 0 {
			mode = r.args[0]
		}
	}
	switch mode {
	case "strict":
		b, _ := json.Marshal(v)
		return string(b)
	case "ignore_case":
		return strings.ToLower(toString(v))
	}
	return toString(v)
}

type ctx struct {
	s       *Set
	f       *field
	env     Env
	data    any
	path    string
	val     any
	present bool
	dupes   map[string]int
}

func (c *ctx) run() []Error {
	if c.f.sometimes && !c.present {
		return nil
	}
	if c.excluded() {
		return nil
	}
	blank := !c.present || (c.val == nil && c.f.nullable)
	if str, ok := c.val.(string); ok && strings.TrimSpace(str) == "" {
		blank = true
	}
	var out []Error
	for _, r := range c.f.rules {
		spec := checks[r.name]
		if spec.fn == nil || (blank && !spec.implicit) {
			continue
		}
		ok, repl := spec.fn(c, r)
		if ok {
			continue
		}
		out = append(out, Error{Field: c.path, Rule: r.name, Message: c.message(r, repl)})
		if c.f.bail {
			break
		}
	}
	return out
}

// other reads another field; a * in its name takes this field's index
func (c *ctx) other(name string) (any, bool) {
	if strings.Contains(name, "*") {
		pat, cur, segs := strings.Split(c.f.path, "."), strings.Split(c.path, "."), strings.Split(name, ".")
		for i, s := range segs {
			if s == "*" && i < len(pat) && i < len(cur) && pat[i] == "*" {
				segs[i] = cur[i]
			}
		}
		name = strings.Join(segs, ".")
	}
	return lookup(c.data, name)
}

// expand turns a pattern with * into the concrete paths present in data
func expand(data any, pattern string) []string {
	if !strings.Contains(pattern, "*") {
		return []string{pattern}
	}
	var out []string
	var walk func(cur any, segs, prefix []string)
	walk = func(cur any, segs, prefix []string) {
		if len(segs) == 0 {
			out = append(out, strings.Join(prefix, "."))
			return
		}
		seg, rest := segs[0], segs[1:]
		if seg != "*" {
			next, _ := child(cur, seg)
			walk(next, rest, append(prefix[:len(prefix):len(prefix)], seg))
			return
		}
		switch t := cur.(type) {
		case []any:
			for i, x := range t {
				walk(x, rest, append(prefix[:len(prefix):len(prefix)], strconv.Itoa(i)))
			}
		case map[string]any:
			keys := make([]string, 0, len(t))
			for k := range t {
				keys = append(keys, k)
			}
			sort.Strings(keys)
			for _, k := range keys {
				walk(t[k], rest, append(prefix[:len(prefix):len(prefix)], k))
			}
		}
	}
	walk(data, strings.Split(pattern, "."), nil)
	return out
}

func child(cur any, seg string) (any, bool) {
	switch t := cur.(type) {
	case map[string]any:
		v, ok := t[seg]
		return v, ok
	case []any:
		i, err := strconv.Atoi(seg)
		if err != nil || i < 0 || i >= len(t) {
			return nil, false
		}
		return t[i], true
	}
	return nil, false
}

func lookup(data any, path string) (any, bool) {
	cur, ok := data, true
	for _, seg := range strings.Split(path, ".") {
		if cur, ok = child(cur, seg); !ok {
			return nil, false
		}
	}
	return cur, true
}

func (c *ctx) message(r rule, repl []string) string {
	kind := c.kind()
	pat := c.f.path
	msg := ""
	for _, k := range []string{c.path + "." + r.name, pat + "." + r.name, r.name} {
		if m, ok := c.s.messages[k]; ok {
			msg = m
			break
		}
	}
	if msg == "" {
		if m, ok := defaults[r.name+"."+kind]; ok {
			msg = m
		} else if m, ok := defaults[r.name]; ok {
			msg = m
		} else {
			msg = "The :attribute field is invalid."
		}
	}
	pairs := append([]string{":attribute", strings.ReplaceAll(c.path, "_", " ")}, repl...)
	return strings.NewReplacer(pairs...).Replace(msg)
}

func toString(v any) string {
	switch t := v.(type) {
	case nil:
		return ""
	case string:
		return t
	case float64:
		return strconv.FormatFloat(t, 'f', -1, 64)
	case bool:
		return strconv.FormatBool(t)
	case json.Number:
		return t.String()
	case int:
		return strconv.Itoa(t)
	}
	b, _ := json.Marshal(v)
	return string(b)
}
