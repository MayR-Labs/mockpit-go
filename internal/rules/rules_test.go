package rules

import (
	"bytes"
	"encoding/json"
	"image"
	pngenc "image/png"
	"os"
	"regexp"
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
		// 0.5.0 rules
		{`{"id":"uuid:4"}`, `{"id":"7c9e6679-7425-10de-944b-e07fc1f90ae7"}`, "id:uuid"},
		{`{"d":"date_format:Y-m-d,d/m/Y"}`, `{"d":"31/12/2024"}`, ""},
		{`{"name":"alpha:ascii"}`, `{"name":"Zoë"}`, "name:alpha"},
		{`{"name":"alpha"}`, `{"name":"Zoë"}`, ""},
		{`{"tz":"timezone"}`, `{"tz":"Africa/Lagos"}`, ""},
		{`{"tz":"timezone:Europe"}`, `{"tz":"Africa/Lagos"}`, "tz:timezone"},
		{`{"tz":"timezone:per_country,NG"}`, `{"tz":"Africa/Lagos"}`, ""},
		{`{"tz":"timezone:per_country,GH"}`, `{"tz":"Africa/Lagos"}`, "tz:timezone"},
		{`{"tz":"timezone"}`, `{"tz":"EST"}`, "tz:timezone"},
		{`{"tz":"timezone:all_with_bc"}`, `{"tz":"EST"}`, ""},
		{`{"e":"email"}`, `{"e":"ada@localhost"}`, ""},
		{`{"e":"email:strict"}`, `{"e":"ada@localhost"}`, "e:email"},
		{`{"e":"email:filter"}`, `{"e":"zoë@example.com"}`, "e:email"},
		{`{"e":"email:filter_unicode"}`, `{"e":"zoë@example.com"}`, ""},
		{`{"e":"email:spoof"}`, `{"e":"pаypal@example.com"}`, "e:email"},
		{`{"ids.*":"distinct"}`, `{"ids":[1,"1"]}`, "ids.0:distinct ids.1:distinct"},
		{`{"ids.*":"distinct:strict"}`, `{"ids":[1,"1"]}`, ""},
		{`{"ids.*":"distinct:ignore_case"}`, `{"ids":["a","A"]}`, "ids.0:distinct ids.1:distinct"},
		{`{"company":"present_if:type,business"}`, `{"type":"business"}`, "company:present_if"},
		{`{"company":"present_if:type,business"}`, `{"type":"business","company":null}`, ""},
		{`{"a":"present_with:b"}`, `{"b":1}`, "a:present_with"},
		{`{"a":"present_with_all:b,c"}`, `{"b":1}`, ""},
		{`{"a":"missing_with:b"}`, `{"a":1,"b":1}`, "a:missing_with"},
		{`{"a":"missing_with_all:b,c"}`, `{"a":1,"b":1}`, ""},
		{`{"a":"missing_unless:t,x"}`, `{"a":1,"t":"y"}`, "a:missing_unless"},
		{`{"a":"present_unless:t,x"}`, `{"t":"x"}`, ""},
		{`{"reason":"required_if_declined:agree"}`, `{"agree":"no"}`, "reason:required_if_declined"},
		{`{"name":"prohibited_if_accepted:anonymous"}`, `{"anonymous":true,"name":"A"}`, "name:prohibited_if_accepted"},
		{`{"name":"prohibited_if_declined:share"}`, `{"share":false,"name":"A"}`, "name:prohibited_if_declined"},
		{`{"card":"prohibits:coupon"}`, `{"card":"1","coupon":"X"}`, "card:prohibits"},
		{`{"card":"prohibits:coupon"}`, `{"coupon":"X"}`, ""},
		{`{"roles":"contains:admin,user"}`, `{"roles":["admin"]}`, "roles:contains"},
		{`{"roles":"doesnt_contain:root"}`, `{"roles":["root"]}`, "roles:doesnt_contain"},
		{`{"u":"required_array_keys:name,email"}`, `{"u":{"name":"a"}}`, "u:required_array_keys"},
		{`{"c":"in_array_keys:email,phone"}`, `{"c":{"phone":"1"}}`, ""},
		{`{"s":"enum:a,b"}`, `{"s":"c"}`, "s:enum"},
		{`{"vat":"exclude_if:type,person|required"}`, `{"type":"person"}`, ""},
		{`{"vat":"exclude_unless:type,company|required"}`, `{"type":"company"}`, "vat:required"},
		{`{"vat":"exclude_with:skip|required"}`, `{"skip":1}`, ""},
		{`{"vat":"exclude_without:need|required"}`, `{}`, ""},
		{`{"vat":"exclude|required"}`, `{}`, ""},
		{`{"contact":{"required":true,"any_of":["email","integer|min:1"]}}`, `{"contact":"ada@example.com"}`, ""},
		{`{"contact":{"required":true,"any_of":["email","integer|min:1"]}}`, `{"contact":5}`, ""},
		{`{"contact":["required",{"any_of":["email",["integer","min:1"]]}]}`, `{"contact":"nope"}`, "contact:any_of"},
		{`{"t":"required_if_accepted:a,b"}`, `{"b":"yes"}`, "t:required_if_accepted"},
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

// every rule the checker knows is in the catalog, and the other way round
// TestDocsListEveryRule keeps docs/rules.md in step with the catalog
func TestDocsListEveryRule(t *testing.T) {
	doc, err := os.ReadFile("../../docs/rules.md")
	if err != nil {
		t.Fatal(err)
	}
	for _, r := range Catalog {
		// a table cell starting with the rule: `name`, `name[:…]` or `name:…`
		if !regexp.MustCompile("(?m)^\\| (`[a-z0-9_]+`, )*`" + r.Name + "[`\\[:]").Match(doc) {
			t.Errorf("docs/rules.md doesn't list %s", r.Name)
		}
	}
	for _, g := range Groups {
		if !bytes.Contains(doc, []byte("### "+g+"\n")) {
			t.Errorf("docs/rules.md has no %q section", g)
		}
	}
}

func TestCatalogMatchesChecks(t *testing.T) {
	seen := map[string]bool{}
	groups := map[string]bool{}
	for _, g := range Groups {
		groups[g] = true
	}
	for _, r := range Catalog {
		if seen[r.Name] {
			t.Errorf("%s is listed twice", r.Name)
		}
		seen[r.Name] = true
		if _, ok := checks[r.Name]; !ok {
			t.Errorf("%s is in the catalog but has no check", r.Name)
		}
		if !groups[r.Group] {
			t.Errorf("%s: unknown group %q", r.Name, r.Group)
		}
		required := 0
		for i, p := range r.Params {
			if !p.Optional {
				required++
			}
			switch p.Kind {
			case "fields", "values", "formats", "flags", "mimetypes", "extensions", "dimensions", "rulesets":
				if i != len(r.Params)-1 {
					t.Errorf("%s: list param %s must come last", r.Name, p.Name)
				}
			case "number", "integer", "text", "choice", "field", "date", "pattern", "resource", "column":
			default:
				t.Errorf("%s: unknown param kind %q", r.Name, p.Kind)
			}
		}
		if spec := checks[r.Name]; r.Name != "any_of" && required < spec.minArgs {
			t.Errorf("%s: the check needs %d argument(s), the catalog asks for %d", r.Name, spec.minArgs, required)
		}
	}
	for name := range checks {
		if !seen[name] {
			t.Errorf("%s has a check but no catalog entry", name)
		}
	}
}

type env struct{}

func (env) Records(name string) ([]map[string]any, string, bool) {
	if name != "users" {
		return nil, "", false
	}
	return []map[string]any{{"id": 1.0, "email": "ada@example.com"}, {"id": 2.0, "email": "alan@example.com"}}, "id", true
}

func (env) Password() (string, bool) { return "s3cret", true }

func TestEnvRules(t *testing.T) {
	cases := []struct {
		spec map[string]any
		in   map[string]any
		want string
	}{
		{map[string]any{"user_id": "exists:users,id"}, map[string]any{"user_id": 2.0}, ""},
		{map[string]any{"user_id": "exists:users,id"}, map[string]any{"user_id": "9"}, "user_id:exists"},
		{map[string]any{"email": "exists:users"}, map[string]any{"email": "ada@example.com"}, ""},
		{map[string]any{"ids.*": "exists:users,id"}, map[string]any{"ids": []any{1.0, 3.0}}, "ids.1:exists"},
		{map[string]any{"email": "unique:users,email"}, map[string]any{"email": "ada@example.com"}, "email:unique"},
		{map[string]any{"email": "unique:users,email,1"}, map[string]any{"email": "ada@example.com"}, ""},
		{map[string]any{"email": "unique:users"}, map[string]any{"email": "new@example.com"}, ""},
		{map[string]any{"x": "exists:nope"}, map[string]any{"x": 1.0}, "x:exists"},
		{map[string]any{"pw": "current_password"}, map[string]any{"pw": "s3cret"}, ""},
		{map[string]any{"pw": "current_password"}, map[string]any{"pw": "guess"}, "pw:current_password"},
	}
	for _, c := range cases {
		s, err := Compile(c.spec, nil)
		if err != nil {
			t.Fatal(err)
		}
		if got := fields(s.ValidateEnv(c.in, env{})); got != c.want {
			t.Errorf("%v with %v: got %q, want %q", c.spec, c.in, got, c.want)
		}
	}
	s, _ := Compile(map[string]any{"a": "exists:users", "b": map[string]any{"any_of": []any{"unique:teams"}}}, nil)
	if got := strings.Join(s.Resources(), ","); got != "users,teams" {
		t.Errorf("Resources() = %q", got)
	}
}

func TestFileRules(t *testing.T) {
	var png bytes.Buffer
	img := image.NewRGBA(image.Rect(0, 0, 300, 200))
	if err := pngenc.Encode(&png, img); err != nil {
		t.Fatal(err)
	}
	photo := &File{Name: "me.png", ContentType: "image/png", Size: 3000, Content: png.Bytes()}
	csv := &File{Name: "list.csv", ContentType: "text/csv", Size: 20, Content: []byte("name,email\nada,a@b.c\n")}
	fakePNG := &File{Name: "evil.png", ContentType: "image/png", Size: 10, Content: []byte("just some text")}
	latin1 := &File{Name: "old.txt", Size: 4, Content: []byte{'c', 'a', 'f', 0xe9}}
	cases := []struct {
		spec string
		in   any
		want string
	}{
		{"file", photo, ""},
		{"file", "not a file", "f:file"},
		{"image", photo, ""},
		{"image", csv, "f:image"},
		{"image", fakePNG, "f:image"},
		{"mimes:jpg,png", photo, ""},
		{"mimes:jpg", photo, "f:mimes"},
		{"mimes:png", fakePNG, "f:mimes"},
		{"mimes:csv", csv, ""},
		{"mimetypes:image/*", photo, ""},
		{"mimetypes:application/pdf", photo, "f:mimetypes"},
		{"extensions:csv,txt", csv, ""},
		{"extensions:csv", photo, "f:extensions"},
		{"max:2", photo, "f:max"},
		{"max:4", photo, ""},
		{"dimensions:min_width=200,max_height=200", photo, ""},
		{"dimensions:ratio=3/2", photo, ""},
		{"dimensions:width=100", photo, "f:dimensions"},
		{"dimensions:min_width=1", csv, "f:dimensions"},
		{"encoding:UTF-8", csv, ""},
		{"encoding:UTF-8", latin1, "f:encoding"},
		{"encoding:ISO-8859-1", latin1, ""},
	}
	for _, c := range cases {
		s, err := Compile(map[string]any{"f": c.spec}, nil)
		if err != nil {
			t.Fatalf("%s: %v", c.spec, err)
		}
		if got := fields(s.Validate(map[string]any{"f": c.in})); got != c.want {
			t.Errorf("%s: got %q, want %q", c.spec, got, c.want)
		}
	}
	s, _ := Compile(map[string]any{"f": "max:2"}, nil)
	if errs := s.Validate(map[string]any{"f": photo}); len(errs) != 1 || errs[0].Message != "The f field must not be greater than 2 kilobytes." {
		t.Errorf("file size message: %+v", errs)
	}
}
