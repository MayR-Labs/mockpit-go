package rules

import (
	"encoding/json"
	"math"
	"net"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"
	"unicode"
)

type checkFn func(c *ctx, r rule) (bool, []string)

type checkSpec struct {
	fn       checkFn
	implicit bool // runs even when the field is missing or empty
	minArgs  int
	example  string
}

var checks map[string]checkSpec

func init() {
	pass := checkSpec{} // modifiers: no check of their own
	checks = map[string]checkSpec{
		"bail": pass, "nullable": pass, "sometimes": pass,

		// presence
		"required":             {fn: func(c *ctx, _ rule) (bool, []string) { return !c.empty(), nil }, implicit: true},
		"present":              {fn: func(c *ctx, _ rule) (bool, []string) { return c.present, nil }, implicit: true},
		"filled":               {fn: func(c *ctx, _ rule) (bool, []string) { return !c.present || !c.empty(), nil }, implicit: true},
		"missing":              {fn: func(c *ctx, _ rule) (bool, []string) { return !c.present, nil }, implicit: true},
		"prohibited":           {fn: func(c *ctx, _ rule) (bool, []string) { return c.empty(), nil }, implicit: true},
		"required_if":          {fn: when(true, (*ctx).otherIn, (*ctx).notEmpty), implicit: true, minArgs: 2, example: "required_if:type,company"},
		"required_unless":      {fn: when(false, (*ctx).otherIn, (*ctx).notEmpty), implicit: true, minArgs: 2, example: "required_unless:type,person"},
		"required_with":        {fn: with(false, false), implicit: true, minArgs: 1, example: "required_with:email"},
		"required_with_all":    {fn: with(true, false), implicit: true, minArgs: 1, example: "required_with_all:a,b"},
		"required_without":     {fn: with(false, true), implicit: true, minArgs: 1, example: "required_without:phone"},
		"required_without_all": {fn: with(true, true), implicit: true, minArgs: 1, example: "required_without_all:a,b"},
		"required_if_accepted": {fn: func(c *ctx, r rule) (bool, []string) {
			return !anyOther(c, r.args, isAccepted) || !c.empty(), []string{":other", strings.Join(r.args, ", ")}
		}, implicit: true, minArgs: 1, example: "required_if_accepted:terms"},
		"prohibited_if":     {fn: when(true, (*ctx).otherIn, (*ctx).isEmpty), implicit: true, minArgs: 2, example: "prohibited_if:type,person"},
		"prohibited_unless": {fn: when(false, (*ctx).otherIn, (*ctx).isEmpty), implicit: true, minArgs: 2, example: "prohibited_unless:type,company"},
		"missing_if":        {fn: when(true, (*ctx).otherIn, func(c *ctx) bool { return !c.present }), implicit: true, minArgs: 2, example: "missing_if:type,person"},
		"accepted":          {fn: func(c *ctx, _ rule) (bool, []string) { return isAccepted(c.val), nil }, implicit: true},
		"declined":          {fn: func(c *ctx, _ rule) (bool, []string) { return isDeclined(c.val), nil }, implicit: true},
		"accepted_if":       {fn: when(true, (*ctx).otherIn, func(c *ctx) bool { return isAccepted(c.val) }), implicit: true, minArgs: 2, example: "accepted_if:role,admin"},
		"declined_if":       {fn: when(true, (*ctx).otherIn, func(c *ctx) bool { return isDeclined(c.val) }), implicit: true, minArgs: 2, example: "declined_if:role,guest"},

		// types
		"string": {fn: func(c *ctx, _ rule) (bool, []string) { _, ok := c.val.(string); return ok, nil }},
		"integer": {fn: func(c *ctx, r rule) (bool, []string) {
			if strict(r) {
				f, ok := c.val.(float64)
				return ok && f == math.Trunc(f), nil
			}
			return isInt(c.val), nil
		}},
		"numeric": {fn: func(c *ctx, r rule) (bool, []string) {
			if strict(r) {
				_, ok := c.val.(float64)
				return ok, nil
			}
			_, ok := toNum(c.val)
			return ok, nil
		}},
		"boolean": {fn: func(c *ctx, r rule) (bool, []string) {
			if _, ok := c.val.(bool); ok {
				return true, nil
			}
			if strict(r) {
				return false, nil
			}
			return slices.Contains([]string{"0", "1", "true", "false"}, toString(c.val)), nil
		}},
		"array": {fn: func(c *ctx, r rule) (bool, []string) {
			switch t := c.val.(type) {
			case []any:
				return len(r.args) == 0, nil
			case map[string]any:
				for k := range t {
					if len(r.args) > 0 && !slices.Contains(r.args, k) {
						return false, nil
					}
				}
				return true, nil
			}
			return false, nil
		}},
		"list": {fn: func(c *ctx, _ rule) (bool, []string) { _, ok := c.val.([]any); return ok, nil }},
		"json": {fn: func(c *ctx, _ rule) (bool, []string) {
			s, ok := c.val.(string)
			return ok && json.Valid([]byte(s)), nil
		}},

		// sizes
		"size": {fn: func(c *ctx, r rule) (bool, []string) {
			n, _ := c.size()
			return n == num(r.args[0]), []string{":size", r.args[0]}
		}, minArgs: 1, example: "size:10"},
		"min": {fn: func(c *ctx, r rule) (bool, []string) {
			n, ok := c.size()
			return ok && n >= num(r.args[0]), []string{":min", r.args[0]}
		}, minArgs: 1, example: "min:3"},
		"max": {fn: func(c *ctx, r rule) (bool, []string) {
			n, ok := c.size()
			return ok && n <= num(r.args[0]), []string{":max", r.args[0]}
		}, minArgs: 1, example: "max:255"},
		"between": {fn: func(c *ctx, r rule) (bool, []string) {
			n, ok := c.size()
			return ok && n >= num(r.args[0]) && n <= num(r.args[1]), []string{":min", r.args[0], ":max", r.args[1]}
		}, minArgs: 2, example: "between:1,10"},
		"gt":  {fn: compare(func(a, b float64) bool { return a > b }), minArgs: 1, example: "gt:0 or gt:other_field"},
		"gte": {fn: compare(func(a, b float64) bool { return a >= b }), minArgs: 1, example: "gte:1"},
		"lt":  {fn: compare(func(a, b float64) bool { return a < b }), minArgs: 1, example: "lt:100"},
		"lte": {fn: compare(func(a, b float64) bool { return a <= b }), minArgs: 1, example: "lte:100"},
		"digits": {fn: func(c *ctx, r rule) (bool, []string) {
			s := toString(c.val)
			return allDigits(s) && float64(len(s)) == num(r.args[0]), []string{":digits", r.args[0]}
		}, minArgs: 1, example: "digits:4"},
		"digits_between": {fn: func(c *ctx, r rule) (bool, []string) {
			s := toString(c.val)
			l := float64(len(s))
			return allDigits(s) && l >= num(r.args[0]) && l <= num(r.args[1]), []string{":min", r.args[0], ":max", r.args[1]}
		}, minArgs: 2, example: "digits_between:4,6"},
		"min_digits": {fn: func(c *ctx, r rule) (bool, []string) {
			s := strings.TrimLeft(toString(c.val), "-")
			return allDigits(s) && float64(len(s)) >= num(r.args[0]), []string{":min", r.args[0]}
		}, minArgs: 1, example: "min_digits:3"},
		"max_digits": {fn: func(c *ctx, r rule) (bool, []string) {
			s := strings.TrimLeft(toString(c.val), "-")
			return allDigits(s) && float64(len(s)) <= num(r.args[0]), []string{":max", r.args[0]}
		}, minArgs: 1, example: "max_digits:5"},
		"decimal": {fn: func(c *ctx, r rule) (bool, []string) {
			if _, ok := toNum(c.val); !ok {
				return false, []string{":decimal", strings.Join(r.args, "-")}
			}
			_, frac, _ := strings.Cut(toString(c.val), ".")
			lo, hi := num(r.args[0]), num(r.args[0])
			if len(r.args) > 1 {
				hi = num(r.args[1])
			}
			n := float64(len(frac))
			return n >= lo && n <= hi, []string{":decimal", strings.Join(r.args, "-")}
		}, minArgs: 1, example: "decimal:2"},
		"multiple_of": {fn: func(c *ctx, r rule) (bool, []string) {
			v, ok := toNum(c.val)
			m := num(r.args[0])
			if !ok || m == 0 {
				return false, []string{":value", r.args[0]}
			}
			q := v / m
			return math.Abs(q-math.Round(q)) < 1e-9, []string{":value", r.args[0]}
		}, minArgs: 1, example: "multiple_of:5"},

		// strings
		"email": {fn: func(c *ctx, r rule) (bool, []string) { return checkEmail(toString(c.val), r.args), nil }},
		"url": {fn: func(c *ctx, r rule) (bool, []string) {
			u, err := url.Parse(toString(c.val))
			if err != nil || u.Scheme == "" || u.Host == "" {
				return false, nil
			}
			return len(r.args) == 0 || slices.Contains(r.args, u.Scheme), nil
		}},
		"uuid": {fn: func(c *ctx, r rule) (bool, []string) {
			s, ok := c.val.(string)
			if !ok || !uuidRe.MatchString(s) {
				return false, nil
			}
			if len(r.args) == 0 {
				return true, nil
			}
			if r.args[0] == "max" {
				return strings.EqualFold(s, "ffffffff-ffff-ffff-ffff-ffffffffffff"), nil
			}
			return s[14:15] == r.args[0], nil
		}},
		"ulid":      {fn: matches(regexp.MustCompile(`^[0-7][0-9A-HJKMNP-TV-Za-hjkmnp-tv-z]{25}$`))},
		"hex_color": {fn: matches(regexp.MustCompile(`^#([0-9a-fA-F]{3,4}|[0-9a-fA-F]{6}|[0-9a-fA-F]{8})$`))},
		"ip":        {fn: func(c *ctx, _ rule) (bool, []string) { return net.ParseIP(toString(c.val)) != nil, nil }},
		"ipv4": {fn: func(c *ctx, _ rule) (bool, []string) {
			ip := net.ParseIP(toString(c.val))
			return ip != nil && ip.To4() != nil, nil
		}},
		"ipv6": {fn: func(c *ctx, _ rule) (bool, []string) {
			s := toString(c.val)
			return net.ParseIP(s) != nil && strings.Contains(s, ":"), nil
		}},
		"mac_address": {fn: func(c *ctx, _ rule) (bool, []string) { _, err := net.ParseMAC(toString(c.val)); return err == nil, nil }},
		"timezone":    {fn: func(c *ctx, r rule) (bool, []string) { return checkTimezone(toString(c.val), r.args), nil }},
		"alpha": {fn: runes(func(r rune, ascii bool) bool {
			if ascii {
				return r < 128 && unicode.IsLetter(r)
			}
			return unicode.IsLetter(r) || unicode.IsMark(r)
		})},
		"alpha_num": {fn: runes(func(r rune, ascii bool) bool {
			if ascii {
				return r < 128 && (unicode.IsLetter(r) || unicode.IsDigit(r))
			}
			return unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsNumber(r)
		})},
		"alpha_dash": {fn: runes(func(r rune, ascii bool) bool {
			if ascii && r >= 128 {
				return false
			}
			return unicode.IsLetter(r) || unicode.IsMark(r) || unicode.IsNumber(r) || r == '-' || r == '_'
		})},
		"ascii":             {fn: runes(func(r rune, _ bool) bool { return r < 128 })},
		"lowercase":         {fn: func(c *ctx, _ rule) (bool, []string) { s := toString(c.val); return s == strings.ToLower(s), nil }},
		"uppercase":         {fn: func(c *ctx, _ rule) (bool, []string) { s := toString(c.val); return s == strings.ToUpper(s), nil }},
		"starts_with":       {fn: affix(strings.HasPrefix, true), minArgs: 1, example: "starts_with:+234"},
		"ends_with":         {fn: affix(strings.HasSuffix, true), minArgs: 1, example: "ends_with:.com"},
		"doesnt_start_with": {fn: affix(strings.HasPrefix, false), minArgs: 1, example: "doesnt_start_with:admin"},
		"doesnt_end_with":   {fn: affix(strings.HasSuffix, false), minArgs: 1, example: "doesnt_end_with:.exe"},
		"regex": {fn: func(c *ctx, r rule) (bool, []string) {
			s, ok := c.val.(string)
			return ok && r.re.MatchString(s), nil
		}, minArgs: 1, example: "regex:/^[a-z]+$/i"},
		"not_regex": {fn: func(c *ctx, r rule) (bool, []string) {
			s, ok := c.val.(string)
			return ok && !r.re.MatchString(s), nil
		}, minArgs: 1, example: "not_regex:/admin/"},

		// lists and other fields
		"in": {fn: func(c *ctx, r rule) (bool, []string) {
			return everyValue(c.val, func(s string) bool { return slices.Contains(r.args, s) }), []string{":values", strings.Join(r.args, ", ")}
		}, minArgs: 1, example: "in:draft,published"},
		"not_in": {fn: func(c *ctx, r rule) (bool, []string) {
			return everyValue(c.val, func(s string) bool { return !slices.Contains(r.args, s) }), nil
		}, minArgs: 1, example: "not_in:admin,root"},
		"in_array": {fn: func(c *ctx, r rule) (bool, []string) {
			s := toString(c.val)
			for _, p := range expand(c.data, r.args[0]) {
				if v, ok := lookup(c.data, p); ok && toString(v) == s {
					return true, []string{":other", r.args[0]}
				}
			}
			return false, []string{":other", r.args[0]}
		}, minArgs: 1, example: "in_array:allowed.*"},
		"distinct": {fn: func(c *ctx, _ rule) (bool, []string) {
			return c.dupes == nil || c.val == nil || c.dupes[distinctKey(c.val, c.f)] <= 1, nil
		}},
		"same": {fn: func(c *ctx, r rule) (bool, []string) {
			o, _ := c.other(r.args[0])
			return equal(c.val, o), []string{":other", r.args[0]}
		}, minArgs: 1, example: "same:password"},
		"different": {fn: func(c *ctx, r rule) (bool, []string) {
			o, _ := c.other(r.args[0])
			return !equal(c.val, o), []string{":other", r.args[0]}
		}, minArgs: 1, example: "different:old_password"},
		"confirmed": {fn: func(c *ctx, r rule) (bool, []string) {
			name := c.path + "_confirmation"
			if len(r.args) > 0 {
				name = r.args[0]
			}
			o, _ := lookup(c.data, name)
			return equal(c.val, o), nil
		}},

		// dates
		"date": {fn: func(c *ctx, _ rule) (bool, []string) { _, ok := parseDate(toString(c.val)); return ok, nil }},
		"date_format": {fn: func(c *ctx, r rule) (bool, []string) {
			s := toString(c.val)
			for _, l := range r.fmts {
				if t, err := time.Parse(l, s); err == nil && t.Format(l) == s {
					return true, []string{":format", strings.Join(r.args, ", ")}
				}
			}
			return false, []string{":format", strings.Join(r.args, ", ")}
		}, minArgs: 1, example: "date_format:Y-m-d"},
		"before":          {fn: dateCmp(func(a, b time.Time) bool { return a.Before(b) }), minArgs: 1, example: "before:tomorrow"},
		"before_or_equal": {fn: dateCmp(func(a, b time.Time) bool { return !a.After(b) }), minArgs: 1, example: "before_or_equal:today"},
		"after":           {fn: dateCmp(func(a, b time.Time) bool { return a.After(b) }), minArgs: 1, example: "after:start_date"},
		"after_or_equal":  {fn: dateCmp(func(a, b time.Time) bool { return !a.Before(b) }), minArgs: 1, example: "after_or_equal:today"},
		"date_equals":     {fn: dateCmp(func(a, b time.Time) bool { return a.Equal(b) }), minArgs: 1, example: "date_equals:today"},
	}
	for k, v := range moreChecks() {
		checks[k] = v
	}
}

