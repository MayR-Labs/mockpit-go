package rules

// Param describes one argument of a rule, so an editor can offer the right
// input. Kinds:
//
//	number, integer   a number
//	text              free text (Options are suggestions)
//	choice            one of Options
//	flags             any of Options
//	field, fields     one or more other field names
//	values            a list of values
//	date              a date, today/tomorrow/…, or another field
//	formats           date formats such as Y-m-d
//	pattern           a regular expression, /…/flags
//	resource, column  a resource of the config and one of its fields
//	dimensions        image size limits, key=value
//	mimetypes         MIME types, type/* allowed
//	extensions        file extensions
//	rulesets          alternatives, each a list of rules (any_of)
//
// List kinds (fields, values, formats, flags, mimetypes, extensions,
// dimensions, rulesets) take every remaining argument.
type Param struct {
	Name     string   `json:"name"`
	Kind     string   `json:"kind"`
	Hint     string   `json:"hint,omitempty"`
	Optional bool     `json:"optional,omitempty"`
	Options  []string `json:"options,omitempty"`
	// Labels explain some options, e.g. dns: "the domain takes mail"
	Labels map[string]string `json:"labels,omitempty"`
}

// Info describes a rule for editors and docs
type Info struct {
	Name    string  `json:"name"`
	Group   string  `json:"group"`
	Summary string  `json:"summary"`
	Params  []Param `json:"params,omitempty"`
	Message string  `json:"message,omitempty"` // the default error message
}

func init() {
	for i := range Catalog {
		n := Catalog[i].Name
		for _, k := range []string{n, n + ".string"} {
			if m, ok := defaults[k]; ok {
				Catalog[i].Message = m
				break
			}
		}
	}
}

// Groups lists the catalog's groups in display order
var Groups = []string{
	"Required & present", "Required when", "Present or missing when", "Prohibited when", "Skip when",
	"Type", "Size & numbers", "Text", "Formats", "Allowed values", "Lists & objects", "Other fields",
	"Dates", "Files", "Resources", "Behaviour",
}

func param(name, kind, hint string) Param { return Param{Name: name, Kind: kind, Hint: hint} }

func opt(pr Param) Param { pr.Optional = true; return pr }

func choice(name, hint string, options ...string) Param {
	return Param{Name: name, Kind: "choice", Hint: hint, Options: options}
}

var (
	otherField = param("other field", "field", "the field to look at, e.g. type or user.role")
	otherVals  = param("values", "values", "the values that trigger it, separated by commas")
	otherValue = param("value", "values", "the value that triggers it")
	others     = param("fields", "fields", "other fields, separated by commas")
	sizeHint   = "characters for text, the number itself for numbers, items for lists, kilobytes for files"
	numOrField = param("value", "text", "a number, or another field to compare with")
	dateArg    = Param{Name: "date", Kind: "date", Hint: "a date (2025-12-31), today, tomorrow, yesterday, now, or another field", Options: []string{"today", "tomorrow", "yesterday", "now"}}
	strictMode = opt(choice("mode", "strict rejects text such as \"5\" or \"true\"", "strict"))
)

func info(name, group, summary string, params []Param) Info {
	return Info{Name: name, Group: group, Summary: summary, Params: params}
}

