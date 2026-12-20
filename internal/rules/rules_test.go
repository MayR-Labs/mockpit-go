package rules

import (
	"encoding/json"
	"strings"
	"testing"
)

func run(t *testing.T, spec, input string) []Error {
	t.Helper()
	var sp map[string]any
	var in any
	if err := json.Unmarshal([]byte(spec), &sp); err != nil {
		t.Fatal(err)
	}
	if err := json.Unmarshal([]byte(input), &in); err != nil {
		t.Fatal(err)
	}
	s, err := Compile(sp, map[string]string{"email.required": "Email please"})
	if err != nil {
		t.Fatal(err)
	}
	return s.Validate(in)
}

func fields(errs []Error) string {
	var out []string
	for _, e := range errs {
		out = append(out, e.Field+":"+e.Rule)
	}
	return strings.Join(out, " ")
}

func TestRules(t *testing.T) {
	cases := []struct{ spec, in, want string }{
		{`{"name":{"type":"string","min":12,"max":60}}`, `{"name":"short"}`, "name:min"},
		{`{"name":"required|string|min:3"}`, `{}`, "name:required"},
		{`{"name":"string|min:3"}`, `{}`, ""},
		{`{"name":"string|min:3"}`, `{"name":""}`, ""},
		{`{"age":"integer|min:18"}`, `{"age":"17"}`, "age:min"},
		{`{"age":"integer|between:18,65"}`, `{"age":30}`, ""},
		{`{"tags":"array|max:2"}`, `{"tags":[1,2,3]}`, "tags:max"},
		{`{"email":"required|email"}`, `{"email":"nope"}`, "email:email"},
		{`{"status":"in:draft,published"}`, `{"status":"x"}`, "status:in"},
		{`{"items.*.qty":"required|integer|gte:1"}`, `{"items":[{"qty":2},{"qty":0},{}]}`, "items.1.qty:gte items.2.qty:required"},
		{`{"ids.*":"distinct"}`, `{"ids":[1,2,1]}`, "ids.0:distinct ids.2:distinct"},
		{`{"password":"required|confirmed"}`, `{"password":"a","password_confirmation":"b"}`, "password:confirmed"},
		{`{"company":"required_if:type,business"}`, `{"type":"business"}`, "company:required_if"},
		{`{"company":"required_if:type,business"}`, `{"type":"person"}`, ""},
		{`{"phone":"required_without:email"}`, `{}`, "phone:required_without"},
		{`{"code":["regex:/^[a-z]+|[0-9]+$/i"]}`, `{"code":"ABC"}`, ""},
		{`{"dob":"date|before:today"}`, `{"dob":"2999-01-01"}`, "dob:before"},
		{`{"d":"date_format:Y-m-d"}`, `{"d":"2024-13-01"}`, "d:date_format"},
		{`{"bio":"nullable|string|max:5"}`, `{"bio":null}`, ""},
		{`{"x":"bail|integer|min:5"}`, `{"x":"a"}`, "x:integer"},
		{`{"slug":"alpha_dash|lowercase"}`, `{"slug":"Hello World"}`, "slug:alpha_dash slug:lowercase"},
		{`{"id":"uuid"}`, `{"id":"7c9e6679-7425-40de-944b-e07fc1f90ae7"}`, ""},
		{`{"terms":"accepted"}`, `{"terms":"no"}`, "terms:accepted"},
	}
	for _, c := range cases {
		if got := fields(run(t, c.spec, c.in)); got != c.want {
			t.Errorf("%s with %s: got %q, want %q", c.spec, c.in, got, c.want)
		}
	}
}

func TestMessages(t *testing.T) {
	errs := run(t, `{"first_name":"min:3","email":"required"}`, `{"first_name":"Al"}`)
	if len(errs) != 2 || errs[0].Message != "Email please" || errs[1].Message != "The first name field must be at least 3 characters." {
		t.Fatalf("%+v", errs)
	}
}

func TestCompileErrors(t *testing.T) {
	for _, spec := range []map[string]any{{"a": "nope"}, {"a": "min"}, {"a": "min:x"}, {"a": "regex:/(?=a)/"}} {
		if _, err := Compile(spec, nil); err == nil {
			t.Errorf("%v: want an error", spec)
		}
	}
}