var uuidRe = regexp.MustCompile(`^[0-9a-fA-F]{8}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{4}-[0-9a-fA-F]{12}$`)

func strict(r rule) bool { return len(r.args) > 0 && r.args[0] == "strict" }

func (c *ctx) empty() bool {
	if !c.present || c.val == nil {
		return true
	}
	switch t := c.val.(type) {
	case string:
		return strings.TrimSpace(t) == ""
	case []any:
		return len(t) == 0
	case map[string]any:
		return len(t) == 0
	}
	return false
}

func (c *ctx) notEmpty() bool { return !c.empty() }
func (c *ctx) isEmpty() bool  { return c.empty() }

// otherIn: the field named first has one of the other values
func (c *ctx) otherIn(args []string) bool {
	o, _ := c.other(args[0])
	return slices.Contains(args[1:], toString(o))
}

// when applies test only if cond(args) == want; otherwise the rule passes
func when(want bool, cond func(*ctx, []string) bool, test func(*ctx) bool) checkFn {
	return func(c *ctx, r rule) (bool, []string) {
		repl := []string{":other", r.args[0], ":values", strings.Join(r.args[1:], ", "), ":value", strings.Join(r.args[1:], ", ")}
		if cond(c, r.args) != want {
			return true, repl
		}
		return test(c), repl
	}
}

