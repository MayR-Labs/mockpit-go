// Package rules checks request input against Laravel-style validation rules
// such as "required|string|min:12|max:60". Field names are dot paths into
// the input (user.email, items.*.qty); * matches every element of a list.
package rules

import (
	"encoding/json"
	"fmt"
	"regexp"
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
	fmt  string         // date_format as a Go layout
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

// Field describes one field's rules for documentation (OpenAPI)
type Field struct {
	Path  string
	Rules map[string][]string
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
		f := &field{path: k}
		for _, r := range rs {
			if err := compileRule(&r); err != nil {
				return nil, fmt.Errorf("rules.%s: %s: %w", k, r.name, err)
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
		s.fields = append(s.fields, f)
	}
	return s, nil
}

// Fields lists the compiled rules (for docs)
func (s *Set) Fields() []Field {
	out := make([]Field, 0, len(s.fields))
	for _, f := range s.fields {
		m := map[string][]string{}
		for _, r := range f.rules {
			m[r.name] = r.args
		}
		out = append(out, Field{Path: f.path, Rules: m})
	}
	return out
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
			s, ok := x.(string)
			if !ok {
				return nil, fmt.Errorf("a rule list holds strings, got %v", x)
			}
			out = append(out, parseRule(strings.TrimSpace(s)))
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
	case "regex", "not_regex", "date_format":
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
		r.fmt = phpLayout(r.args[0])
	case "size", "min", "max", "between", "digits", "digits_between", "min_digits", "max_digits", "multiple_of":
		for _, a := range r.args {
			if _, err := strconv.ParseFloat(a, 64); err != nil {
				return fmt.Errorf("%q is not a number", a)
			}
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
func (s *Set) Validate(data any) []Error {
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
			c := &ctx{s: s, f: f, data: data, path: p, val: v, present: present, dupes: dupes}
			out = append(out, c.run()...)
		}
	}
	return out
}

func distinctKey(v any, f *field) string {
	b, _ := json.Marshal(v)
	for _, r := range f.rules {
		if r.name == "distinct" && len(r.args) > 0 && r.args[0] == "ignore_case" {
			return strings.ToLower(string(b))
		}
	}
	return string(b)
}

type ctx struct {
	s       *Set
	f       *field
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
