package rules

import (
	"bytes"
	"context"
	_ "embed"
	"fmt"
	"image"
	_ "image/gif"  // dimensions reads GIF
	_ "image/jpeg" // and JPEG
	_ "image/png"  // and PNG
	"math"
	"net"
	"net/http"
	"net/mail"
	"net/url"
	"path"
	"regexp"
	"slices"
	"strings"
	"time"
	"unicode"
	"unicode/utf8"

	_ "golang.org/x/image/bmp"  // dimensions reads BMP
	_ "golang.org/x/image/webp" // and WebP
	"golang.org/x/text/encoding/htmlindex"
)

// moreChecks are the rules for files, resources, conditional presence,
// exclusion and alternatives
func moreChecks() map[string]checkSpec {
	skip := checkSpec{} // exclude rules act before the others run
	return map[string]checkSpec{
		"exclude": skip, "exclude_if": {minArgs: 2, example: "exclude_if:type,person"}, "exclude_unless": {minArgs: 2, example: "exclude_unless:type,company"},
		"exclude_with": {minArgs: 1, example: "exclude_with:coupon"}, "exclude_without": {minArgs: 1, example: "exclude_without:coupon"},

		// presence that depends on other fields
		"present_if":       {fn: when(true, (*ctx).otherIn, func(c *ctx) bool { return c.present }), implicit: true, minArgs: 2, example: "present_if:type,company"},
		"present_unless":   {fn: when(false, (*ctx).otherIn, func(c *ctx) bool { return c.present }), implicit: true, minArgs: 2, example: "present_unless:type,person"},
		"present_with":     {fn: presentWith(false, true), implicit: true, minArgs: 1, example: "present_with:email"},
		"present_with_all": {fn: presentWith(true, true), implicit: true, minArgs: 1, example: "present_with_all:street,city"},
		"missing_unless":   {fn: when(false, (*ctx).otherIn, func(c *ctx) bool { return !c.present }), implicit: true, minArgs: 2, example: "missing_unless:type,company"},
		"missing_with":     {fn: presentWith(false, false), implicit: true, minArgs: 1, example: "missing_with:email"},
		"missing_with_all": {fn: presentWith(true, false), implicit: true, minArgs: 1, example: "missing_with_all:street,city"},
		"required_if_declined": {fn: func(c *ctx, r rule) (bool, []string) {
			return !anyOther(c, r.args, isDeclined) || !c.empty(), []string{":other", strings.Join(r.args, ", ")}
		}, implicit: true, minArgs: 1, example: "required_if_declined:newsletter"},
		"prohibited_if_accepted": {fn: func(c *ctx, r rule) (bool, []string) {
			return !anyOther(c, r.args, isAccepted) || c.empty(), []string{":other", strings.Join(r.args, ", ")}
		}, implicit: true, minArgs: 1, example: "prohibited_if_accepted:anonymous"},
		"prohibited_if_declined": {fn: func(c *ctx, r rule) (bool, []string) {
			return !anyOther(c, r.args, isDeclined) || c.empty(), []string{":other", strings.Join(r.args, ", ")}
		}, implicit: true, minArgs: 1, example: "prohibited_if_declined:terms"},
		"prohibits": {fn: func(c *ctx, r rule) (bool, []string) {
			for _, name := range r.args {
				o, ok := c.other(name)
				if ok && !(&ctx{val: o, present: true}).empty() {
					return false, []string{":other", strings.Join(r.args, ", ")}
				}
			}
			return true, nil
		}, minArgs: 1, example: "prohibits:coupon"},

		// lists and objects
		"contains": {fn: func(c *ctx, r rule) (bool, []string) {
			list, ok := c.val.([]any)
			if !ok {
				return false, []string{":values", strings.Join(r.args, ", ")}
			}
			for _, a := range r.args {
				if !slices.ContainsFunc(list, func(x any) bool { return toString(x) == a }) {
					return false, []string{":values", strings.Join(r.args, ", ")}
				}
			}
			return true, nil
		}, minArgs: 1, example: "contains:admin"},
		"doesnt_contain": {fn: func(c *ctx, r rule) (bool, []string) {
			list, ok := c.val.([]any)
			if !ok {
				return false, []string{":values", strings.Join(r.args, ", ")}
			}
			return !slices.ContainsFunc(list, func(x any) bool { return slices.Contains(r.args, toString(x)) }), []string{":values", strings.Join(r.args, ", ")}
		}, minArgs: 1, example: "doesnt_contain:root"},
		"required_array_keys": {fn: func(c *ctx, r rule) (bool, []string) {
			m, ok := c.val.(map[string]any)
			for _, k := range r.args {
				if _, has := m[k]; !has {
					ok = false
				}
			}
			return ok, []string{":values", strings.Join(r.args, ", ")}
		}, minArgs: 1, example: "required_array_keys:name,email"},
		"in_array_keys": {fn: func(c *ctx, r rule) (bool, []string) {
			m, _ := c.val.(map[string]any)
			for _, k := range r.args {
				if _, has := m[k]; has {
					return true, nil
				}
			}
			return false, []string{":values", strings.Join(r.args, ", ")}
		}, minArgs: 1, example: "in_array_keys:email,phone"},
		"enum": {fn: func(c *ctx, r rule) (bool, []string) {
			return everyValue(c.val, func(s string) bool { return slices.Contains(r.args, s) }), []string{":values", strings.Join(r.args, ", ")}
		}, minArgs: 1, example: "enum:pending,paid,shipped"},

		// resources
		"exists": {fn: func(c *ctx, r rule) (bool, []string) {
			found, ok := c.lookupRecords(r)
			if !ok {
				return false, nil
			}
			return everyValue(c.val, found), nil
		}, minArgs: 1, example: "exists:users,id"},
		"unique": {fn: func(c *ctx, r rule) (bool, []string) {
			found, ok := c.lookupRecords(r)
			if !ok {
				return false, nil
			}
			return everyValue(c.val, func(s string) bool { return !found(s) }), nil
		}, minArgs: 1, example: "unique:users,email"},
		"current_password": {fn: func(c *ctx, _ rule) (bool, []string) {
			if c.env == nil {
				return false, nil
			}
			pw, ok := c.env.Password()
			return ok && pw == toString(c.val), nil
		}},
		"active_url": {fn: func(c *ctx, _ rule) (bool, []string) {
			u, err := url.Parse(toString(c.val))
			if err != nil || u.Hostname() == "" {
				return false, nil
			}
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			defer cancel()
			addrs, err := net.DefaultResolver.LookupHost(ctx, u.Hostname())
			return err == nil && len(addrs) > 0, nil
		}},

		// files
		"file": {fn: func(c *ctx, _ rule) (bool, []string) { _, ok := c.val.(*File); return ok, nil }},
		"image": {fn: func(c *ctx, r rule) (bool, []string) {
			f, ok := c.val.(*File)
			if !ok {
				return false, nil
			}
			m := fileMime(f)
			if m == "image/svg+xml" {
				return slices.Contains(r.args, "allow_svg"), nil
			}
			return slices.Contains(imageTypes, m), nil
		}},
		"mimes": {fn: func(c *ctx, r rule) (bool, []string) {
			f, ok := c.val.(*File)
			repl := []string{":values", strings.Join(r.args, ", ")}
			if !ok {
				return false, repl
			}
			m, ext := fileMime(f), fileExt(f)
			for _, a := range r.args {
				a = strings.ToLower(a)
				if slices.Contains(mimeTypes[a], m) || (generic(m) && a == ext && mimeTypes[ext] == nil) {
					return true, repl
				}
			}
			return false, repl
		}, minArgs: 1, example: "mimes:jpg,png,pdf"},
		"mimetypes": {fn: func(c *ctx, r rule) (bool, []string) {
			f, ok := c.val.(*File)
			repl := []string{":values", strings.Join(r.args, ", ")}
			if !ok {
				return false, repl
			}
			m := fileMime(f)
			for _, a := range r.args {
				a = strings.ToLower(a)
				if a == m || (strings.HasSuffix(a, "/*") && strings.HasPrefix(m, strings.TrimSuffix(a, "*"))) {
					return true, repl
				}
			}
			return false, repl
		}, minArgs: 1, example: "mimetypes:image/*,application/pdf"},
		"extensions": {fn: func(c *ctx, r rule) (bool, []string) {
			f, ok := c.val.(*File)
			ext := ""
			if ok {
				ext = fileExt(f)
			}
			return ok && slices.ContainsFunc(r.args, func(a string) bool { return strings.EqualFold(strings.TrimPrefix(a, "."), ext) }), []string{":values", strings.Join(r.args, ", ")}
		}, minArgs: 1, example: "extensions:csv,txt"},
		"dimensions": {fn: func(c *ctx, r rule) (bool, []string) {
			f, ok := c.val.(*File)
			if !ok {
				return false, nil
			}
			cfg, _, err := image.DecodeConfig(bytes.NewReader(f.Content))
			if err != nil || cfg.Height == 0 {
				return false, nil
			}
			return fitsDimensions(cfg.Width, cfg.Height, r.dims), nil
		}, minArgs: 1, example: "dimensions:min_width=100,ratio=3/2"},
		"encoding": {fn: func(c *ctx, r rule) (bool, []string) {
			var b []byte
			switch t := c.val.(type) {
			case *File:
				b = t.Content
			case string:
				b = []byte(t)
			default:
				return false, []string{":encoding", r.args[0]}
			}
			valid, _ := decoderFor(r.args[0])
			return valid(b), []string{":encoding", r.args[0]}
		}, minArgs: 1, example: "encoding:UTF-8"},

		// alternatives: passes when every rule of one alternative passes
		"any_of": {fn: func(c *ctx, r rule) (bool, []string) {
			for _, alt := range r.alts {
				sub := *c
				sub.f = alt
				if len(sub.run()) == 0 {
					return true, nil
				}
			}
			return false, nil
		}},
	}
}

