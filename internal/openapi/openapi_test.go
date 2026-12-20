package openapi

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/MayR-Labs/mockpit-go/internal/config"
	"github.com/MayR-Labs/mockpit-go/internal/mock"
)

const spec = `openapi: 3.0.3
info: { title: Pets, version: "1" }
servers: [{ url: "https://api.example.com/v1" }]
security: [{ bearer: [] }]
components:
  securitySchemes:
    bearer: { type: http, scheme: bearer }
    key: { type: apiKey, in: header, name: X-Key }
  schemas:
    Pet:
      type: object
      required: [name]
      properties:
        id: { type: integer, minimum: 1 }
        name: { type: string, example: Rex }
        born: { type: string, format: date }
        tags: { type: array, items: { type: string } }
        weight: { type: number, minimum: 0, exclusiveMinimum: true, nullable: true }
paths:
  /pets:
    get:
      operationId: listPets
      security: []
      parameters:
        - { name: limit, in: query, required: true, schema: { type: integer, maximum: 50 } }
      responses:
        "200":
          description: OK
          content:
            application/json:
              schema: { type: array, items: { $ref: "#/components/schemas/Pet" } }
    post:
      operationId: createPet
      security: [{ key: [] }]
      requestBody:
        required: true
        content:
          application/json: { schema: { $ref: "#/components/schemas/Pet" } }
      responses:
        "201":
          description: Created
          content:
            application/json:
              examples:
                rex: { value: { id: 7, name: Rex } }
        "409": { description: Exists }
  /pets/{petId}:
    get:
      summary: Get a pet
      responses:
        "200":
          description: OK
          content:
            application/json: { example: { id: 1, name: Tom } }
        "404":
          description: Not found
          content:
            application/json: { example: { error: missing } }
`

func TestOpenAPIImportServes(t *testing.T) {
	dir := t.TempDir()
	p := filepath.Join(dir, "spec.yaml")
	if err := os.WriteFile(p, []byte(spec), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := Import(p)
	if err != nil {
		t.Fatal(err)
	}
	if res.File.Server.BasePath != "/v1" || res.File.Server.Auth.Type != "bearer" || len(res.File.Routes) != 3 {
		b, _ := json.MarshalIndent(res.File, "", " ")
		t.Fatalf("unexpected conversion:\n%s", b)
	}
	out := filepath.Join(dir, "mockpit.yaml")
	if err := config.Save(out, res.File); err != nil {
		t.Fatal(err)
	}
	set, err := config.Load([]string{out})
	if err != nil {
		t.Fatal(err)
	}
	e, err := mock.New(set)
	if err != nil {
		t.Fatal(err)
	}
	ts := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		r, _ = mock.WithMeta(r)
		e.ServeHTTP(w, r)
	}))
	defer ts.Close()
	call := func(method, path, body string, h ...string) (int, string) {
		r, _ := http.NewRequest(method, ts.URL+path, strings.NewReader(body))
		if body != "" {
			r.Header.Set("Content-Type", "application/json")
		}
		for i := 0; i+1 < len(h); i += 2 {
			r.Header.Set(h[i], h[i+1])
		}
		res, err := http.DefaultClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		b, _ := io.ReadAll(res.Body)
		return res.StatusCode, string(b)
	}
	check := func(code int, body string, wantCode int, want string) {
		t.Helper()
		if code != wantCode || !strings.Contains(body, want) {
			t.Fatalf("got %d %s, want %d containing %s", code, body, wantCode, want)
		}
	}
	code, body := call("GET", "/v1/pets?limit=5", "")
	check(code, body, 200, `"name":"Rex"`)
	code, body = call("GET", "/v1/pets?limit=500", "")
	check(code, body, 422, `"field":"/limit"`)
	code, body = call("POST", "/v1/pets", `{"name":"Rex"}`)
	check(code, body, 401, "X-Key")
	code, body = call("POST", "/v1/pets", `{"id":3}`, "X-Key", "k")
	check(code, body, 422, "name")
	code, body = call("POST", "/v1/pets", `{"name":"Rex","weight":null}`, "X-Key", "k")
	check(code, body, 201, `{"id":7,"name":"Rex"}`)
	code, body = call("POST", "/v1/pets", `{"name":"Rex","weight":0}`, "X-Key", "k")
	check(code, body, 422, "weight")
	code, body = call("POST", "/v1/pets", `{"name":"Rex"}`, "X-Key", "k", "Prefer", "code=409")
	check(code, body, 409, "")
	code, body = call("GET", "/v1/pets/1", "")
	check(code, body, 401, "unauthorized")
	code, body = call("GET", "/v1/pets/1", "", "Authorization", "Bearer x")
	check(code, body, 200, `"name":"Tom"`)
	code, body = call("GET", "/v1/pets/1", "", "Authorization", "Bearer x", "Prefer", "code=404")
	check(code, body, 404, "missing")
}

func TestNotOpenAPI(t *testing.T) {
	if _, err := Convert([]byte(`{"hello": 1}`)); err == nil {
		t.Fatal("expected an error")
	}
}
