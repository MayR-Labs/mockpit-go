package mock

import (
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log"
	"mime"
	"net/http"
	"os"
	"path"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/MayR-Labs/mockpit-go/internal/config"
)

type response struct {
	name        string
	when        *matcher
	weight      int
	status      int
	headers     map[string]text
	cookies     []cookie
	contentType string
	kind        string // json, text, html, xml, body, binary, file, redirect, empty
	json        *jsonTemplate
	body        text
	bin         []byte
	file        text
	download    bool
	filename    text
	redirect    text
	delay       *int
	hooks       []*webhook
}

type cookie struct {
	cfg   config.Cookie
	value text
}

var emptyResponse = &response{name: "empty", kind: "empty", status: http.StatusOK}

// resolveUse folds a response onto the chain of named templates it uses
func (e *Engine) resolveUse(r *config.Response) *config.Response {
	if r.Use == "" {
		return r
	}
	base, ok := e.set.Templates[r.Use]
	if !ok {
		return r
	}
	return mergeResponse(e.resolveUse(base), r)
}

// mergeResponse returns base with over's set fields on top. A body in over
// replaces base's body, whatever its type.
func mergeResponse(base, over *config.Response) *config.Response {
	out := *base
	out.Use = ""
	if hasBody(over) {
		out.JSON, out.Text, out.HTML, out.XML, out.Body, out.Base64, out.File, out.Redirect = nil, "", "", "", "", "", "", ""
	}
	set := func(dst *string, v string) {
		if v != "" {
			*dst = v
		}
	}
	set(&out.Name, over.Name)
	set(&out.ContentType, over.ContentType)
	set(&out.Text, over.Text)
	set(&out.HTML, over.HTML)
	set(&out.XML, over.XML)
	set(&out.Body, over.Body)
	set(&out.Base64, over.Base64)
	set(&out.File, over.File)
	set(&out.Filename, over.Filename)
	set(&out.Redirect, over.Redirect)
	if over.Webhooks != nil {
		out.Webhooks = over.Webhooks
	}
	if over.JSON != nil {
		out.JSON = over.JSON
	}
	if over.When != nil {
		out.When = over.When
	}
	if over.Weight != 0 {
		out.Weight = over.Weight
	}
	if over.Status != 0 {
		out.Status = over.Status
	}
	if over.Delay != nil {
		out.Delay = over.Delay
	}
	out.Download = out.Download || over.Download
	out.NoTemplate = out.NoTemplate || over.NoTemplate
	if len(over.Headers) > 0 {
		h := map[string]string{}
		for k, v := range base.Headers {
			h[k] = v
		}
		for k, v := range over.Headers {
			h[k] = v
		}
		out.Headers = h
	}
	if len(over.Cookies) > 0 {
		out.Cookies = append(append([]config.Cookie{}, base.Cookies...), over.Cookies...)
	}
	return &out
}

func hasBody(r *config.Response) bool {
	return r.JSON != nil || r.Text != "" || r.HTML != "" || r.XML != "" || r.Body != "" || r.Base64 != "" || r.File != "" || r.Redirect != ""
}

func (e *Engine) compileResponse(cr *config.Response) (*response, error) {
	c := e.resolveUse(cr)
	plain := c.NoTemplate
	resp := &response{name: c.Name, weight: c.Weight, status: c.Status, contentType: c.ContentType, download: c.Download || c.Filename != "", delay: c.Delay}
	if resp.weight == 0 {
		resp.weight = 1
	}
	var err error
	if resp.when, err = compileMatch(c.When); err != nil {
		return nil, fmt.Errorf("when: %w", err)
	}
	for i, h := range c.Webhooks {
		wh, err := e.compileWebhook(h, plain)
		if err != nil {
			return nil, fmt.Errorf("webhooks[%d]: %w", i, err)
		}
		resp.hooks = append(resp.hooks, wh)
	}
	resp.headers = map[string]text{}
	for k, v := range c.Headers {
		if resp.headers[k], err = e.tpl.compile(v, plain); err != nil {
			return nil, fmt.Errorf("header %s: %w", k, err)
		}
	}
	for _, ck := range c.Cookies {
		v, err := e.tpl.compile(ck.Value, plain)
		if err != nil {
			return nil, fmt.Errorf("cookie %s: %w", ck.Name, err)
		}
		resp.cookies = append(resp.cookies, cookie{cfg: ck, value: v})
	}
	compileText := func(kind, s string) error {
		resp.kind = kind
		resp.body, err = e.tpl.compile(s, plain)
		return err
	}
	switch {
	case c.Redirect != "":
		resp.kind = "redirect"
		resp.redirect, err = e.tpl.compile(c.Redirect, plain)
		if resp.status == 0 {
			resp.status = http.StatusFound
		}
	case c.File != "":
		resp.kind = "file"
		if resp.file, err = e.tpl.compile(c.File, plain); err == nil {
			resp.filename, err = e.tpl.compile(c.Filename, plain)
		}
	case c.JSON != nil:
		resp.kind = "json"
		resp.json, err = e.tpl.compileJSON(c.JSON, plain)
	case c.Text != "":
		err = compileText("text", c.Text)
	case c.HTML != "":
		err = compileText("html", c.HTML)
	case c.XML != "":
		err = compileText("xml", c.XML)
	case c.Body != "":
		err = compileText("body", c.Body)
	case c.Base64 != "":
		resp.kind = "binary"
		resp.bin, err = base64.StdEncoding.DecodeString(c.Base64)
	default:
		resp.kind = "empty"
	}
	if err != nil {
		return nil, err
	}
	if resp.status == 0 {
		resp.status = http.StatusOK
	}
	return resp, nil
}