// with: required when (all|any) of the others are (missing|present)
func with(all, without bool) checkFn {
	return func(c *ctx, r rule) (bool, []string) {
		hits := 0
		for _, name := range r.args {
			o, ok := c.other(name)
			filled := ok && !(&ctx{val: o, present: true}).empty()
			if filled != without {
				hits++
			}
		}
		trigger := hits > 0
		if all {
			trigger = hits == len(r.args)
		}
		return !trigger || !c.empty(), []string{":values", strings.Join(r.args, " / ")}
	}
}

func isAccepted(v any) bool {
	return slices.Contains([]string{"yes", "on", "1", "true"}, strings.ToLower(toString(v)))
}

func isDeclined(v any) bool {
	return slices.Contains([]string{"no", "off", "0", "false"}, strings.ToLower(toString(v)))
}

func toNum(v any) (float64, bool) {
	switch t := v.(type) {
	case float64:
		return t, true
	case int:
		return float64(t), true
	case json.Number:
		f, err := t.Float64()
		return f, err == nil
	case string:
		f, err := strconv.ParseFloat(strings.TrimSpace(t), 64)
		return f, err == nil && !math.IsNaN(f) && !math.IsInf(f, 0)
	}
	return 0, false
}

func isInt(v any) bool {
	if s, ok := v.(string); ok {
		_, err := strconv.ParseInt(strings.TrimSpace(s), 10, 64)
		return err == nil
	}
	f, ok := toNum(v)
	return ok && f == math.Trunc(f)
}