func init() {
	for k, v := range moreMessages {
		defaults[k] = v
	}
	for _, line := range strings.Split(zoneTable, "\n") {
		cc, zone, ok := strings.Cut(strings.TrimSpace(line), "\t")
		if !ok || strings.HasPrefix(cc, "#") {
			continue
		}
		zones[zone] = cc
	}
}

// excluded reports whether an exclude rule takes the field out of validation
func (c *ctx) excluded() bool {
	for _, r := range c.f.rules {
		switch r.name {
		case "exclude":
			return true
		case "exclude_if":
			if c.otherIn(r.args) {
				return true
			}
		case "exclude_unless":
			if !c.otherIn(r.args) {
				return true
			}
		case "exclude_with":
			if _, ok := c.other(r.args[0]); ok {
				return true
			}
		case "exclude_without":
			if _, ok := c.other(r.args[0]); !ok {
				return true
			}
		}
	}
	return false
}

// presentWith: when (all|any) of the others are present, this field must be
// present (want) or missing (!want)
func presentWith(all, want bool) checkFn {
	return func(c *ctx, r rule) (bool, []string) {
		hits := 0
		for _, name := range r.args {
			if _, ok := c.other(name); ok {
				hits++
			}
		}
		trigger := hits > 0
		if all {
			trigger = hits == len(r.args)
		}
		return !trigger || c.present == want, []string{":values", strings.Join(r.args, " / ")}
	}
}

