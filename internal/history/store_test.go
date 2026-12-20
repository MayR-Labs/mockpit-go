package history

import (
	"net/http"
	"path/filepath"
	"testing"
	"time"
)

func TestStore(t *testing.T) {
	s, err := Open(filepath.Join(t.TempDir(), "history.db"), 150)
	if err != nil {
		t.Fatal(err)
	}
	defer s.Close()
	add := func(method, path string, status int, route string) *Entry {
		e := &Entry{Time: time.Now(), Method: method, Path: path, Status: status, Kind: "route", Route: route,
			ReqHeaders: http.Header{"X-A": {"1"}}, ReqBody: []byte(`{"a":1}`), ReqSize: 7,
			ResHeaders: http.Header{"Content-Type": {"application/json"}}, ResBody: []byte{0xff, 0x00}, ResSize: 10}
		if err := s.Add(e); err != nil {
			t.Fatal(err)
		}
		return e
	}
	first := add("GET", "/users/1", 200, "get-user")
	add("POST", "/login", 422, "login")
	add("GET", "/users/2", 404, "get-user")
	add("GET", "/100%_done", 500, "")

	check := func(f Filter, want int) {
		t.Helper()
		got, err := s.List(f)
		if err != nil {
			t.Fatal(err)
		}
		if len(got) != want {
			t.Fatalf("%+v: %d entries, want %d", f, len(got), want)
		}
	}
	check(Filter{}, 4)
	check(Filter{Method: "get"}, 3)
	check(Filter{Status: "4xx"}, 2)
	check(Filter{Status: "404"}, 1)
	check(Filter{Path: "users"}, 2)
	check(Filter{Path: "100%_"}, 1)
	check(Filter{Path: "0%_d"}, 1)
	check(Filter{Route: "get-user", Status: "2xx"}, 1)
	check(Filter{BeforeID: first.ID + 1}, 1)
	check(Filter{Limit: 2}, 2)

	list, _ := s.List(Filter{})
	if list[0].Path != "/100%_done" {
		t.Fatalf("newest first: %+v", list[0])
	}
	e, err := s.Get(first.ID)
	if err != nil {
		t.Fatal(err)
	}
	if e.ReqBodyText != `{"a":1}` || e.ResBase64 != "/wA=" || !e.ResTruncated || e.ReqTruncated || e.ReqHeaders.Get("X-A") != "1" {
		t.Fatalf("entry %+v", e)
	}
	if _, err := s.Get(999); err != ErrNotFound {
		t.Fatalf("missing entry: %v", err)
	}

	for i := 0; i < 200; i++ {
		add("GET", "/bulk", 200, "")
	}
	all, _ := s.List(Filter{Limit: 500})
	if len(all) > 150+100 {
		t.Fatalf("pruning didn't happen: %d", len(all))
	}
	if err := s.Clear(); err != nil {
		t.Fatal(err)
	}
	check(Filter{}, 0)
}