// Catalog lists every rule
var Catalog = []Info{
	// Required & present
	info("required", "Required & present", "Must be sent and not empty (not null, \"\", [] or {})", nil),
	info("filled", "Required & present", "May be left out, but must not be empty when sent", nil),
	info("present", "Required & present", "Must be sent; it may be empty", nil),
	info("missing", "Required & present", "Must not be sent at all", nil),
	info("prohibited", "Required & present", "Must be left out or empty", nil),
	info("accepted", "Required & present", "Must be yes, on, 1 or true, like a terms checkbox", nil),
	info("declined", "Required & present", "Must be no, off, 0 or false", nil),

	// Required when
	info("required_if", "Required when", "Required when another field has one of the values", []Param{otherField, otherVals}),
	info("required_unless", "Required when", "Required unless another field has one of the values", []Param{otherField, otherVals}),
	info("required_with", "Required when", "Required when any of the other fields is filled", []Param{others}),
	info("required_with_all", "Required when", "Required when all the other fields are filled", []Param{others}),
	info("required_without", "Required when", "Required when any of the other fields is empty or missing", []Param{others}),
	info("required_without_all", "Required when", "Required when all the other fields are empty or missing", []Param{others}),
	info("required_if_accepted", "Required when", "Required when another field is accepted (yes, on, 1, true)", []Param{others}),
	info("required_if_declined", "Required when", "Required when another field is declined (no, off, 0, false)", []Param{others}),
	info("accepted_if", "Required when", "Must be accepted when another field has one of the values", []Param{otherField, otherVals}),
	info("declined_if", "Required when", "Must be declined when another field has one of the values", []Param{otherField, otherVals}),

	// Present or missing when
	info("present_if", "Present or missing when", "Must be sent when another field has one of the values", []Param{otherField, otherVals}),
	info("present_unless", "Present or missing when", "Must be sent unless another field has the value", []Param{otherField, otherValue}),
	info("present_with", "Present or missing when", "Must be sent when any of the other fields is sent", []Param{others}),
	info("present_with_all", "Present or missing when", "Must be sent when all the other fields are sent", []Param{others}),
	info("missing_if", "Present or missing when", "Must not be sent when another field has one of the values", []Param{otherField, otherVals}),
	info("missing_unless", "Present or missing when", "Must not be sent unless another field has the value", []Param{otherField, otherValue}),
	info("missing_with", "Present or missing when", "Must not be sent when any of the other fields is sent", []Param{others}),
	info("missing_with_all", "Present or missing when", "Must not be sent when all the other fields are sent", []Param{others}),

	// Prohibited when
	info("prohibited_if", "Prohibited when", "Must be empty or left out when another field has one of the values", []Param{otherField, otherVals}),
	info("prohibited_unless", "Prohibited when", "Must be empty or left out unless another field has one of the values", []Param{otherField, otherVals}),
	info("prohibited_if_accepted", "Prohibited when", "Must be empty or left out when another field is accepted", []Param{others}),
	info("prohibited_if_declined", "Prohibited when", "Must be empty or left out when another field is declined", []Param{others}),
	info("prohibits", "Prohibited when", "When this field is filled, the other fields must be empty or left out", []Param{others}),

	// Skip when
	info("exclude", "Skip when", "Never check this field", nil),
	info("exclude_if", "Skip when", "Skip this field's rules when another field has one of the values", []Param{otherField, otherVals}),
	info("exclude_unless", "Skip when", "Skip this field's rules unless another field has one of the values", []Param{otherField, otherVals}),
	info("exclude_with", "Skip when", "Skip this field's rules when another field is sent", []Param{otherField}),
	info("exclude_without", "Skip when", "Skip this field's rules when another field is not sent", []Param{otherField}),

	// Type
	info("string", "Type", "Must be text", nil),
	info("integer", "Type", "Must be a whole number; text such as \"42\" counts unless strict", []Param{strictMode}),
	info("numeric", "Type", "Must be a number; text such as \"4.5\" counts unless strict", []Param{strictMode}),
	info("decimal", "Type", "Must be a number with this many decimal places", []Param{param("places", "integer", "exact decimal places, e.g. 2"), opt(param("up to", "integer", "with a range: the most places, e.g. 4"))}),
	info("boolean", "Type", "Must be true or false (also 1, 0, \"1\", \"0\")", []Param{strictMode}),
	info("array", "Type", "Must be a list or an object; with keys, an object holding only those keys", []Param{opt(param("allowed keys", "values", "the only keys allowed, separated by commas"))}),
	info("list", "Type", "Must be a list (not an object)", nil),
	info("json", "Type", "Must be text that holds valid JSON", nil),
	info("date", "Type", "Must be a date or date-time", nil),
	info("file", "Type", "Must be an uploaded file", nil),

	// Size & numbers
	info("min", "Size & numbers", "At least this size: "+sizeHint, []Param{param("min", "number", sizeHint)}),
	info("max", "Size & numbers", "At most this size: "+sizeHint, []Param{param("max", "number", sizeHint)}),
	info("between", "Size & numbers", "Size between two values, inclusive: "+sizeHint, []Param{param("min", "number", "the smallest allowed"), param("max", "number", "the largest allowed")}),
	info("size", "Size & numbers", "Exactly this size: "+sizeHint, []Param{param("size", "number", sizeHint)}),
	info("gt", "Size & numbers", "Greater than a number or another field", []Param{numOrField}),
	info("gte", "Size & numbers", "Greater than or equal to a number or another field", []Param{numOrField}),
	info("lt", "Size & numbers", "Less than a number or another field", []Param{numOrField}),
	info("lte", "Size & numbers", "Less than or equal to a number or another field", []Param{numOrField}),
	info("multiple_of", "Size & numbers", "A multiple of the number", []Param{param("number", "number", "e.g. 5, or 0.25")}),
	info("digits", "Size & numbers", "Only digits, exactly this many", []Param{param("digits", "integer", "e.g. 6 for a PIN")}),
	info("digits_between", "Size & numbers", "Only digits, between two lengths", []Param{param("min", "integer", "fewest digits"), param("max", "integer", "most digits")}),
	info("min_digits", "Size & numbers", "A whole number with at least this many digits", []Param{param("min", "integer", "fewest digits")}),
	info("max_digits", "Size & numbers", "A whole number with at most this many digits", []Param{param("max", "integer", "most digits")}),

	// Text
	info("alpha", "Text", "Only letters", []Param{opt(choice("letters", "ascii allows only a–z and A–Z", "ascii"))}),
	info("alpha_num", "Text", "Only letters and digits", []Param{opt(choice("letters", "ascii allows only a–z, A–Z and 0–9", "ascii"))}),
	info("alpha_dash", "Text", "Only letters, digits, dashes and underscores", []Param{opt(choice("letters", "ascii allows only a–z, A–Z, 0–9, - and _", "ascii"))}),
	info("ascii", "Text", "Only plain ASCII characters", nil),
	info("lowercase", "Text", "All lowercase", nil),
	info("uppercase", "Text", "All uppercase", nil),
	info("starts_with", "Text", "Starts with one of the values", []Param{param("values", "values", "e.g. +234, +44")}),
	info("ends_with", "Text", "Ends with one of the values", []Param{param("values", "values", "e.g. .com, .org")}),
	info("doesnt_start_with", "Text", "Doesn't start with any of the values", []Param{param("values", "values", "e.g. admin, root")}),
	info("doesnt_end_with", "Text", "Doesn't end with any of the values", []Param{param("values", "values", "e.g. .exe, .bat")}),
	info("regex", "Text", "Matches a regular expression", []Param{param("pattern", "pattern", "e.g. /^[A-Z]{3}$/i")}),
	info("not_regex", "Text", "Doesn't match a regular expression", []Param{param("pattern", "pattern", "e.g. /admin/i")}),

	// Formats
	info("email", "Formats", "An email address", []Param{opt(Param{Name: "checks", Kind: "flags", Hint: "rfc is the default; with several, all must pass", Options: emailStyles, Labels: map[string]string{
		"rfc": "standard address syntax", "strict": "standard syntax, a dot in the domain, no quoted parts", "dns": "the domain can receive mail (looked up)",
		"spoof": "no look-alike letters from other alphabets", "filter": "plain ASCII only", "filter_unicode": "letters of any language before the @"}})}),
	info("url", "Formats", "A URL", []Param{opt(Param{Name: "schemes", Kind: "values", Hint: "only these schemes, e.g. https", Options: []string{"https", "http", "ftp", "mailto", "ws", "wss"}})}),
	info("active_url", "Formats", "A URL whose host name resolves in DNS", nil),
	info("uuid", "Formats", "A UUID", []Param{opt(Param{Name: "version", Kind: "choice", Hint: "only this UUID version", Options: []string{"1", "2", "3", "4", "5", "6", "7", "8", "max"},
		Labels: map[string]string{"4": "random", "7": "time-ordered", "max": "only ffffffff-ffff-…"}})}),
	info("ulid", "Formats", "A ULID", nil),
	info("ip", "Formats", "An IPv4 or IPv6 address", nil),
	info("ipv4", "Formats", "An IPv4 address", nil),
	info("ipv6", "Formats", "An IPv6 address", nil),
	info("mac_address", "Formats", "A MAC address", nil),
	info("hex_color", "Formats", "A hex color such as #fff or #ff5b1f", nil),
	info("timezone", "Formats", "A time zone name such as Africa/Lagos", []Param{
		opt(Param{Name: "zones", Kind: "choice", Hint: "which zones count; per_country needs a country code", Options: append([]string{"all", "all_with_bc", "per_country"}, zoneGroups...),
			Labels: map[string]string{"all": "every current zone", "all_with_bc": "also old aliases such as EST", "per_country": "one country's zones"}}),
		opt(param("country", "text", "with per_country: a two-letter country code, e.g. NG")),
	}),

	// Allowed values
	info("in", "Allowed values", "One of the values (for a list, every item)", []Param{param("values", "values", "e.g. draft, published")}),
	info("not_in", "Allowed values", "None of the values", []Param{param("values", "values", "e.g. admin, root")}),
	info("enum", "Allowed values", "One of a fixed set of values", []Param{param("values", "values", "e.g. pending, paid, shipped")}),
	info("in_array", "Allowed values", "One of the values in another field's list", []Param{param("list field", "field", "a list field followed by .*, e.g. allowed.*")}),

	// Lists & objects
	info("distinct", "Lists & objects", "No two items share a value (use on items.* or items.*.id)", []Param{opt(Param{Name: "compare", Kind: "choice", Hint: "how values are compared", Options: []string{"strict", "ignore_case"},
		Labels: map[string]string{"strict": "1 and \"1\" are different", "ignore_case": "A and a are the same"}})}),
	info("contains", "Lists & objects", "The list holds all the values", []Param{param("values", "values", "e.g. read, write")}),
	info("doesnt_contain", "Lists & objects", "The list holds none of the values", []Param{param("values", "values", "e.g. root")}),
	info("required_array_keys", "Lists & objects", "The object has all the keys", []Param{param("keys", "values", "e.g. name, email")}),
	info("in_array_keys", "Lists & objects", "The object has at least one of the keys", []Param{param("keys", "values", "e.g. email, phone")}),

	// Other fields
	info("same", "Other fields", "Equal to another field", []Param{otherField}),
	info("different", "Other fields", "Different from another field", []Param{otherField}),
	info("confirmed", "Other fields", "Matches a confirmation field, by default <field>_confirmation", []Param{opt(param("confirmation field", "field", "defaults to this field's name plus _confirmation"))}),
	info("current_password", "Other fields", "The password the client signed in with (basic auth)", nil),

	// Dates
	info("date_format", "Dates", "A date in one of the formats", []Param{param("formats", "formats", "Y year, m month, d day, H hour, i minute, s second; e.g. Y-m-d")}),
	info("after", "Dates", "A date after another date or field", []Param{dateArg}),
	info("after_or_equal", "Dates", "A date on or after another date or field", []Param{dateArg}),
	info("before", "Dates", "A date before another date or field", []Param{dateArg}),
	info("before_or_equal", "Dates", "A date on or before another date or field", []Param{dateArg}),
	info("date_equals", "Dates", "The same date as another date or field", []Param{dateArg}),

	// Files
	info("image", "Files", "An image: jpg, png, bmp, gif, webp, avif, heic or heif", []Param{opt(choice("svg", "also accept SVG images", "allow_svg"))}),
	info("mimes", "Files", "A file of one of the types, by its content", []Param{param("types", "extensions", "e.g. jpg, png, pdf")}),
	info("mimetypes", "Files", "A file of one of the MIME types, by its content", []Param{param("MIME types", "mimetypes", "e.g. image/*, application/pdf")}),
	info("extensions", "Files", "A file whose name ends in one of the extensions", []Param{param("extensions", "extensions", "e.g. csv, txt")}),
	info("dimensions", "Files", "An image within the size limits", []Param{{Name: "limits", Kind: "dimensions", Hint: "pixels; ratio is width/height, e.g. 3/2 or 1.5", Options: dimensionKeys}}),
	info("encoding", "Files", "Text in the character encoding", []Param{{Name: "encoding", Kind: "text", Hint: "e.g. UTF-8", Options: []string{"UTF-8", "ASCII", "ISO-8859-1", "Windows-1252", "UTF-16LE", "UTF-16BE", "Shift_JIS", "GB18030"}}}),

	// Resources
	info("exists", "Resources", "Matches an item of a resource", []Param{param("resource", "resource", "the resource to look in"), opt(param("field", "column", "the item field to compare; defaults to this field's name"))}),
	info("unique", "Resources", "No item of the resource has this value", []Param{param("resource", "resource", "the resource to look in"), opt(param("field", "column", "the item field to compare; defaults to this field's name")), opt(param("except id", "text", "an id to ignore, e.g. the item being updated")), opt(param("id field", "column", "the field that id is in; defaults to the resource's id field"))}),

	// Behaviour
	info("nullable", "Behaviour", "Allow null; the other rules then skip it", nil),
	info("sometimes", "Behaviour", "Check the field only when it is sent", nil),
	info("bail", "Behaviour", "Stop at this field's first failed rule", nil),
	info("any_of", "Behaviour", "Passes when every rule of one of the alternatives passes", []Param{{Name: "alternatives", Kind: "rulesets", Hint: "each alternative is a set of rules, e.g. email, or integer + min 1"}}),
}

// Lookup finds a rule in the catalog
func Lookup(name string) (Info, bool) {
	for _, r := range Catalog {
		if r.Name == name {
			return r, true
		}
	}
	return Info{}, false
}
