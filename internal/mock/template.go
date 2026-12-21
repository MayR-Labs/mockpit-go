package mock

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"strconv"
	"strings"
	"text/template"
	"time"

	"github.com/MayR-Labs/mockpit-go/internal/fake"
)

// funcs are available in every templated string
var funcs = template.FuncMap{
	"uuid":      fake.UUID,
	"name":      fake.Name,
	"firstName": fake.FirstName,
	"lastName":  fake.LastName,
	"username":  fake.Username,
	"email":     fake.Email,
	"phone":     fake.Phone,
	"company":   fake.Company,
	"city":      fake.City,
	"country":   fake.Country,
	"street":    fake.Street,
	"url":       fake.URL,
	"ip":        fake.IP,
	"word":      fake.Word,
	"sentence":  fake.Sentence,
	"paragraph": fake.Paragraph,
	"bool":      fake.Bool,
	"lorem": func(n ...int) string {
		if len(n) == 0 {
			return fake.Words(8)
		}
		return fake.Words(n[0])
	},
	"number": func(a ...any) int {
		switch len(a) {
		case 0:
			return fake.Number(1, 1000)
		case 1:
			return fake.Number(0, toInt(a[0]))
		}
		return fake.Number(toInt(a[0]), toInt(a[1]))
	},
	"float": func(min, max any, decimals ...int) float64 {
		d := 2
		if len(decimals) > 0 {
			d = decimals[0]
		}
		f, _ := strconv.ParseFloat(strconv.FormatFloat(fake.FloatBetween(toF(min), toF(max)), 'f', d, 64), 64)
		return f
	},
	"fake": func(kind string) (any, error) {
		g, ok := fake.Generators[kind]
		if !ok {
			return nil, fmt.Errorf("fake: unknown kind %q", kind)
		}
		return g(), nil
	},
	"now": func(layout ...string) string { return formatTime(time.Now(), layout) },
	"date": func(args ...string) (string, error) {
		// date [offset] [layout]: offset like -7d, +2h, 30m; layout a Go layout or iso, rfc3339, unix
		t, layout := time.Now(), []string{"2006-01-02"}
		if len(args) > 0 && args[0] != "" {
			d, err := parseOffset(args[0])
			if err != nil {
				return "", err
			}
			t = t.Add(d)
		}
		if len(args) > 1 {
			layout = args[1:]
		}
		return formatTime(t, layout), nil
	},
	"pastDate":  func(layout ...string) string { return formatTime(fake.Date(), layout) },
	"timestamp": func() int64 { return time.Now().Unix() },
	"pick": func(items ...any) any {
		if len(items) == 1 {
			if list, ok := items[0].([]any); ok {
				items = list
			}
		}
		if len(items) == 0 {
			return nil
		}
		return items[fake.IntN(len(items))]
	},
	"repeat": func(n any) []int {
		out := make([]int, toInt(n))
		for i := range out {
			out[i] = i
		}
		return out
	},
	"json": func(v any) (string, error) {
		b, err := json.Marshal(v)
		return string(b), err
	},
	"get": func(v any, path string) any {
		out, _ := lookupPath(v, path)
		return out
	},
	"default": func(def, v any) any {
		if v == nil || v == "" {
			return def
		}
		return v
	},
	"int":    toInt,
	"string": str,
	"upper":  strings.ToUpper,
	"lower":  strings.ToLower,
	"trim":   strings.TrimSpace,
	"replace": func(old, new, s string) string {
		return strings.ReplaceAll(s, old, new)
	},
	"contains": func(sub, s string) bool { return strings.Contains(s, sub) },
	"split":    func(sep, s string) []string { return strings.Split(s, sep) },
	"join":     func(sep string, v []string) string { return strings.Join(v, sep) },
	"base64":   func(s string) string { return base64.StdEncoding.EncodeToString([]byte(s)) },
	"add":      func(a, b any) float64 { return toF(a) + toF(b) },
	"sub":      func(a, b any) float64 { return toF(a) - toF(b) },
	"mul":      func(a, b any) float64 { return toF(a) * toF(b) },
	"div":      func(a, b any) float64 { return toF(a) / toF(b) },
	"mod":      func(a, b any) int { return toInt(a) % max(toInt(b), 1) },
	"seq":      func(i int) int { return i + 1 },
	"last":     func(i int, n any) bool { return i == toInt(n)-1 },
	"list":     func(items ...any) []any { return items },
}