func num(s string) float64 { f, _ := strconv.ParseFloat(s, 64); return f }

// kind is how sizes are measured: numeric, array or string
func (c *ctx) kind() string {
	switch c.val.(type) {
	case *File:
		return "file"
	case []any, map[string]any:
		return "array"
	case float64, int, json.Number:
		return "numeric"
	}
	if c.f.numeric {
		if _, ok := toNum(c.val); ok {
			return "numeric"
		}
	}
	return "string"
}

// size is the number compared by size, min, max and between
func (c *ctx) size() (float64, bool) {
	switch t := c.val.(type) {
	case *File:
		return float64(t.Size) / 1024, true
	case []any:
		return float64(len(t)), true
	case map[string]any:
		return float64(len(t)), true
	case string:
		if c.f.numeric {
			if f, ok := toNum(t); ok {
				return f, true
			}
		}
		return float64(len([]rune(t))), true
	case nil:
		return 0, false
	}
	if f, ok := toNum(c.val); ok {
		return f, true
	}
	return float64(len([]rune(toString(c.val)))), true
}

func compare(op func(a, b float64) bool) checkFn {
	return func(c *ctx, r rule) (bool, []string) {
		a, ok := c.size()
		if !ok {
			return false, []string{":value", r.args[0]}
		}
		if o, present := c.other(r.args[0]); present {
			oc := &ctx{f: c.f, val: o, present: true}
			b, _ := oc.size()
			return op(a, b), []string{":value", toString(b)}
		}
		b, err := strconv.ParseFloat(r.args[0], 64)
		return err == nil && op(a, b), []string{":value", r.args[0]}
	}
}