func anyOther(c *ctx, names []string, test func(any) bool) bool {
	for _, n := range names {
		if o, ok := c.other(n); ok && test(o) {
			return true
		}
	}
	return false
}

// lookupRecords reads exists/unique arguments: resource, field (default the
// field's own name), and for unique an id to ignore and its field
func (c *ctx) lookupRecords(r rule) (func(string) bool, bool) {
	if c.env == nil {
		return nil, false
	}
	items, idField, ok := c.env.Records(r.args[0])
	if !ok {
		return nil, false
	}
	col := c.path[strings.LastIndex(c.path, ".")+1:]
	if len(r.args) > 1 && r.args[1] != "" {
		col = r.args[1]
	}
	var ignore string
	if r.name == "unique" && len(r.args) > 2 && r.args[2] != "" && !strings.EqualFold(r.args[2], "null") {
		ignore = r.args[2]
		if len(r.args) > 3 && r.args[3] != "" {
			idField = r.args[3]
		}
	}
	return func(s string) bool {
		for _, it := range items {
			v, has := it[col]
			if !has || toString(v) != s {
				continue
			}
			if ignore != "" && toString(it[idField]) == ignore {
				continue
			}
			return true
		}
		return false
	}, true
}

var emailStyles = []string{"rfc", "strict", "dns", "spoof", "filter", "filter_unicode"}

