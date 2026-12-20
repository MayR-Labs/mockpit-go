package openapi

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/MayR-Labs/mockpit-go/internal/config"
)

type pmItem struct {
	Name     string     `json:"name"`
	Item     []pmItem   `json:"item"`
	Request  *pmRequest `json:"request"`
	Response []struct {
		Name   string `json:"name"`
		Code   int    `json:"code"`
		Header []struct {
			Key   string `json:"key"`
			Value string `json:"value"`
		} `json:"header"`
		Body string `json:"body"`
	} `json:"response"`
}

type pmRequest struct {
	Method      string          `json:"method"`
	URL         json.RawMessage `json:"url"`
	Description any             `json:"description"`
}

var pmVar = regexp.MustCompile(`^\{\{(\w+)\}\}$`)
var slugRe = regexp.MustCompile(`[^a-z0-9]+`)

// ImportPostman converts a Postman collection (v2.0 or v2.1) into routes.
// Saved example responses become the route's responses: the first answers
// by default, the others when the request sends "Prefer: code=<status>".
func ImportPostman(path string) (*Result, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var col struct {
		Info struct {
			Name   string `json:"name"`
			Schema string `json:"schema"`
		} `json:"info"`
		Item []pmItem `json:"item"`
	}
	if err := json.Unmarshal(data, &col); err != nil || !strings.Contains(col.Info.Schema, "getpostman.com") {
		return nil, fmt.Errorf("%s is not a Postman collection (export it as Collection v2.1)", path)
	}
	res := &Result{File: &config.File{Schema: config.SchemaURL, Version: 1}}
	seen := map[string]int{}
	var walk func(items []pmItem, folder string)
	walk = func(items []pmItem, folder string) {
		for _, it := range items {
			if it.Request == nil {
				walk(it.Item, strings.TrimSpace(folder+" "+it.Name))
				continue
			}
			p := pmPath(it.Request.URL)
			if p == "" {
				res.Notes = append(res.Notes, fmt.Sprintf("%q: no URL path, skipped", it.Name))
				continue
			}
			m := strings.ToUpper(or(it.Request.Method, "GET"))
			key := m + " " + p
			if seen[key] > 0 {
				res.Notes = append(res.Notes, fmt.Sprintf("%q: %s is already defined, skipped", it.Name, key))
				continue
			}
			seen[key]++
			r := &config.Route{Path: p, Description: it.Name}
			if m != "GET" {
				r.Method = m
			}
			r.ID = strings.Trim(slugRe.ReplaceAllString(strings.ToLower(it.Name), "-"), "-")
			if seen["id:"+r.ID]++; seen["id:"+r.ID] > 1 || r.ID == "" {
				r.ID += "-" + strconv.Itoa(seen["id:"+r.ID])
			}
			sorted := it.Response
			sort.SliceStable(sorted, func(i, j int) bool { return ok2xx(sorted[i].Code) && !ok2xx(sorted[j].Code) })
			for i, ex := range sorted {
				resp := &config.Response{Name: ex.Name, Status: ex.Code}
				ct := ""
				for _, h := range ex.Header {
					if strings.EqualFold(h.Key, "Content-Type") {
						ct = h.Value
					}
				}
				body := []byte(ex.Body)
				var buf bytes.Buffer
				if len(bytes.TrimSpace(body)) > 0 && json.Valid(body) && json.Compact(&buf, body) == nil {
					resp.JSON = buf.Bytes()
				} else if ex.Body != "" {
					resp.Body, resp.ContentType = ex.Body, ct
					resp.NoTemplate = strings.Contains(ex.Body, "{{")
				}
				if i > 0 {
					resp.When = &config.Match{Headers: map[string]any{"Prefer": map[string]any{"contains": "code=" + strconv.Itoa(ex.Code)}}}
				}
				r.Responses = append(r.Responses, resp)
			}
			if len(r.Responses) == 0 {
				r.Responses = []*config.Response{{Status: 200, JSON: json.RawMessage(`{}`)}}
				res.Notes = append(res.Notes, fmt.Sprintf("%q has no saved example: answers {}", it.Name))
			}
			res.File.Routes = append(res.File.Routes, r)
		}
	}
	walk(col.Item, "")
	return res, nil
}

func ok2xx(c int) bool { return c >= 200 && c < 300 }

// pmPath reads the path of a Postman URL (object or string); {{var}}
// segments become :var parameters, and a {{baseUrl}} host is dropped
func pmPath(raw json.RawMessage) string {
	var segs []string
	var obj struct {
		Raw  string `json:"raw"`
		Path []any  `json:"path"`
	}
	var s string
	switch {
	case json.Unmarshal(raw, &obj) == nil && len(obj.Path) > 0:
		for _, x := range obj.Path {
			switch v := x.(type) {
			case string:
				segs = append(segs, v)
			case map[string]any:
				segs = append(segs, fmt.Sprint(v["value"]))
			}
		}
	case json.Unmarshal(raw, &s) == nil || obj.Raw != "":
		if s == "" {
			s = obj.Raw
		}
		s, _, _ = strings.Cut(s, "?")
		if i := strings.Index(s, "://"); i >= 0 {
			s = s[i+3:]
		}
		parts := strings.Split(s, "/")
		if len(parts) > 0 {
			parts = parts[1:] // the host or {{baseUrl}}
		}
		segs = parts
	}
	var out []string
	for _, seg := range segs {
		if seg == "" {
			continue
		}
		if m := pmVar.FindStringSubmatch(seg); m != nil {
			seg = ":" + m[1]
		}
		out = append(out, seg)
	}
	if len(out) == 0 {
		return ""
	}
	return "/" + strings.Join(out, "/")
}