func matches(re *regexp.Regexp) checkFn {
	return func(c *ctx, _ rule) (bool, []string) { s, ok := c.val.(string); return ok && re.MatchString(s), nil }
}

func runes(ok func(r rune, ascii bool) bool) checkFn {
	return func(c *ctx, rl rule) (bool, []string) {
		ascii := len(rl.args) > 0 && rl.args[0] == "ascii"
		s, isStr := c.val.(string)
		if !isStr {
			if _, isNum := c.val.(float64); !isNum {
				return false, nil
			}
			s = toString(c.val)
		}
		for _, r := range s {
			if !ok(r, ascii) {
				return false, nil
			}
		}
		return true, nil
	}
}

func affix(has func(s, a string) bool, want bool) checkFn {
	return func(c *ctx, r rule) (bool, []string) {
		s := toString(c.val)
		hit := slices.ContainsFunc(r.args, func(a string) bool { return has(s, a) })
		return hit == want, []string{":values", strings.Join(r.args, ", ")}
	}
}

func everyValue(v any, ok func(string) bool) bool {
	if list, isList := v.([]any); isList {
		for _, x := range list {
			if !ok(toString(x)) {
				return false
			}
		}
		return true
	}
	return ok(toString(v))
}

func allDigits(s string) bool {
	if s == "" {
		return false
	}
	for _, r := range s {
		if r < '0' || r > '9' {
			return false
		}
	}
	return true
}

