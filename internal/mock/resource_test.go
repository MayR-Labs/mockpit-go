package mock

import (
	"encoding/json"
	"strings"
	"testing"
)

func TestResourceCRUD(t *testing.T) {
	e := engine(t, `
server: { basePath: /api }
resources:
  - name: books
    path: /books
    seed:
      - { id: 1, title: Dune, year: 1965, author: { name: Herbert }, tags: [scifi] }
      - { id: 2, title: Emma, year: 1815, author: { name: Austen }, tags: [classic] }
      - { id: 3, title: Ubik, year: 1969, author: { name: Dick }, tags: [scifi] }
  - { name: notes, path: /notes, envelope: true, seedFile: notes.json }
routes:
  - { path: /books/featured, responses: [{ text: featured }] }
`, "notes.json", `[{"id":"a1","text":"x"}]`)
	list := func(q string) (r res, ids []float64) {
		r = call(t, e, "GET", "/api/books"+q, "")
		var items []map[string]any
		if err := json.Unmarshal([]byte(r.body), &items); err != nil {
			t.Fatalf("%s: %v %s", q, err, r.body)
		}
		for _, it := range items {
			ids = append(ids, it["id"].(float64))
		}
		return r, ids
	}
	eq := func(got []float64, want ...float64) {
		t.Helper()
		if len(got) != len(want) {
			t.Fatalf("ids %v, want %v", got, want)
		}
		for i := range got {
			if got[i] != want[i] {
				t.Fatalf("ids %v, want %v", got, want)
			}
		}
	}
	r, ids := list("")
	eq(ids, 1, 2, 3)
	if r.Header().Get("X-Total-Count") != "3" {
		t.Fatal("missing X-Total-Count")
	}
	_, ids = list("?tags=scifi")
	eq(ids, 1, 3)
	_, ids = list("?author.name=Austen")
	eq(ids, 2)
	_, ids = list("?year_gte=1900&_sort=-year")
	eq(ids, 3, 1)
	_, ids = list("?title_like=u&title_ne=Ubik")
	eq(ids, 1)
	_, ids = list("?q=austen")
	eq(ids, 2)
	_, ids = list("?_sort=title&_order=desc")
	eq(ids, 3, 2, 1)
	r, ids = list("?_page=2&_limit=2")
	eq(ids, 3)
	if l := r.Header().Get("Link"); !strings.Contains(l, `rel="prev"`) || strings.Contains(l, `rel="next"`) {
		t.Fatalf("Link %q", l)
	}

	expect(t, call(t, e, "GET", "/api/books/featured", ""), 200, "featured")
	expect(t, call(t, e, "GET", "/api/books/2", ""), 200, `"title":"Emma"`)
	expect(t, call(t, e, "GET", "/api/books/9", ""), 404, "books 9 was not found")

	r = call(t, e, "POST", "/api/books", `{"title":"Neuromancer"}`)
	expect(t, r, 201, `"id":4`)
	if r.Header().Get("Location") != "/api/books/4" {
		t.Fatalf("Location %q", r.Header().Get("Location"))
	}
	expect(t, call(t, e, "POST", "/api/books", `{"id":4,"title":"dup"}`), 409, "conflict")
	expect(t, call(t, e, "POST", "/api/books", `[1]`), 400, "invalid_body")
	expect(t, call(t, e, "POST", "/api/books", "x", "Content-Type: text/plain"), 415)
	expect(t, call(t, e, "POST", "/api/books", "title=Form", "Content-Type: application/x-www-form-urlencoded"), 201, `"title":"Form"`, `"id":5`)

	expect(t, call(t, e, "PUT", "/api/books/4", `{"title":"N","id":99}`), 200, `{"id":4,"title":"N"}`)
	expect(t, call(t, e, "PATCH", "/api/books/1", `{"year":null,"author":{"born":1920}}`), 200, `"author":{"born":1920,"name":"Herbert"}`)
	if b := call(t, e, "GET", "/api/books/1", "").body; strings.Contains(b, "year") {
		t.Fatalf("merge patch null should delete: %s", b)
	}
	expect(t, call(t, e, "DELETE", "/api/books/2", ""), 204)
	expect(t, call(t, e, "DELETE", "/api/books/2", ""), 404)
	r = call(t, e, "DELETE", "/api/books", "")
	expect(t, r, 405)
	if r.Header().Get("Allow") != "GET, HEAD, POST" {
		t.Fatalf("Allow %q", r.Header().Get("Allow"))
	}

	expect(t, call(t, e, "GET", "/api/notes", ""), 200, `{"data":[{"id":"a1","text":"x"}],"meta":{"total":1}}`)
	r = call(t, e, "POST", "/api/notes", `{"text":"y"}`)
	var created map[string]any
	_ = json.Unmarshal([]byte(r.body), &created)
	if id, _ := created["id"].(string); len(id) != 36 {
		t.Fatalf("uuid id expected: %s", r.body)
	}
	expect(t, call(t, e, "GET", "/api/notes?_page=1&_limit=1", ""), 200, `"meta":{"limit":1,"page":1,"pages":2,"total":2}`)

	if n := e.ResetResources("books"); n != 1 {
		t.Fatalf("reset %d", n)
	}
	_, ids = list("")
	eq(ids, 1, 2, 3)
	if b := call(t, e, "GET", "/api/notes", "").body; !strings.Contains(b, `"total":2`) {
		t.Fatalf("notes should be untouched: %s", b)
	}
}

func TestResourceStateSurvivesReload(t *testing.T) {
	src := "resources:\n  - { name: a, path: /a, seed: [{ id: 1 }] }\n  - { name: b, path: /b, seed: [{ id: 1 }] }\n"
	old := engine(t, src)
	call(t, old, "POST", "/a", `{}`)
	call(t, old, "POST", "/b", `{}`)
	next := engine(t, "resources:\n  - { name: a, path: /a, seed: [{ id: 1 }] }\n  - { name: b, path: /b, seed: [{ id: 1, x: 1 }] }\n")
	next.CarryState(old)
	if b := call(t, next, "GET", "/a", "").body; !strings.Contains(b, `"id":2`) {
		t.Fatalf("unchanged resource lost its state: %s", b)
	}
	if b := call(t, next, "GET", "/b", "").body; strings.Contains(b, `"id":2`) {
		t.Fatalf("changed resource kept stale state: %s", b)
	}
}