func toInt(v any) int {
	switch t := v.(type) {
	case int:
		return t
	case int64:
		return int(t)
	case float64:
		return int(t)
	case string:
		i, _ := strconv.Atoi(strings.TrimSpace(t))
		return i
	}
	return 0
}

func toF(v any) float64 {
	f, _ := toFloat(v)
	if i, ok := v.(int64); ok {
		f = float64(i)
	}
	return f
}

func formatTime(t time.Time, layout []string) string {
	l := "2006-01-02T15:04:05Z07:00"
	if len(layout) > 0 && layout[0] != "" {
		l = layout[0]
	}
	switch strings.ToLower(l) {
	case "iso", "rfc3339":
		return t.UTC().Format(time.RFC3339)
	case "unix":
		return strconv.FormatInt(t.Unix(), 10)
	case "unixms":
		return strconv.FormatInt(t.UnixMilli(), 10)
	case "http":
		return t.UTC().Format(time.RFC1123)
	}
	return t.Format(l)
}

func parseOffset(s string) (time.Duration, error) {
	if strings.HasSuffix(s, "d") {
		n, err := strconv.Atoi(strings.TrimSuffix(strings.TrimPrefix(s, "+"), "d"))
		if err != nil {
			return 0, fmt.Errorf("date offset %q: %w", s, err)
		}
		return time.Duration(n) * 24 * time.Hour, nil
	}
	return time.ParseDuration(strings.TrimPrefix(s, "+"))
}

// templates compiles strings into one template namespace that also holds the
// partials, so {{ template "partial" . }} works anywhere
type templates struct {
	root *template.Template
	n    int
}

func newTemplates(partials map[string]string) (*templates, error) {
	root := template.New("").Funcs(funcs).Option("missingkey=zero")
	for name, text := range partials {
		if _, err := root.New(name).Parse(text); err != nil {
			return nil, fmt.Errorf("partial %q: %w", name, err)
		}
	}
	return &templates{root: root}, nil
}

// text is a string that may be a template
type text struct {
	plain string
	t     *template.Template
}

func (ts *templates) compile(s string, plain bool) (text, error) {
	if plain || !strings.Contains(s, "{{") {
		return text{plain: s}, nil
	}
	ts.n++
	t, err := ts.root.New(fmt.Sprintf("#%d", ts.n)).Parse(s)
	if err != nil {
		return text{}, err
	}
	return text{t: t}, nil
}

func (t text) render(data map[string]any) (string, error) {
	if t.t == nil {
		return t.plain, nil
	}
	var b bytes.Buffer
	if err := t.t.Execute(&b, data); err != nil {
		return "", err
	}
	return strings.ReplaceAll(b.String(), "<no value>", ""), nil
}

func (t text) isZero() bool { return t.t == nil && t.plain == "" }

// jsonTemplate is a JSON value whose strings are templates. A string of the
// form "{{= expr }}" is replaced by the expression's output as raw JSON
// (numbers, objects, lists), falling back to a string when it isn't JSON.
type jsonTemplate struct {
	raw   json.RawMessage
	nodes *jnode // nil when nothing is templated
}

type jnode struct {
	kind  byte // o object, a array, s string, r raw literal
	keys  []string
	items []*jnode
	str   text
	raw   bool // {{= }}: insert as raw JSON
	lit   json.RawMessage
}

func (ts *templates) compileJSON(raw json.RawMessage, plain bool) (*jsonTemplate, error) {
	jt := &jsonTemplate{raw: raw}
	if plain || !bytes.Contains(raw, []byte("{{")) {
		return jt, nil
	}
	dec := json.NewDecoder(bytes.NewReader(raw))
	dec.UseNumber()
	n, err := ts.parseNode(dec)
	if err != nil {
		return nil, err
	}
	jt.nodes = n
	return jt, nil
}