var (
	filterEmail        = regexp.MustCompile(`^[A-Za-z0-9.!#$%&'*+/=?^_` + "`" + `{|}~-]+@[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)+$`)
	filterUnicodeEmail = regexp.MustCompile(`^[\p{L}\p{N}.!#$%&'*+/=?^_` + "`" + `{|}~-]+@[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?(?:\.[A-Za-z0-9](?:[A-Za-z0-9-]{0,61}[A-Za-z0-9])?)+$`)
)

// checkEmail applies every named style; rfc is the default
func checkEmail(s string, styles []string) bool {
	at := strings.LastIndex(s, "@")
	if at <= 0 || at == len(s)-1 {
		return false
	}
	domain := s[at+1:]
	if len(styles) == 0 {
		styles = []string{"rfc"}
	}
	for _, st := range styles {
		var ok bool
		switch st {
		case "rfc", "strict":
			a, err := mail.ParseAddress(s)
			ok = err == nil && a.Address == s
			if st == "strict" {
				ok = ok && !strings.Contains(s, `"`) && strings.Contains(domain, ".")
			}
		case "dns":
			ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
			mx, err := net.DefaultResolver.LookupMX(ctx, domain)
			ok = err == nil && len(mx) > 0
			if !ok {
				addrs, err := net.DefaultResolver.LookupHost(ctx, domain)
				ok = err == nil && len(addrs) > 0
			}
			cancel()
		case "spoof":
			ok = singleScript(s)
		case "filter":
			ok = filterEmail.MatchString(s)
		case "filter_unicode":
			ok = filterUnicodeEmail.MatchString(s)
		}
		if !ok {
			return false
		}
	}
	return true
}

// singleScript rejects text that mixes writing systems, the usual trick in
// look-alike addresses (a Cyrillic а in a Latin name)
func singleScript(s string) bool {
	scripts := []*unicode.RangeTable{unicode.Latin, unicode.Cyrillic, unicode.Greek, unicode.Armenian, unicode.Han, unicode.Arabic, unicode.Hebrew}
	seen := -1
	for _, r := range s {
		for i, t := range scripts {
			if unicode.Is(t, r) {
				if seen >= 0 && seen != i {
					return false
				}
				seen = i
			}
		}
	}
	return true
}

//go:embed zones.txt
var zoneTable string

// zones maps each canonical time zone to its country code
var zones = map[string]string{}

var zoneGroups = []string{"Africa", "America", "Antarctica", "Arctic", "Asia", "Atlantic", "Australia", "Europe", "Indian", "Pacific", "UTC"}

