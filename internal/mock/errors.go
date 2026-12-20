package mock

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"

	"github.com/MayR-Labs/mockpit-go/internal/config"
)

// apiError is an error mockpit answers with itself
type apiError struct {
	Status  int
	Code    string
	Message string
	Details []ErrorDetail
	Headers map[string]string
}

// ErrorDetail is one problem with a request (validation)
type ErrorDetail struct {
	Location string `json:"location"` // body, query, headers
	Field    string `json:"field"`    // JSON pointer, "" for the whole part
	Message  string `json:"message"`
}

type errorFormat struct {
	format      string
	tmpl        text
	contentType string
}

func newErrorFormat(c *config.ErrorFormat, ts *templates) (*errorFormat, error) {
	f := &errorFormat{format: "simple"}
	if c == nil {
		return f, nil
	}
	if c.Format != "" {
		f.format = c.Format
	}
	f.contentType = c.ContentType
	if f.format == "custom" {
		if c.Template == "" {
			return nil, fmt.Errorf("format custom needs a template")
		}
		t, err := ts.compile(c.Template, false)
		if err != nil {
			return nil, err
		}
		f.tmpl = t
	}
	return f, nil
}

func (e *Engine) writeError(w http.ResponseWriter, r *http.Request, req *Request, ae apiError) {
	h := w.Header()
	for k, v := range ae.Headers {
		h.Set(k, v)
	}
	details := ae.Details
	if details == nil {
		details = []ErrorDetail{}
	}
	var body []byte
	ct := "application/json"
	switch e.errs.format {
	case "problem":
		ct = "application/problem+json"
		p := map[string]any{"type": "about:blank", "title": http.StatusText(ae.Status), "status": ae.Status, "detail": ae.Message, "instance": r.URL.Path, "code": ae.Code}
		if len(ae.Details) > 0 {
			p["errors"] = details
		}
		body = marshal(p)
	case "custom":
		data := map[string]any{"status": ae.Status, "code": ae.Code, "message": ae.Message, "details": details, "method": r.Method, "path": r.URL.Path}
		if req != nil {
			data["request"] = req.data()
		}
		s, err := e.errs.tmpl.render(data)
		if err != nil {
			s = fmt.Sprintf(`{"error":"template_error","message":%q}`, err.Error())
		}
		body = []byte(s)
	default:
		body = marshal(struct {
			Error   string        `json:"error"`
			Message string        `json:"message"`
			Details []ErrorDetail `json:"details,omitempty"`
		}{ae.Code, ae.Message, ae.Details})
	}
	if e.errs.contentType != "" {
		ct = e.errs.contentType
	}
	h.Set("Content-Type", ct)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(ae.Status)
	if r.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
}

// marshal encodes JSON without escaping <, > and &
func marshal(v any) []byte {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(v)
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}