func (ts *templates) parseNode(dec *json.Decoder) (*jnode, error) {
	tok, err := dec.Token()
	if err != nil {
		return nil, err
	}
	switch t := tok.(type) {
	case json.Delim:
		n := &jnode{kind: 'a'}
		if t == '{' {
			n.kind = 'o'
		}
		for dec.More() {
			if n.kind == 'o' {
				k, err := dec.Token()
				if err != nil {
					return nil, err
				}
				n.keys = append(n.keys, k.(string))
			}
			c, err := ts.parseNode(dec)
			if err != nil {
				return nil, err
			}
			n.items = append(n.items, c)
		}
		_, err := dec.Token() // closing delimiter
		return n, err
	case string:
		n := &jnode{kind: 's'}
		s := t
		if strings.HasPrefix(s, "{{=") && strings.HasSuffix(s, "}}") {
			n.raw, s = true, "{{"+s[3:]
		}
		n.str, err = ts.compile(s, false)
		return n, err
	default:
		b, _ := json.Marshal(t)
		return &jnode{kind: 'r', lit: b}, nil
	}
}

func (jt *jsonTemplate) render(data map[string]any) ([]byte, error) {
	if jt.nodes == nil {
		return jt.raw, nil
	}
	var b bytes.Buffer
	err := jt.nodes.write(&b, data)
	return b.Bytes(), err
}

func (n *jnode) write(b *bytes.Buffer, data map[string]any) error {
	switch n.kind {
	case 'o', 'a':
		open, close := byte('['), byte(']')
		if n.kind == 'o' {
			open, close = '{', '}'
		}
		b.WriteByte(open)
		for i, c := range n.items {
			if i > 0 {
				b.WriteByte(',')
			}
			if n.kind == 'o' {
				k, _ := json.Marshal(n.keys[i])
				b.Write(k)
				b.WriteByte(':')
			}
			if err := c.write(b, data); err != nil {
				return err
			}
		}
		b.WriteByte(close)
	case 's':
		s, err := n.str.render(data)
		if err != nil {
			return err
		}
		if n.raw && json.Valid([]byte(strings.TrimSpace(s))) && strings.TrimSpace(s) != "" {
			b.WriteString(strings.TrimSpace(s))
			return nil
		}
		enc := json.NewEncoder(b)
		enc.SetEscapeHTML(false)
		if err := enc.Encode(s); err != nil {
			return err
		}
		b.Truncate(b.Len() - 1) // Encode adds a newline
	default:
		b.Write(n.lit)
	}
	return nil
}

// Preview renders a template against a sample request (GET /users/42?page=2
// with a small JSON body), for editors to show what a snippet gives
func Preview(s string) (string, error) {
	s = strings.Replace(s, "{{=", "{{", 1)
	t, err := template.New("preview").Funcs(funcs).Option("missingkey=zero").Parse(s)
	if err != nil {
		return "", err
	}
	req := &Request{
		Method: "POST", Path: "/users/42", Params: map[string]string{"id": "42"},
		Query:   map[string][]string{"page": {"2"}},
		Headers: map[string][]string{"X-Request-Id": {"req-7f3a"}, "Content-Type": {"application/json"}},
		Cookies: map[string]string{"session": "abc123"}, ContentType: "application/json", Kind: BodyJSON,
		JSON:     map[string]any{"name": "Ada Lovelace", "email": "ada@example.com", "tags": []any{"admin", "beta"}},
		Raw:      []byte(`{"name":"Ada Lovelace","email":"ada@example.com","tags":["admin","beta"]}`),
		RemoteIP: "203.0.113.7",
	}
	var b bytes.Buffer
	if err := t.Execute(&b, req.data()); err != nil {
		return "", err
	}
	return strings.ReplaceAll(b.String(), "<no value>", ""), nil
}
