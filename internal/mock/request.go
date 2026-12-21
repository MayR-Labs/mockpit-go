package mock

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"mime"
	"mime/multipart"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

// BodyKind says how a request body was understood
const (
	BodyNone      = "none"
	BodyJSON      = "json"
	BodyForm      = "form"
	BodyMultipart = "multipart"
	BodyText      = "text"
	BodyXML       = "xml"
	BodyBinary    = "binary"
)

// UploadedFile describes a multipart file part
type UploadedFile struct {
	Field       string `json:"field"`
	Filename    string `json:"filename"`
	ContentType string `json:"contentType"`
	Size        int    `json:"size"`
	Content     []byte `json:"-"`
}

// Request is an incoming request in the shape matching and templates use
type Request struct {
	Method      string
	Path        string // without the base path
	Params      map[string]string
	Query       url.Values
	Headers     http.Header
	Cookies     map[string]string
	ContentType string // media type, lowercased, no parameters
	Kind        string // one of the Body* constants
	Raw         []byte
	JSON        any   // decoded JSON body
	JSONErr     error // set when a JSON body didn't parse
	Form        url.Values
	Files       []UploadedFile
	RemoteIP    string
	Auth        map[string]any // set by auth: claims, username, token or key
	password    string         // basic auth password, for current_password
	cached      map[string]any
}

// data is the template data, built once per request
func (r *Request) data() map[string]any {
	if r.cached == nil {
		r.cached = r.templateData()
	}
	return r.cached
}

var errTooLarge = errors.New("request body too large")

// readRequest reads and parses r's body according to its Content-Type
func readRequest(r *http.Request, path string, limit int64) (*Request, error) {
	req := &Request{
		Method:  r.Method,
		Path:    path,
		Params:  map[string]string{},
		Query:   r.URL.Query(),
		Headers: r.Header,
		Cookies: map[string]string{},
		Kind:    BodyNone,
		Form:    url.Values{},
	}
	req.RemoteIP = clientIP(r)
	for _, c := range r.Cookies() {
		req.Cookies[c.Name] = c.Value
	}
	if r.Body != nil {
		raw, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
		if err != nil {
			return nil, err
		}
		if int64(len(raw)) > limit {
			return nil, errTooLarge
		}
		req.Raw = raw
	}
	mt, params, _ := mime.ParseMediaType(r.Header.Get("Content-Type"))
	req.ContentType = strings.ToLower(mt)
	if len(req.Raw) == 0 {
		return req, nil
	}
	switch {
	case mt == "application/json" || strings.HasSuffix(mt, "+json"):
		req.Kind = BodyJSON
		dec := json.NewDecoder(bytes.NewReader(req.Raw))
		if err := dec.Decode(&req.JSON); err != nil {
			req.JSONErr = err
		} else if dec.More() {
			req.JSONErr = errors.New("unexpected data after the JSON value")
		}
	case mt == "application/x-www-form-urlencoded":
		req.Kind = BodyForm
		form, err := url.ParseQuery(string(req.Raw))
		if err == nil {
			req.Form = form
		}
	case mt == "multipart/form-data":
		req.Kind = BodyMultipart
		mr := multipart.NewReader(bytes.NewReader(req.Raw), params["boundary"])
		for {
			part, err := mr.NextPart()
			if err != nil {
				break
			}
			data, _ := io.ReadAll(part)
			if part.FileName() != "" {
				req.Files = append(req.Files, UploadedFile{
					Field: part.FormName(), Filename: part.FileName(),
					ContentType: part.Header.Get("Content-Type"), Size: len(data), Content: data,
				})
			} else {
				req.Form.Add(part.FormName(), string(data))
			}
			part.Close()
		}
	case strings.Contains(mt, "xml"):
		req.Kind = BodyXML
	case strings.HasPrefix(mt, "text/") || mt == "":
		req.Kind = BodyText
	default:
		req.Kind = BodyBinary
	}
	return req, nil
}

func restoreBody(r *http.Request, raw []byte) {
	r.Body = io.NopCloser(bytes.NewReader(raw))
	r.ContentLength = int64(len(raw))
}

func clientIP(r *http.Request) string {
	host := r.RemoteAddr
	if i := strings.LastIndexByte(host, ':'); i >= 0 {
		host = host[:i]
	}
	return strings.Trim(host, "[]")
}

// Body returns the body as templates and matchers see it: decoded JSON, the
// form fields, or the text
func (r *Request) Body() any {
	switch r.Kind {
	case BodyJSON:
		return r.JSON
	case BodyForm, BodyMultipart:
		m := map[string]any{}
		for k, v := range r.Form {
			if len(v) == 1 {
				m[k] = v[0]
			} else {
				m[k] = toAny(v)
			}
		}
		for _, f := range r.Files {
			m[f.Field] = map[string]any{"filename": f.Filename, "contentType": f.ContentType, "size": f.Size}
		}
		return m
	case BodyText, BodyXML:
		return string(r.Raw)
	}
	return nil
}

func toAny(v []string) []any {
	out := make([]any, len(v))
	for i, s := range v {
		out[i] = s
	}
	return out
}

// lookupPath walks a dot path (a.b.0.c) through decoded JSON
func lookupPath(v any, path string) (any, bool) {
	if path == "" || path == "." {
		return v, true
	}
	for _, key := range strings.Split(path, ".") {
		switch t := v.(type) {
		case map[string]any:
			var ok bool
			if v, ok = t[key]; !ok {
				return nil, false
			}
		case []any:
			i, err := strconv.Atoi(key)
			if err != nil || i < 0 || i >= len(t) {
				return nil, false
			}
			v = t[i]
		default:
			return nil, false
		}
	}
	return v, true
}

// templateData is what {{ . }} holds in templates
func (r *Request) templateData() map[string]any {
	first := func(v map[string][]string) map[string]string {
		m := make(map[string]string, len(v))
		for k, vals := range v {
			if len(vals) > 0 {
				m[k] = vals[0]
			}
		}
		return m
	}
	headers := map[string]string{}
	for k, v := range r.Headers {
		if len(v) > 0 {
			headers[strings.ToLower(k)] = v[0]
		}
	}
	files := make([]map[string]any, len(r.Files))
	for i, f := range r.Files {
		files[i] = map[string]any{"field": f.Field, "filename": f.Filename, "contentType": f.ContentType, "size": f.Size}
	}
	body := r.Body()
	if body == nil {
		body = map[string]any{} // so .body.field is empty rather than an error
	}
	return map[string]any{
		"method":   r.Method,
		"path":     r.Path,
		"params":   r.Params,
		"query":    first(r.Query),
		"queryAll": map[string][]string(r.Query),
		"headers":  headers,
		"cookies":  r.Cookies,
		"body":     body,
		"form":     first(r.Form),
		"files":    files,
		"raw":      string(r.Raw),
		"ip":       r.RemoteIP,
		"auth":     r.Auth,
	}
}