// checkTimezone: no group or "all" means any canonical zone; all_with_bc
// adds the old aliases; a continent limits to it; per_country,XX to a country
func checkTimezone(s string, args []string) bool {
	if s == "" || s == "Local" {
		return false
	}
	_, canonical := zones[s]
	canonical = canonical || s == "UTC"
	if len(args) == 0 {
		return canonical
	}
	switch g := strings.ToLower(args[0]); g {
	case "all":
		return canonical
	case "all_with_bc":
		_, err := time.LoadLocation(s)
		return err == nil
	case "per_country":
		return len(args) > 1 && strings.EqualFold(zones[s], args[1])
	case "utc":
		return s == "UTC"
	default:
		return canonical && strings.HasPrefix(strings.ToLower(s), g+"/")
	}
}

var dimensionKeys = []string{"width", "height", "min_width", "max_width", "min_height", "max_height", "ratio", "min_ratio", "max_ratio"}

// ratio reads "1.5" or "3/2"
func ratio(s string) (float64, error) {
	if a, b, ok := strings.Cut(s, "/"); ok {
		x, err1 := parseFloat(a)
		y, err2 := parseFloat(b)
		if err1 != nil || err2 != nil || y == 0 {
			return 0, fmt.Errorf("bad ratio")
		}
		return x / y, nil
	}
	return parseFloat(s)
}

func parseFloat(s string) (float64, error) {
	var f float64
	_, err := fmt.Sscan(strings.TrimSpace(s), &f)
	return f, err
}

func fitsDimensions(w, h int, d map[string]float64) bool {
	fw, fh := float64(w), float64(h)
	check := map[string]func(v float64) bool{
		"width": func(v float64) bool { return fw == v }, "height": func(v float64) bool { return fh == v },
		"min_width": func(v float64) bool { return fw >= v }, "max_width": func(v float64) bool { return fw <= v },
		"min_height": func(v float64) bool { return fh >= v }, "max_height": func(v float64) bool { return fh <= v },
		"ratio":     func(v float64) bool { return math.Abs(v-fw/fh) <= 1/(math.Max(fw, fh)+1) },
		"min_ratio": func(v float64) bool { return fw/fh >= v }, "max_ratio": func(v float64) bool { return fw/fh <= v },
	}
	for k, v := range d {
		if !check[k](v) {
			return false
		}
	}
	return true
}

// decoderFor returns a check that bytes are valid text in the encoding
func decoderFor(name string) (func([]byte) bool, error) {
	switch strings.ToLower(strings.ReplaceAll(name, "_", "-")) {
	case "utf-8", "utf8":
		return utf8.Valid, nil
	case "ascii", "us-ascii":
		return func(b []byte) bool {
			for _, c := range b {
				if c >= 128 {
					return false
				}
			}
			return true
		}, nil
	}
	enc, err := htmlindex.Get(name)
	if err != nil {
		return nil, fmt.Errorf("unknown encoding %q (try UTF-8, ASCII, ISO-8859-1, Windows-1252, UTF-16LE, Shift_JIS…)", name)
	}
	return func(b []byte) bool {
		out, err := enc.NewDecoder().Bytes(b)
		return err == nil && (bytes.Count(out, []byte("\uFFFD")) == bytes.Count(b, []byte("\uFFFD")))
	}, nil
}

var imageTypes = []string{"image/jpeg", "image/png", "image/bmp", "image/gif", "image/webp", "image/avif", "image/heic", "image/heif"}

