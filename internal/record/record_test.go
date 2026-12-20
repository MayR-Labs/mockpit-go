package record

import (
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/mock"
)

func TestRecordThenReplay(t *testing.T) {
	calls := 0
	upstream := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		calls++
		switch r.URL.Path {
		case "/v1/users":
			w.Header().Set("Content-Type", "application/json")
			w.Header().Set("X-Total-Count", "2")
			_, _ = io.WriteString(w, `{"users": [{"id": 1}], "call": `+string(rune('0'+calls))+`}`)
		case "/v1/logo.png":
			w.Header().Set("Content-Type", "image/png")
			_, _ = w.Write([]byte{0x89, 'P', 'N', 'G', 0xff})
		default:
			w.Header().Set("Content-Type", "text/html")
			w.WriteHeader(404)
			_, _ = io.WriteString(w, "<h1>{{nope}}</h1>")
		}
	}))
	defer upstream.Close()

	out := filepath.Join(t.TempDir(), "recorded.yaml")
	rec, err := New(upstream.URL+"/v1", out)
	if err != nil {
		t.Fatal(err)
	}
	proxy := httptest.NewServer(rec.Handler())
	defer proxy.Close()
	get := func(base, path string) (int, string) {
		res, err := http.Get(base + path)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	get(proxy.URL, "/users?page=1")
	if _, body := get(proxy.URL, "/users?page=1"); !strings.Contains(body, `"call": 2`) {
		t.Fatalf("proxied body %s", body)
	}
	get(proxy.URL, "/logo.png")
	get(proxy.URL, "/missing")

	set, err := config.Load([]string{out})
	if err != nil {
		t.Fatal(err)
	}
	if len(set.Routes) != 3 {
		t.Fatalf("want 3 routes (repeat call updates), got %d", len(set.Routes))
	}
	e, err := mock.New(set)
	if err != nil {
		t.Fatal(err)
	}
	mockSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r, _ = mock.WithMeta(r)
		e.ServeHTTP(w, r)
	}))
	defer mockSrv.Close()
	if code, body := get(mockSrv.URL, "/users?page=1"); code != 200 || body != `{"users":[{"id":1}],"call":2}` {
		t.Fatalf("replay: %d %s", code, body)
	}
	if code, _ := get(mockSrv.URL, "/users?page=2"); code != 404 {
		t.Fatalf("query should be part of the match, got %d", code)
	}
	if code, body := get(mockSrv.URL, "/logo.png"); code != 200 || body != "\x89PNG\xff" {
		t.Fatalf("binary replay: %d %q", code, body)
	}
	if code, body := get(mockSrv.URL, "/missing"); code != 404 || body != "<h1>{{nope}}</h1>" {
		t.Fatalf("text replay: %d %s", code, body)
	}
}