var defaultTypes = map[string]string{
	"json": "application/json",
	"text": "text/plain; charset=utf-8",
	"html": "text/html; charset=utf-8",
	"xml":  "application/xml; charset=utf-8",
}

func (e *Engine) writeResponse(w http.ResponseWriter, r *http.Request, req *Request, resp *response) {
	data := req.data()
	if len(resp.hooks) > 0 {
		defer e.fireWebhooks(resp.hooks, data)
	}
	h := w.Header()
	for k, v := range resp.headers {
		s, err := v.render(data)
		if err != nil {
			e.templateFailed(w, r, req, err)
			return
		}
		h.Set(k, s)
	}
	for _, c := range resp.cookies {
		v, err := c.value.render(data)
		if err != nil {
			e.templateFailed(w, r, req, err)
			return
		}
		http.SetCookie(w, makeCookie(c.cfg, v))
	}
	var body []byte
	switch resp.kind {
	case "empty":
		w.WriteHeader(resp.status)
		return
	case "redirect":
		loc, err := resp.redirect.render(data)
		if err != nil {
			e.templateFailed(w, r, req, err)
			return
		}
		h.Set("Location", loc)
		w.WriteHeader(resp.status)
		return
	case "file":
		e.serveFile(w, r, req, resp, data)
		return
	case "json":
		b, err := resp.json.render(data)
		if err != nil {
			e.templateFailed(w, r, req, err)
			return
		}
		body = b
	case "binary":
		body = resp.bin
	default:
		s, err := resp.body.render(data)
		if err != nil {
			e.templateFailed(w, r, req, err)
			return
		}
		body = []byte(s)
	}
	ct := resp.contentType
	if ct == "" {
		ct = defaultTypes[resp.kind]
	}
	if ct == "" {
		if json.Valid(body) {
			ct = "application/json"
		} else {
			ct = http.DetectContentType(body)
		}
	}
	if h.Get("Content-Type") == "" {
		h.Set("Content-Type", ct)
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(resp.status)
	_, _ = w.Write(body)
}

func makeCookie(c config.Cookie, value string) *http.Cookie {
	ck := &http.Cookie{Name: c.Name, Value: value, Path: c.Path, Domain: c.Domain, MaxAge: c.MaxAge, HttpOnly: c.HTTPOnly, Secure: c.Secure}
	if ck.Path == "" {
		ck.Path = "/"
	}
	switch strings.ToLower(c.SameSite) {
	case "lax":
		ck.SameSite = http.SameSiteLaxMode
	case "strict":
		ck.SameSite = http.SameSiteStrictMode
	case "none":
		ck.SameSite = http.SameSiteNoneMode
	}
	return ck
}

func (e *Engine) templateFailed(w http.ResponseWriter, r *http.Request, req *Request, err error) {
	log.Printf("template error: %v", err)
	e.writeError(w, r, req, apiError{Status: http.StatusInternalServerError, Code: "template_error", Message: err.Error()})
}

// serveFile sends a file from the data folder. Paths can't leave the folder.
// With status 200 it honours Range and conditional requests.
func (e *Engine) serveFile(w http.ResponseWriter, r *http.Request, req *Request, resp *response, data map[string]any) {
	name, err := resp.file.render(data)
	if err != nil {
		e.templateFailed(w, r, req, err)
		return
	}
	f, st, err := openData(e.dataDir, name)
	if err != nil {
		code, status := "file_error", http.StatusInternalServerError
		if errors.Is(err, fs.ErrNotExist) || errors.Is(err, errNotFile) {
			code, status = "file_not_found", http.StatusNotFound
		}
		e.writeError(w, r, req, apiError{Status: status, Code: code, Message: fmt.Sprintf("File %s: %v", name, err)})
		return
	}
	defer f.Close()
	h := w.Header()
	ct := resp.contentType
	if ct == "" {
		ct = mime.TypeByExtension(filepath.Ext(name))
	}
	if ct != "" && h.Get("Content-Type") == "" {
		h.Set("Content-Type", ct)
	}
	if resp.download {
		fn, err := resp.filename.render(data)
		if err != nil || fn == "" {
			fn = path.Base(filepath.ToSlash(name))
		}
		h.Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": fn}))
	}
	if resp.status == http.StatusOK {
		http.ServeContent(w, r, st.Name(), st.ModTime(), f)
		return
	}
	h.Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	w.WriteHeader(resp.status)
	_, _ = io.Copy(w, f)
}

var errNotFile = errors.New("not a file")

// openData opens a file inside dir; names that escape it fail
func openData(dir, name string) (*os.File, os.FileInfo, error) {
	root, err := os.OpenRoot(dir)
	if err != nil {
		return nil, nil, err
	}
	defer root.Close()
	f, err := root.Open(filepath.FromSlash(strings.TrimLeft(path.Clean("/"+filepath.ToSlash(name)), "/")))
	if err != nil {
		return nil, nil, err
	}
	st, err := f.Stat()
	if err != nil || st.IsDir() {
		f.Close()
		if err == nil {
			err = errNotFile
		}
		return nil, nil, err
	}
	return f, st, nil
}

// readData reads a whole file from the data folder and records it as a
// dependency
func (e *Engine) readData(name string) ([]byte, error) {
	e.deps = append(e.deps, filepath.Join(e.dataDir, filepath.FromSlash(name)))
	f, _, err := openData(e.dataDir, name)
	if err != nil {
		return nil, err
	}
	defer f.Close()
	return io.ReadAll(f)
}
