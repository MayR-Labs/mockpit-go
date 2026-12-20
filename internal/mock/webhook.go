package mock

import (
	"bytes"
	"context"
	"fmt"
	"log"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/MayR-Labs/mockpit-go/internal/config"
)

// webhook is a compiled config.Webhook; every part is a template over the
// triggering request
type webhook struct {
	url     text
	method  string
	headers map[string]text
	json    *jsonTemplate
	body    text
	delay   time.Duration
}

var webhookClient = &http.Client{Timeout: 15 * time.Second}

func (e *Engine) compileWebhook(c *config.Webhook, plain bool) (*webhook, error) {
	if c.URL == "" {
		return nil, fmt.Errorf("url is required")
	}
	wh := &webhook{method: strings.ToUpper(c.Method), headers: map[string]text{}}
	if wh.method == "" {
		wh.method = http.MethodPost
	}
	var err error
	if wh.url, err = e.tpl.compile(c.URL, plain); err != nil {
		return nil, fmt.Errorf("url: %w", err)
	}
	for k, v := range c.Headers {
		if wh.headers[k], err = e.tpl.compile(v, plain); err != nil {
			return nil, fmt.Errorf("header %s: %w", k, err)
		}
	}
	if len(c.JSON) > 0 {
		if wh.json, err = e.tpl.compileJSON(c.JSON, plain); err != nil {
			return nil, fmt.Errorf("json: %w", err)
		}
	} else if wh.body, err = e.tpl.compile(c.Body, plain); err != nil {
		return nil, fmt.Errorf("body: %w", err)
	}
	if c.Delay != nil {
		wh.delay = time.Duration(*c.Delay) * time.Millisecond
	}
	return wh, nil
}

// fireWebhooks renders the hooks now (while the request data is valid) and
// sends them in the background
func (e *Engine) fireWebhooks(hooks []*webhook, data map[string]any) {
	for _, wh := range hooks {
		req, err := wh.build(data)
		if err != nil {
			log.Printf("webhook: %v", err)
			continue
		}
		go func(d time.Duration) {
			if d > 0 {
				time.Sleep(d)
			}
			res, err := webhookClient.Do(req)
			if err != nil {
				log.Printf("webhook %s %s: %v", req.Method, req.URL, err)
				return
			}
			res.Body.Close()
			if res.StatusCode >= 400 {
				log.Printf("webhook %s %s: %s", req.Method, req.URL, res.Status)
			}
		}(wh.delay)
	}
}

func (wh *webhook) build(data map[string]any) (*http.Request, error) {
	u, err := wh.url.render(data)
	if err != nil {
		return nil, err
	}
	if p, err := url.Parse(u); err != nil || (p.Scheme != "http" && p.Scheme != "https") {
		return nil, fmt.Errorf("%q is not an http(s) URL", u)
	}
	var body []byte
	ct := ""
	if wh.json != nil {
		if body, err = wh.json.render(data); err != nil {
			return nil, err
		}
		ct = "application/json"
	} else {
		s, err := wh.body.render(data)
		if err != nil {
			return nil, err
		}
		body = []byte(s)
	}
	req, err := http.NewRequestWithContext(context.Background(), wh.method, u, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	if ct != "" {
		req.Header.Set("Content-Type", ct)
	}
	req.Header.Set("User-Agent", "mockpit-webhook")
	for k, v := range wh.headers {
		s, err := v.render(data)
		if err != nil {
			return nil, err
		}
		req.Header.Set(k, s)
	}
	return req, nil
}
