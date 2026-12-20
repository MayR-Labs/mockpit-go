package mock

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"

	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/jsonschema"
	"github.com/MayR-Labs/mockpit-go/internal/rules"
)

// validator checks requests against JSON Schemas
type validator struct {
	body, query, headers *jsonschema.Schema
	queryTypes           map[string]string
	bodyTypes            map[string]string
	rules                *rules.Set
	status               int
}

func (e *Engine) compileValidate(v *config.Validate) (*validator, error) {
	if v == nil {
		return nil, nil
	}
	out := &validator{status: v.Status}
	if out.status == 0 {
		out.status = http.StatusUnprocessableEntity
	}
	load := func(part string, raw json.RawMessage) (*jsonschema.Schema, []byte, error) {
		if len(raw) == 0 {
			return nil, nil, nil
		}
		var file string
		if json.Unmarshal(raw, &file) == nil {
			data, err := e.readData(file)
			if err != nil {
				return nil, nil, fmt.Errorf("%s: %w", part, err)
			}
			raw = data
		}
		s, err := jsonschema.Compile(part+".json", raw)
		if err != nil {
			return nil, nil, fmt.Errorf("%s: %w", part, err)
		}
		return s, raw, nil
	}
	var err error
	var qraw, braw []byte
	if out.body, braw, err = load("body", v.Body); err != nil {
		return nil, err
	}
	if out.query, qraw, err = load("query", v.Query); err != nil {
		return nil, err
	}
	if out.headers, _, err = load("headers", v.Headers); err != nil {
		return nil, err
	}
	if len(v.Rules) > 0 {
		if out.rules, err = rules.Compile(v.Rules, v.Messages); err != nil {
			return nil, err
		}
	}
	out.queryTypes = propertyTypes(qraw)
	out.bodyTypes = propertyTypes(braw)
	return out, nil
}

// propertyTypes reads the top-level property types, used to turn query
// strings into numbers, booleans and lists before validating
func propertyTypes(schema []byte) map[string]string {
	var s struct {
		Properties map[string]struct {
			Type any `json:"type"`
		} `json:"properties"`
	}
	out := map[string]string{}
	if json.Unmarshal(schema, &s) != nil {
		return out
	}
	for k, p := range s.Properties {
		switch t := p.Type.(type) {
		case string:
			out[k] = t
		case []any:
			for _, x := range t {
				if x != "null" {
					out[k] = str(x)
					break
				}
			}
		}
	}
	return out
}

func coerce(s, typ string) any {
	switch typ {
	case "integer", "number":
		if f, err := strconv.ParseFloat(s, 64); err == nil {
			return f
		}
	case "boolean":
		if b, err := strconv.ParseBool(s); err == nil {
			return b
		}
	}
	return s
}

func (v *validator) check(req *Request) *apiError {
	var details []ErrorDetail
	add := func(where string, ds []jsonschema.Detail) {
		for _, d := range ds {
			details = append(details, ErrorDetail{Location: where, Field: d.Location, Message: d.Message})
		}
	}
	if v.body != nil {
		if req.Kind == BodyJSON && req.JSONErr != nil {
			return &apiError{Status: http.StatusBadRequest, Code: "invalid_json", Message: "The request body is not valid JSON: " + req.JSONErr.Error()}
		}
		if req.Kind == BodyXML || req.Kind == BodyBinary || (req.Kind == BodyText && len(bytes.TrimSpace(req.Raw)) > 0) {
			return &apiError{Status: http.StatusUnsupportedMediaType, Code: "unsupported_media_type", Message: "Send the body as JSON or a form, not " + req.ContentType}
		}
		var body any
		if req.Kind != BodyNone && req.Kind != BodyText {
			body = req.Body()
		}
		if m, isForm := body.(map[string]any); isForm && req.Kind != BodyJSON {
			for k, x := range m {
				if s, ok := x.(string); ok {
					m[k] = coerce(s, v.bodyTypes[k])
				}
			}
		}
		if body == nil {
			return &apiError{Status: http.StatusBadRequest, Code: "body_required", Message: "The request needs a body"}
		}
		add("body", v.body.Validate(body))
	}
	if v.query != nil {
		q := map[string]any{}
		for k, vals := range req.Query {
			typ := v.queryTypes[k]
			if typ == "array" {
				q[k] = toAny(vals)
				continue
			}
			q[k] = coerce(vals[0], typ)
		}
		add("query", v.query.Validate(q))
	}
	if v.headers != nil {
		h := map[string]any{}
		for k, vals := range req.Headers {
			h[strings.ToLower(k)] = vals[0]
		}
		add("headers", v.headers.Validate(h))
	}
	if v.rules != nil {
		if ae := v.checkRules(req, &details); ae != nil {
			return ae
		}
	}
	if len(details) == 0 {
		return nil
	}
	return &apiError{Status: v.status, Code: "validation_failed", Message: "The request is invalid", Details: details}
}

// checkRules runs the Laravel-style rules on the query merged with the body
func (v *validator) checkRules(req *Request, details *[]ErrorDetail) *apiError {
	if req.Kind == BodyJSON && req.JSONErr != nil {
		return &apiError{Status: http.StatusBadRequest, Code: "invalid_json", Message: "The request body is not valid JSON: " + req.JSONErr.Error()}
	}
	input := map[string]any{}
	for k, vals := range req.Query {
		if len(vals) == 1 {
			input[k] = vals[0]
		} else {
			input[k] = toAny(vals)
		}
	}
	var data any = input
	if req.Kind != BodyNone && req.Kind != BodyText {
		switch b := req.Body().(type) {
		case map[string]any:
			for k, x := range b {
				input[k] = x
			}
		case nil:
		default:
			data = b // a top-level list: rules use paths like *.name
		}
	}
	for _, e := range v.rules.Validate(data) {
		where := "body"
		if top, _, _ := strings.Cut(e.Field, "."); req.Query.Has(top) {
			if m, ok := req.Body().(map[string]any); !ok || m[top] == nil {
				where = "query"
			}
		}
		*details = append(*details, ErrorDetail{Location: where, Field: e.Field, Message: e.Message})
	}
	return nil
}