// mimeTypes maps file extensions to the types their content is detected
// as; the first is assumed when the content alone can't tell
var mimeTypes = map[string][]string{
	"jpg": {"image/jpeg"}, "jpeg": {"image/jpeg"}, "png": {"image/png"}, "gif": {"image/gif"}, "bmp": {"image/bmp"},
	"webp": {"image/webp"}, "avif": {"image/avif"}, "heic": {"image/heic"}, "heif": {"image/heif"}, "svg": {"image/svg+xml"},
	"ico": {"image/x-icon"}, "tif": {"image/tiff"}, "tiff": {"image/tiff"},
	"pdf": {"application/pdf"}, "txt": {"text/plain"}, "csv": {"text/csv", "text/plain"}, "json": {"application/json", "text/plain"},
	"xml": {"application/xml", "text/xml"}, "html": {"text/html"}, "htm": {"text/html"}, "md": {"text/markdown", "text/plain"},
	"zip": {"application/zip"}, "gz": {"application/gzip", "application/x-gzip"}, "rar": {"application/x-rar-compressed"},
	"7z": {"application/x-7z-compressed"}, "mp3": {"audio/mpeg"}, "wav": {"audio/wav"}, "ogg": {"audio/ogg", "application/ogg"},
	"mp4": {"video/mp4"}, "webm": {"video/webm"}, "avi": {"video/avi"}, "mov": {"video/quicktime"},
	"doc": {"application/msword"}, "xls": {"application/vnd.ms-excel"}, "ppt": {"application/vnd.ms-powerpoint"},
	"docx": {"application/vnd.openxmlformats-officedocument.wordprocessingml.document"},
	"xlsx": {"application/vnd.openxmlformats-officedocument.spreadsheetml.sheet"},
	"pptx": {"application/vnd.openxmlformats-officedocument.presentationml.presentation"},
	"woff": {"font/woff"}, "woff2": {"font/woff2"}, "ttf": {"font/ttf"}, "otf": {"font/otf"},
}

func fileExt(f *File) string { return strings.ToLower(strings.TrimPrefix(path.Ext(f.Name), ".")) }

// generic types say little about the file: zip holds docx, text holds csv
func generic(m string) bool {
	return m == "application/octet-stream" || m == "text/plain" || m == "application/zip" || m == "text/xml" || m == ""
}

// fileMime is the file's type from its content, falling back to its
// extension when the content alone can't tell
func fileMime(f *File) string {
	m, _, _ := strings.Cut(http.DetectContentType(f.Content), ";")
	ext := fileExt(f)
	if ext == "svg" && bytes.Contains(f.Content, []byte("<svg")) {
		return "image/svg+xml"
	}
	if generic(m) {
		if ts, ok := mimeTypes[ext]; ok && (m != "text/plain" || slices.Contains(ts, "text/plain")) {
			return ts[0]
		}
		if m == "" || m == "application/octet-stream" {
			if d, _, _ := strings.Cut(f.ContentType, ";"); d != "" {
				return strings.ToLower(d)
			}
		}
	}
	return m
}

var moreMessages = map[string]string{
	"active_url": "The :attribute field must be a valid URL.", "any_of": "The :attribute field is invalid.",
	"contains": "The :attribute field is missing a required value.", "doesnt_contain": "The :attribute field must not contain any of the following: :values.",
	"current_password": "The password is incorrect.", "dimensions": "The :attribute field has invalid image dimensions.",
	"encoding": "The :attribute field must be encoded in :encoding.", "enum": "The selected :attribute is invalid.",
	"exists": "The selected :attribute is invalid.", "unique": "The :attribute has already been taken.",
	"extensions": "The :attribute field must have one of the following extensions: :values.", "file": "The :attribute field must be a file.",
	"image": "The :attribute field must be an image.", "mimes": "The :attribute field must be a file of type: :values.",
	"mimetypes": "The :attribute field must be a file of type: :values.", "in_array_keys": "The :attribute field must contain at least one of the following keys: :values.",
	"required_array_keys": "The :attribute field must contain entries for: :values.",
	"missing_unless":      "The :attribute field must be missing unless :other is :value.", "missing_with": "The :attribute field must be missing when :values is present.",
	"missing_with_all": "The :attribute field must be missing when :values are present.", "present_if": "The :attribute field must be present when :other is :value.",
	"present_unless": "The :attribute field must be present unless :other is :value.", "present_with": "The :attribute field must be present when :values is present.",
	"present_with_all": "The :attribute field must be present when :values are present.", "prohibited_if_accepted": "The :attribute field is prohibited when :other is accepted.",
	"prohibited_if_declined": "The :attribute field is prohibited when :other is declined.", "prohibits": "The :attribute field prohibits :other from being present.",
	"required_if_declined": "The :attribute field is required when :other is declined.",
}
