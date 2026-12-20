package record

import (
	"encoding/base64"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strings"

	"github.com/MayR-Labs/mockpit-go/internal/config"
)

type harFile struct {
	Log struct {
		Entries []struct {
			Request struct {
				Method string `json:"method"`
				URL    string `json:"url"`
			} `json:"request"`
			Response struct {
				Status  int `json:"status"`
				Headers []struct {
					Name  string `json:"name"`
					Value string `json:"value"`
				} `json:"headers"`
				Content struct {
					MimeType string `json:"mimeType"`
					Text     string `json:"text"`
					Encoding string `json:"encoding"`
				} `json:"content"`
			} `json:"response"`
		} `json:"entries"`
	} `json:"log"`
}

// FromHAR turns a browser HAR export into routes, the way record would have
// saved them. Only requests under base (a URL prefix) are kept; with no
// base, the host of the first entry is used.
func FromHAR(path, base string) (*config.File, []string, error) {
	data, err := os.ReadFile(path)
	if err != nil {
		return nil, nil, err
	}
	var h harFile
	if err := json.Unmarshal(data, &h); err != nil {
		return nil, nil, fmt.Errorf("%s: not a HAR file: %w", path, err)
	}
	if base == "" {
		for _, e := range h.Log.Entries {
			if u, err := url.Parse(e.Request.URL); err == nil && u.Host != "" {
				base = u.Scheme + "://" + u.Host
				break
			}
		}
	}
	rec, err := New(base, "")
	if err != nil {
		return nil, nil, err
	}
	var notes []string
	skipped := 0
	for _, e := range h.Log.Entries {
		if !strings.HasPrefix(e.Request.URL, strings.TrimRight(base, "/")) || e.Response.Status == 0 {
			skipped++
			continue
		}
		u, err := url.Parse(e.Request.URL)
		if err != nil {
			skipped++
			continue
		}
		body := []byte(e.Response.Content.Text)
		if e.Response.Content.Encoding == "base64" {
			if body, err = base64.StdEncoding.DecodeString(e.Response.Content.Text); err != nil {
				skipped++
				continue
			}
		}
		res := &http.Response{StatusCode: e.Response.Status, Header: http.Header{}, Request: &http.Request{Method: e.Request.Method, URL: u}, Body: io.NopCloser(strings.NewReader(""))}
		for _, hd := range e.Response.Headers {
			res.Header.Add(hd.Name, hd.Value)
		}
		if res.Header.Get("Content-Type") == "" && e.Response.Content.MimeType != "" {
			res.Header.Set("Content-Type", e.Response.Content.MimeType)
		}
		r := rec.route(res, body)
		replaced := false
		for i, old := range rec.file.Routes {
			if old.ID == r.ID {
				rec.file.Routes[i], replaced = r, true
			}
		}
		if !replaced {
			rec.file.Routes = append(rec.file.Routes, r)
		}
	}
	if skipped > 0 {
		notes = append(notes, fmt.Sprintf("skipped %d entries outside %s or without a response", skipped, base))
	}
	return rec.file, notes, nil
}