func equal(a, b any) bool { return toString(a) == toString(b) && (a == nil) == (b == nil) }

var dateLayouts = []string{time.RFC3339Nano, "2006-01-02T15:04:05", "2006-01-02T15:04", "2006-01-02 15:04:05", "2006-01-02 15:04", "2006-01-02",
	time.RFC1123Z, time.RFC1123, time.RFC850, "01/02/2006", "2 January 2006", "January 2, 2006", "Jan 2, 2006", "2 Jan 2006"}

func parseDate(s string) (time.Time, bool) {
	s = strings.TrimSpace(s)
	now := time.Now()
	day := time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, time.Local)
	switch strings.ToLower(s) {
	case "now":
		return now, true
	case "today":
		return day, true
	case "tomorrow":
		return day.AddDate(0, 0, 1), true
	case "yesterday":
		return day.AddDate(0, 0, -1), true
	}
	for _, l := range dateLayouts {
		if t, err := time.ParseInLocation(l, s, time.Local); err == nil {
			return t, true
		}
	}
	return time.Time{}, false
}

func dateCmp(op func(a, b time.Time) bool) checkFn {
	return func(c *ctx, r rule) (bool, []string) {
		repl := []string{":date", r.args[0]}
		a, ok := parseDate(toString(c.val))
		if !ok {
			return false, repl
		}
		ref := r.args[0]
		if o, present := c.other(ref); present {
			ref = toString(o)
		}
		b, ok := parseDate(ref)
		return ok && op(a, b), repl
	}
}

// phpLayout converts a PHP date format (Y-m-d H:i:s) into a Go layout; a
// format that already looks like a Go layout is kept
func phpLayout(f string) string {
	if strings.Contains(f, "2006") {
		return f
	}
	m := map[rune]string{'d': "02", 'D': "Mon", 'j': "2", 'l': "Monday", 'F': "January", 'M': "Jan", 'm': "01", 'n': "1",
		'Y': "2006", 'y': "06", 'a': "pm", 'A': "PM", 'g': "3", 'G': "15", 'h': "03", 'H': "15", 'i': "04", 's': "05",
		'u': ".000000", 'v': ".000", 'T': "MST", 'P': "-07:00", 'O': "-0700", 'c': time.RFC3339, 'r': time.RFC1123Z}
	var b strings.Builder
	esc := false
	for _, r := range f {
		if esc {
			b.WriteRune(r)
			esc = false
			continue
		}
		if r == '\\' {
			esc = true
			continue
		}
		if s, ok := m[r]; ok {
			b.WriteString(s)
		} else {
			b.WriteRune(r)
		}
	}
	return b.String()
}

