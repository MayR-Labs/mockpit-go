package config

import (
	"bytes"
	"encoding/json"
	"fmt"
	"strings"
)

// StarterOptions shape the file `mockpit init` writes
type StarterOptions struct {
	Port     int
	BasePath string
	Format   string // json or yaml
}

// Starter returns a commented example config showing the main features
func Starter(o StarterOptions) ([]byte, error) {
	tmpl := starterYAML
	o.BasePath = "/" + trimSlashes(o.BasePath)
	if o.BasePath == "/" {
		o.BasePath = ""
		tmpl = strings.Replace(tmpl, "  basePath: {{BASE}}\n", "", 1)
	}
	y := strings.NewReplacer("{{SCHEMA}}", SchemaURL, "{{PORT}}", fmt.Sprint(o.Port), "{{BASE}}", o.BasePath).Replace(tmpl)
	if o.Format != FormatJSON {
		return []byte(y), nil
	}
	js, err := yamlToJSON([]byte(y))
	if err != nil {
		return nil, err
	}
	var buf bytes.Buffer
	if err := json.Indent(&buf, js, "", "  "); err != nil {
		return nil, err
	}
	buf.WriteByte('\n')
	return buf.Bytes(), nil
}

// StarterData are the files `mockpit init` puts in the data folder
var StarterData = map[string]string{
	"todos.json": `[
  { "id": 1, "title": "Try mockpit", "done": true, "tags": ["setup"] },
  { "id": 2, "title": "Point the app at http://localhost:4010", "done": false, "tags": ["setup", "app"] },
  { "id": 3, "title": "Share mockpit.yaml with the team", "done": false, "tags": ["team"] }
]
`,
	"report.csv": "month,signups,revenue\n2026-01,120,4300\n2026-02,180,6100\n2026-03,240,8800\n",
	"schemas/login.json": `{
  "type": "object",
  "required": ["email", "password"],
  "properties": {
    "email": { "type": "string", "format": "email" },
    "password": { "type": "string", "minLength": 8 }
  }
}
`,
}

const starterYAML = `# yaml-language-server: $schema={{SCHEMA}}
# mockpit config: commit this file so your team shares the same mock API.
# Docs: https://github.com/MayR-Labs/mockpit-go/blob/main/docs/config.md
$schema: {{SCHEMA}}
version: 1

server:
  port: {{PORT}}
  basePath: {{BASE}}
  headers:
    X-Powered-By: mockpit
  # delay: 150          # every response waits 150ms...
  # jitter: 100         # ...plus up to 100ms more
  # proxy:
  #   target: https://api.example.com   # unmatched requests go to the real API

# Named responses that routes reuse with "use"
templates:
  notFound:
    status: 404
    json:
      error: not_found
      message: "Nothing has id {{ .params.id }}"

# Snippets used as {{ template "user" . }}
partials:
  user: '{"id": "{{ uuid }}", "name": "{{ name }}", "email": "{{ email }}"}'

# Seeded collections with full CRUD: GET/POST {{BASE}}/todos,
# GET/PUT/PATCH/DELETE {{BASE}}/todos/:id. Filter with ?done=false,
# sort with ?_sort=-id, page with ?_page=1&_limit=2.
resources:
  - name: todos
    path: /todos
    seedFile: todos.json

routes:
  - id: health
    path: /health
    responses:
      - json:
          status: ok
          time: "{{ now }}"

  - id: get-user
    path: /users/:id
    responses:
      - name: missing
        when:
          params:
            id: "0"
        use: notFound
      - name: found
        json:
          id: "{{= .params.id }}"
          name: "{{ name }}"
          email: "{{ email }}"
          joined: '{{ date "-30d" "iso" }}'

  - id: list-users
    path: /users
    responses:
      - contentType: application/json
        body: '[{{ range $i := repeat 3 }}{{ if $i }},{{ end }}{{ template "user" $ }}{{ end }}]'

  - id: login
    method: POST
    path: /login
    validate:
      body: schemas/login.json
    responses:
      - name: wrong password
        when:
          body:
            password: wrong-password
        status: 401
        json:
          error: invalid_credentials
          message: The email or password is incorrect
      - name: ok
        json:
          token: "{{ uuid }}"
          email: "{{ .body.email }}"
        cookies:
          - name: session
            value: "{{ uuid }}"
            httpOnly: true

  - id: me
    path: /me
    auth:
      type: bearer
    responses:
      - json:
          name: "{{ name }}"
          token: "{{ .auth.token }}"

  - id: flaky
    path: /flaky
    strategy: sequence
    responses:
      - status: 503
        json:
          error: unavailable
      - json:
          ok: true

  - id: upload
    method: POST
    path: /upload
    responses:
      - status: 201
        json:
          files: "{{= json .files }}"
          fields: "{{= json .form }}"

  - id: report
    path: /reports/monthly.csv
    responses:
      - file: report.csv
        download: true

  - id: hello-xml
    path: /hello.xml
    responses:
      - xml: "<hello name=\"{{ default \"world\" .query.name }}\"/>"

  - id: old-health
    path: /status
    responses:
      - redirect: "{{BASE}}/health"
        status: 301
`
