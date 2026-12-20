package mock

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/MayR-Labs/mockpit-go/internal/config"
)

// pattern is a compiled route path
type pattern struct {
	segs []segment
	rest bool // ends in **
}

type segment struct {
	literal string
	param   string // name for :name / {name}
	any     bool   // *
}

func compilePattern(p string) pattern {
	var pt pattern
	for _, s := range splitPath(p) {
		switch {
		case s == "**":
			pt.rest = true
		case s == "*":
			pt.segs = append(pt.segs, segment{any: true})
		case strings.HasPrefix(s, ":") && len(s) > 1:
			pt.segs = append(pt.segs, segment{param: s[1:]})
		case strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") && len(s) > 2:
			pt.segs = append(pt.segs, segment{param: s[1 : len(s)-1]})
		default:
			pt.segs = append(pt.segs, segment{literal: s})
		}
	}
	return pt
}

func splitPath(p string) []string {
	p = strings.Trim(p, "/")
	if p == "" {
		return nil
	}
	return strings.Split(p, "/")
}

// match returns the path parameters when path fits the pattern
func (pt pattern) match(path string) (map[string]string, bool) {
	segs := splitPath(path)
	if len(segs) < len(pt.segs) || (!pt.rest && len(segs) != len(pt.segs)) {
		return nil, false
	}
	params := map[string]string{}
	for i, s := range pt.segs {
		switch {
		case s.param != "":
			params[s.param] = segs[i]
		case s.any:
		default:
			if s.literal != segs[i] {
				return nil, false
			}
		}
	}
	if pt.rest {
		params["**"] = strings.Join(segs[len(pt.segs):], "/")
	}
	return params, true
}

// matcher is a compiled config.Match
type matcher struct {
	conds []cond
}

type cond struct {
	where string // params, query, headers, cookies, body, form, text
	key   string
	test  valueTest
}

// valueTest checks the values found (none when absent)
type valueTest func(vals []any, found bool) bool

func compileMatch(m *config.Match) (*matcher, error) {
	if m == nil {
		return nil, nil
	}
	out := &matcher{}
	add := func(where string, mm map[string]any) error {
		keys := make([]string, 0, len(mm))
		for k := range mm {
			keys = append(keys, k)
		}
		sort.Strings(keys)
		for _, k := range keys {
			t, err := compileTest(mm[k])
			if err != nil {
				return fmt.Errorf("%s.%s: %w", where, k, err)
			}
			key := k
			if where == "headers" {
				key = strings.ToLower(k)
			}
			out.conds = append(out.conds, cond{where: where, key: key, test: t})
		}
		return nil
	}
	for _, p := range []struct {
		where string
		m     map[string]any
	}{{"params", m.Params}, {"query", m.Query}, {"headers", m.Headers}, {"cookies", m.Cookies}, {"body", m.Body}, {"form", m.Form}} {
		if err := add(p.where, p.m); err != nil {
			return nil, err
		}
	}
	if m.Text != nil {
		t, err := compileTest(m.Text)
		if err != nil {
			return nil, fmt.Errorf("text: %w", err)
		}
		out.conds = append(out.conds, cond{where: "text", test: t})
	}
	return out, nil
}

func (m *matcher) ok(r *Request) bool {
	if m == nil {
		return true
	}
	for _, c := range m.conds {
		vals, found := r.lookup(c.where, c.key)
		if !c.test(vals, found) {
			return false
		}
	}
	return true
}

func (r *Request) lookup(where, key string) ([]any, bool) {
	strs := func(v []string) ([]any, bool) { return toAny(v), len(v) > 0 }
	switch where {
	case "params":
		v, ok := r.Params[key]
		return []any{v}, ok
	case "query":
		return strs(r.Query[key])
	case "headers":
		return strs(r.Headers.Values(key))
	case "cookies":
		v, ok := r.Cookies[key]
		return []any{v}, ok
	case "form":
		return strs(r.Form[key])
	case "body":
		if r.Kind == BodyForm || r.Kind == BodyMultipart {
			return strs(r.Form[key])
		}
		v, ok := lookupPath(r.JSON, key)
		return []any{v}, ok
	case "text":
		return []any{string(r.Raw)}, len(r.Raw) > 0
	}
	return nil, false
}

// compileTest turns a matcher spec into a test. Literals compare as strings
// (so 1 matches "1"), a list means one of, an object holds operators.
func compileTest(spec any) (valueTest, error) {
	switch s := spec.(type) {
	case nil:
		return func(_ []any, found bool) bool { return !found }, nil
	case []any:
		return anyValue(func(v any) bool { return oneOf(v, s) }), nil
	case map[string]any:
		var tests []valueTest
		for op, arg := range s {
			t, err := opTest(op, arg)
			if err != nil {
				return nil, err
			}
			tests = append(tests, t)
		}
		return func(vals []any, found bool) bool {
			for _, t := range tests {
				if !t(vals, found) {
					return false
				}
			}
			return true
		}, nil
	default:
		return anyValue(func(v any) bool { return str(v) == str(s) }), nil
	}
}

func anyValue(f func(any) bool) valueTest {
	return func(vals []any, found bool) bool {
		if !found {
			return false
		}
		for _, v := range vals {
			if f(v) {
				return true
			}
		}
		return false
	}
}

func opTest(op string, arg any) (valueTest, error) {
	argStr := str(arg)
	num := func(cmp func(a, b float64) bool) (valueTest, error) {
		b, ok := toFloat(arg)
		if !ok {
			return nil, fmt.Errorf("%s needs a number", op)
		}
		return anyValue(func(v any) bool {
			a, ok := toFloat(v)
			return ok && cmp(a, b)
		}), nil
	}
	switch op {
	case "equals":
		return anyValue(func(v any) bool { return str(v) == argStr }), nil
	case "not":
		return func(vals []any, found bool) bool {
			for _, v := range vals {
				if found && str(v) == argStr {
					return false
				}
			}
			return true
		}, nil
	case "contains":
		return anyValue(func(v any) bool { return strings.Contains(str(v), argStr) }), nil
	case "startsWith":
		return anyValue(func(v any) bool { return strings.HasPrefix(str(v), argStr) }), nil
	case "endsWith":
		return anyValue(func(v any) bool { return strings.HasSuffix(str(v), argStr) }), nil
	case "regex":
		re, err := regexp.Compile(argStr)
		if err != nil {
			return nil, err
		}
		return anyValue(func(v any) bool { return re.MatchString(str(v)) }), nil
	case "exists":
		want, _ := arg.(bool)
		return func(_ []any, found bool) bool { return found == want }, nil
	case "oneOf":
		list, ok := arg.([]any)
		if !ok {
			return nil, fmt.Errorf("oneOf needs a list")
		}
		return anyValue(func(v any) bool { return oneOf(v, list) }), nil
	case "gt":
		return num(func(a, b float64) bool { return a > b })
	case "gte":
		return num(func(a, b float64) bool { return a >= b })
	case "lt":
		return num(func(a, b float64) bool { return a < b })
	case "lte":
		return num(func(a, b float64) bool { return a <= b })
	}
	return nil, fmt.Errorf("unknown operator %q", op)
}

func oneOf(v any, list []any) bool {
	for _, l := range list {
		if str(v) == str(l) {
			return true
		}
	}
	return false
}

// str renders a value the way matching and templates compare it
func str(v any) string {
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
	case map[string]any, []any:
		b, _ := json.Marshal(t)
		return string(b)
	}
	return fmt.Sprint(v)
}

func toFloat(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case string:
		f, err := strconv.ParseFloat(t, 64)
		return f, err == nil
	}
	return 0, false
}