// defaults are Laravel's English messages
var defaults = map[string]string{
	"required": "The :attribute field is required.", "present": "The :attribute field must be present.",
	"filled": "The :attribute field must have a value.", "missing": "The :attribute field must be missing.",
	"prohibited": "The :attribute field is prohibited.", "missing_if": "The :attribute field must be missing when :other is :value.",
	"required_if": "The :attribute field is required when :other is :value.", "required_unless": "The :attribute field is required unless :other is in :values.",
	"required_with": "The :attribute field is required when :values is present.", "required_with_all": "The :attribute field is required when :values are present.",
	"required_without": "The :attribute field is required when :values is not present.", "required_without_all": "The :attribute field is required when none of :values are present.",
	"required_if_accepted": "The :attribute field is required when :other is accepted.",
	"prohibited_if":        "The :attribute field is prohibited when :other is :value.", "prohibited_unless": "The :attribute field is prohibited unless :other is in :values.",
	"accepted": "The :attribute field must be accepted.", "accepted_if": "The :attribute field must be accepted when :other is :value.",
	"declined": "The :attribute field must be declined.", "declined_if": "The :attribute field must be declined when :other is :value.",
	"string": "The :attribute field must be a string.", "integer": "The :attribute field must be an integer.",
	"numeric": "The :attribute field must be a number.", "boolean": "The :attribute field must be true or false.",
	"array": "The :attribute field must be an array.", "list": "The :attribute field must be a list.", "json": "The :attribute field must be a valid JSON string.",
	"size.numeric": "The :attribute field must be :size.", "size.string": "The :attribute field must be :size characters.", "size.array": "The :attribute field must contain :size items.",
	"min.numeric": "The :attribute field must be at least :min.", "min.string": "The :attribute field must be at least :min characters.", "min.array": "The :attribute field must have at least :min items.",
	"max.numeric": "The :attribute field must not be greater than :max.", "max.string": "The :attribute field must not be greater than :max characters.", "max.array": "The :attribute field must not have more than :max items.",
	"size.file": "The :attribute field must be :size kilobytes.", "min.file": "The :attribute field must be at least :min kilobytes.",
	"max.file": "The :attribute field must not be greater than :max kilobytes.", "between.file": "The :attribute field must be between :min and :max kilobytes.",
	"gt.file": "The :attribute field must be greater than :value kilobytes.", "gte.file": "The :attribute field must be greater than or equal to :value kilobytes.",
	"lt.file": "The :attribute field must be less than :value kilobytes.", "lte.file": "The :attribute field must be less than or equal to :value kilobytes.",
	"between.numeric": "The :attribute field must be between :min and :max.", "between.string": "The :attribute field must be between :min and :max characters.", "between.array": "The :attribute field must have between :min and :max items.",
	"gt.numeric": "The :attribute field must be greater than :value.", "gt.string": "The :attribute field must be greater than :value characters.", "gt.array": "The :attribute field must have more than :value items.",
	"gte.numeric": "The :attribute field must be greater than or equal to :value.", "gte.string": "The :attribute field must be greater than or equal to :value characters.", "gte.array": "The :attribute field must have :value items or more.",
	"lt.numeric": "The :attribute field must be less than :value.", "lt.string": "The :attribute field must be less than :value characters.", "lt.array": "The :attribute field must have less than :value items.",
	"lte.numeric": "The :attribute field must be less than or equal to :value.", "lte.string": "The :attribute field must be less than or equal to :value characters.", "lte.array": "The :attribute field must not have more than :value items.",
	"digits": "The :attribute field must be :digits digits.", "digits_between": "The :attribute field must be between :min and :max digits.",
	"min_digits": "The :attribute field must have at least :min digits.", "max_digits": "The :attribute field must not have more than :max digits.",
	"decimal": "The :attribute field must have :decimal decimal places.", "multiple_of": "The :attribute field must be a multiple of :value.",
	"email": "The :attribute field must be a valid email address.", "url": "The :attribute field must be a valid URL.",
	"uuid": "The :attribute field must be a valid UUID.", "ulid": "The :attribute field must be a valid ULID.",
	"hex_color": "The :attribute field must be a valid hexadecimal color.", "ip": "The :attribute field must be a valid IP address.",
	"ipv4": "The :attribute field must be a valid IPv4 address.", "ipv6": "The :attribute field must be a valid IPv6 address.",
	"mac_address": "The :attribute field must be a valid MAC address.", "timezone": "The :attribute field must be a valid timezone.",
	"alpha": "The :attribute field must only contain letters.", "alpha_num": "The :attribute field must only contain letters and numbers.",
	"alpha_dash": "The :attribute field must only contain letters, numbers, dashes, and underscores.", "ascii": "The :attribute field must only contain single-byte alphanumeric characters and symbols.",
	"lowercase": "The :attribute field must be lowercase.", "uppercase": "The :attribute field must be uppercase.",
	"starts_with": "The :attribute field must start with one of the following: :values.", "ends_with": "The :attribute field must end with one of the following: :values.",
	"doesnt_start_with": "The :attribute field must not start with one of the following: :values.", "doesnt_end_with": "The :attribute field must not end with one of the following: :values.",
	"regex": "The :attribute field format is invalid.", "not_regex": "The :attribute field format is invalid.",
	"in": "The selected :attribute is invalid.", "not_in": "The selected :attribute is invalid.", "in_array": "The :attribute field must exist in :other.",
	"distinct": "The :attribute field has a duplicate value.", "same": "The :attribute field must match :other.",
	"different": "The :attribute field and :other must be different.", "confirmed": "The :attribute field confirmation does not match.",
	"date": "The :attribute field must be a valid date.", "date_format": "The :attribute field must match the format :format.",
	"before": "The :attribute field must be a date before :date.", "before_or_equal": "The :attribute field must be a date before or equal to :date.",
	"after": "The :attribute field must be a date after :date.", "after_or_equal": "The :attribute field must be a date after or equal to :date.",
	"date_equals": "The :attribute field must be a date equal to :date.",
}
