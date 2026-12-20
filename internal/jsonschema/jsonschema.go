// Package jsonschema compiles JSON Schemas and turns validation failures
// into flat, readable details (location + message).
package jsonschema

import (
	"bytes"
	"errors"
	"fmt"
	"strings"

	js "github.com/santhosh-tekuri/jsonschema/v6"
	"github.com/santhosh-tekuri/jsonschema/v6/kind"
	"golang.org/x/text/language"
	"golang.org/x/text/message"
)

var printer = message.NewPrinter(language.English)

// Schema is a compiled schema
type Schema struct{ s *js.Schema }

// Detail is one validation failure
type Detail struct {
	Location string `json:"location"` // JSON pointer into the instance, "" for the root
	Message  string `json:"message"`
}

// Compile compiles a schema given as JSON
func Compile(name string, schemaJSON []byte) (*Schema, error) {
	doc, err := js.UnmarshalJSON(bytes.NewReader(schemaJSON))
	if err != nil {
		return nil, fmt.Errorf("schema %s: %w", name, err)
	}
	c := js.NewCompiler()
	c.DefaultDraft(js.Draft2020)
	c.AssertFormat()
	url := "mem:///" + strings.TrimLeft(name, "/")
	if err := c.AddResource(url, doc); err != nil {
		return nil, err
	}
	s, err := c.Compile(url)
	if err != nil {
		return nil, fmt.Errorf("schema %s: %w", name, err)
	}
	return &Schema{s}, nil
}

// Validate checks a decoded value (from encoding/json with float64 numbers,
// or UnmarshalJSON) and returns the failures
func (s *Schema) Validate(v any) []Detail {
	err := s.s.Validate(v)
	if err == nil {
		return nil
	}
	var ve *js.ValidationError
	if !errors.As(err, &ve) {
		return []Detail{{Message: err.Error()}}
	}
	var out []Detail
	seen := map[string]bool{}
	var walk func(e *js.ValidationError)
	walk = func(e *js.ValidationError) {
		switch e.ErrorKind.(type) {
		case *kind.OneOf, *kind.AnyOf:
			add(&out, seen, e, "doesn't match any of the allowed forms")
			return
		}
		if len(e.Causes) == 0 {
			add(&out, seen, e, e.ErrorKind.LocalizedString(printer))
			return
		}
		for _, c := range e.Causes {
			walk(c)
		}
	}
	walk(ve)
	return out
}

// ValidateJSON checks raw JSON
func (s *Schema) ValidateJSON(data []byte) ([]Detail, error) {
	v, err := js.UnmarshalJSON(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	return s.Validate(v), nil
}

func add(out *[]Detail, seen map[string]bool, e *js.ValidationError, msg string) {
	loc := ""
	if len(e.InstanceLocation) > 0 {
		loc = "/" + strings.Join(e.InstanceLocation, "/")
	}
	key := loc + "\x00" + msg
	if seen[key] {
		return
	}
	seen[key] = true
	*out = append(*out, Detail{Location: loc, Message: msg})
}
