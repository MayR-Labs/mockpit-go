<p align="center"><img src="docs/assets/logo.svg" width="72" height="72" alt="mockpit logo"></p>

# mockpit

<sub>Made by [MLabs](https://opensource.mlabs.ng) · free and open source</sub>

**mockpit** is a local mock API server you configure with one JSON or YAML file. Commit the file and everyone on the team runs the same mock API: routes, responses, fake data, auth, validation, errors and stateful collections. A console in the browser edits the file for you and shows every request that came in.

```bash
mockpit init      # write a starter mockpit.yaml and .mockpit/data/ folder
mockpit run       # serve the API at localhost:4010 and the console at /__console
```

```yaml
# mockpit.yaml (commit it)
server:
  port: 4010
  basePath: /api
resources:
  - name: todos            # GET/POST /api/todos, GET/PUT/PATCH/DELETE /api/todos/:id
    path: /todos
    seed: [{ id: 1, title: Try mockpit, done: false }]
routes:
  - id: get-user
    path: /users/:id
    responses:
      - when: { params: { id: "0" } }
        status: 404
        json: { error: not_found }
      - json:
          id: "{{= .params.id }}"
          name: "{{ name }}"
          email: "{{ email }}"
```

---

## ✨ Why mockpit?

- **📄 The file is the source of truth.** Mocks live in `mockpit.yaml` or `mockpit.json`, in your repo, reviewed like code. Nothing is locked in one person's app storage. The console writes back to the same file, in its own format, keeping YAML comments.
- **🔁 Hot reload.** Edit the file (or a seed or schema file it uses) and the next request gets the change. A broken edit is reported in the terminal and the last good config keeps serving.
- **🎯 Real matching.** Method and path (`:id`, `{id}`, `*`, `**`), plus conditions on query, headers, cookies, JSON body fields, form fields and raw text. Several responses per route, picked by condition, in sequence or by weighted chance.
- **📨 Every body type.** Accepts JSON, form-urlencoded, multipart with file uploads, text, XML and raw bytes. Answers with JSON, text, HTML, XML, any content type, base64 binary, files from `.mockpit/data/` (downloads with `Content-Disposition` and `Range` support), redirects, cookies and empty responses.
- **🧩 Templates.** Named responses, partials, request values (`{{ .params.id }}`, `{{ .body.email }}`) and fake data (`{{ uuid }}`, `{{ name }}`, `{{ date "-7d" }}`, plus about 85 kinds through `{{ fake "iban" }}`, `{{ fake "avatar" }}`…). Set `server.fakeSeed` for the same values on every run.
- **🌪️ Realistic failure.** Delay and jitter, forced or random 5xx, timeouts and dropped connections. Bearer, API key, basic and JWT auth with proper 401/403 bodies. Field rules (`email: required|email|unique:users`, `items.*.qty: integer|min:1`, `avatar: image|max:2048`: over a hundred, listed in [docs/rules.md](docs/rules.md)) or JSON Schema, with 422 bodies in your API's error format. Rate limits with 429 and `Retry-After`.
- **🗃️ Stateful resources.** A seeded collection gets full CRUD with filters, sorting and pagination, kept in memory and reset on restart or on demand.
- **🔀 Proxy and record.** Send unmatched requests to the real API, or `run --record` to save its answers as routes and keep serving them when it is down. Start from an OpenAPI spec, a Postman collection or a browser HAR with `mockpit import`.
- **📡 Webhooks.** A response can send requests after it answers, like a payment provider's callback, with templates over the request.
- **📦 One static binary.** Pure Go (SQLite included, no cgo); the console is built ahead of time and embedded, so you never need Node.

---

## 📋 Table of Contents

- [Quick Start](#-quick-start)
- [Installation](#-installation)
- [How It Works](#-how-it-works)
- [The Console](#-the-console)
- [Commands](#-commands)
- [Security](#-security)
- [Deploying](#-deploying)
- [Development](#-development)

---

## 🚀 Quick Start

```bash
mkdir my-mock && cd my-mock
mockpit init --yes
mockpit run
```

```
✅ mockpit v0.1.0 serving 16 endpoint(s)
   Mock API  http://localhost:4010/api
   Console   http://localhost:4010/__console/#token=3f9c…
   History   .mockpit/db.sqlite
```

Then, in another terminal:

```bash
curl localhost:4010/api/users/7                    # templated JSON with fake data
curl localhost:4010/api/users/0                    # the 404 response (a condition on :id)
curl -X POST localhost:4010/api/login -H 'Content-Type: application/json' \
     -d '{"email":"ada@example.com","password":"wrong"}'   # 422 from JSON Schema validation
curl localhost:4010/api/me                         # 401: needs a bearer token
curl localhost:4010/api/me -H 'Authorization: Bearer dev'
curl -X POST localhost:4010/api/todos -H 'Content-Type: application/json' -d '{"title":"Ship it"}'
curl 'localhost:4010/api/todos?done=false&_sort=-id'
curl -O -J localhost:4010/api/reports/monthly.csv  # a file download
```

Every request is logged in the terminal and stored in the history. Open the console link to browse it, or to edit a route: it is saved to `mockpit.yaml` and served at once.

Already have an API description or a real API? Start from it instead:

```bash
mockpit import openapi openapi.yaml               # one route per operation
mockpit record --target https://api.example.com   # proxy it and save what it answers
```

---

## 🔧 Installation

### Package managers

| With | Run |
|---|---|
| **Homebrew** (macOS, Linux) | `brew install mayr-labs/tap/mockpit` |
| **winget** (Windows) | `winget install MayRLabs.mockpit` |
| **Go** 1.26+ | `go install github.com/MayR-Labs/mockpit-go/cmd/mockpit@latest` |

With **Scoop** (Windows):

```powershell
scoop bucket add mayr-labs https://github.com/MayR-Labs/scoop-bucket
scoop install mockpit
```

### Install script (Linux, macOS)

```bash
curl -sSL https://raw.githubusercontent.com/MayR-Labs/mockpit-go/main/install.sh | bash
```

The script detects your OS and CPU, downloads the latest release, verifies its SHA-256 checksum and installs it to `/usr/local/bin`. Set `INSTALL_DIR` to install somewhere else:

```bash
curl -sSL https://raw.githubusercontent.com/MayR-Labs/mockpit-go/main/install.sh | INSTALL_DIR="$HOME/.local/bin" bash
```

### Download a binary

Every [release](https://github.com/MayR-Labs/mockpit-go/releases) has binaries for Linux, macOS and Windows, on x64 and ARM64. Check a download's build provenance with the GitHub CLI:

```bash
gh attestation verify mockpit-darwin-arm64 --repo MayR-Labs/mockpit-go
```

### Build from source

```bash
git clone https://github.com/MayR-Labs/mockpit-go && cd mockpit-go
go build -o mockpit ./cmd/mockpit && sudo mv mockpit /usr/local/bin/
```

### Verify the installation

```bash
mockpit --version
```

---

## 🧠 How It Works

| What | Where | Committed? |
| :-- | :-- | :-- |
| Routes, responses, templates, partials, resources, server settings | `mockpit.yaml` / `mockpit.json`, plus any files it `include`s | ✅ yes |
| Files the config uses: downloads, seed data, JSON Schemas | `.mockpit/data/` (or `server.dataDir`) | ✅ yes |
| Request/response history | `.mockpit/db.sqlite` | ❌ `.mockpit/.gitignore` keeps it out |
| Resource data created by clients | memory: reset on restart or from the console | ❌ |

A request is answered by the first match, in this order:

1. **Routes**, in file order. A route matches when its method, path and `match` conditions fit and at least one of its responses' `when` conditions passes; otherwise matching moves on to the next route.
2. **Resources** (`GET/POST /todos`, `GET/PUT/PATCH/DELETE /todos/:id`).
3. **The proxy**, when `server.proxy` is set; otherwise a 404 in your error format.

Before a route's response is written, its controls run in this order: delay and jitter, chaos, rate limit, auth, request validation. A route's control replaces the server's; `auth: { type: none }` makes one route public.

The full config reference, with every field and template helper, is in [docs/config.md](docs/config.md), and every validation rule is in [docs/rules.md](docs/rules.md). The JSON Schema is [schema/mockpit.schema.json](schema/mockpit.schema.json): new files carry a `$schema` key so editors complete and check them.

---

## 🖥️ The Console

`mockpit run` serves the console at `/__console` (change it with `server.console.path`; every path under `/__` is reserved for mockpit).

<p align="center"><img src="docs/assets/screenshots/routes.png" alt="The routes page: each route with its method, path, controls and response statuses" width="860"></p>

- **Routes**: every route in matching order, with search. The editor has a form for everything a route can do, so you never write JSON by hand:
  - **Responses** as tabs. Pick a status from a list with reason phrases, then the body type (JSON, text, HTML, XML, a data file, a redirect, binary, or empty). Bodies get a code editor with syntax highlighting, a Format button, completion for template functions and `.params` names, and an *Insert template* window that browses fake data, dates, request values and logic by category, with a live example of each. Each response can also set headers, cookies and webhooks.
  - **Conditions** ("answer with this response when the `id` path param is `0`") as rows of source, name, operator and value, with suggestions for header names.
  - **Try it**: a playground on every route that fills in path parameters, auth headers and a body with the validated fields, sends the request and shows the status, headers and body. These calls run the real mock but stay out of the history.
  - **Controls** as switches: match conditions, request validation (field rules picked from a grouped list, with an input for each rule's value; a body schema built field by field; JSON Schema; or a file), auth, delay, rate limit and chaos. Each one says in a line what it does, and shows the server-wide setting it falls back to.
- **Resources**: the collection's settings, its seed data (in the config, or a JSON file from the data folder), its endpoints, and a button to reset the data.
- **Templates & partials**, edited with the same response form and code editor.
- **Data files**: what is in `.mockpit/data/`. Upload files by dropping them on the page, or from any file field in the editor.
- **Server**: address, base path, the defaults for every route (auth, delay, rate limit, chaos), CORS, proxy, response headers, error bodies with a preview, history and its clean-up, API docs, HTTPS, metrics and the fake data seed.
- **Access**: team accounts, and who can read the API docs.
- **History**: every request with filters (method, status such as `4xx`, path, route), live refresh, the full request and response, and *Copy as curl*.

<p align="center"><img src="docs/assets/screenshots/route-editor.png" alt="The route editor: request, responses with a condition and a highlighted JSON body" width="640"></p>

<p align="center"><img src="docs/assets/screenshots/history.png" alt="History with a request open next to the list" width="860"></p>

On a phone or a narrow window the sidebar becomes a drawer:

<p align="center"><img src="docs/assets/screenshots/mobile-routes.png" alt="The routes page on a phone" width="260">&nbsp;&nbsp;<img src="docs/assets/screenshots/mobile-drawer.png" alt="The navigation drawer open on a phone" width="260"></p>

Saving checks the edit against the schema and compiles the whole config first; nothing invalid is written. If the file changed on disk since the page loaded, the save is refused rather than overwriting it.

---

## 📖 Commands

| Command | What it does |
| :-- | :-- |
| `mockpit init` | Write a starter config (`--json` for JSON, `--yes` for defaults) and `.mockpit/data/` |
| `mockpit run [file...]` | Serve the mocks and the console, hot-reload, log and store history |
| `mockpit validate [file...]` | Check the files against the schema and compile every route |
| `mockpit routes [file...]` | Table of endpoints in matching order (`--json`) |
| `mockpit export [file...]` | Merge the files into one (`--format json\|yaml\|min-json`) |
| `mockpit import openapi\|postman\|har <file>` | Create a config from OpenAPI 3 / Swagger 2, a Postman collection or a HAR capture |
| `mockpit record --target <url>` | Proxy a real API and save its answers as routes |
| `mockpit doctor [file...]` | Check the config, data folder, shadowed routes, port, history and proxy |
| `mockpit compile [file...]` | Build one executable that serves this mock, for servers |
| `mockpit users add\|passwd\|list\|delete` | Manage console accounts |

Full reference: [docs/commands.md](docs/commands.md).

---

## 🔐 Security

- mockpit listens on `127.0.0.1` by default. With `server.host: 0.0.0.0` the mock API is reachable from your network, but the console still only answers requests from this machine, unless you switch it to team accounts (`server.console.auth: password`).
- With team accounts, passwords are bcrypt hashes, sessions are HttpOnly cookies, and repeated failed sign-ins are locked out for 15 minutes. The first account can only be created with the setup link printed in the terminal.
- The console's API needs the token printed by `mockpit run` (random each run; fix it with `--token` or `MOCKPIT_TOKEN`). The link carries it after `#`, so it never reaches server logs. The API also refuses requests whose `Host` isn't a loopback name (DNS rebinding) or whose `Origin` is another site.
- File responses can't leave the data folder: paths are opened with `os.Root`, so `../` and symlinks out of it fail.
- Recorded routes and history hold whatever the real API or your clients sent. History stays in `.mockpit/db.sqlite`, which `.mockpit/.gitignore` keeps out of git; review recorded files before committing them.

---

## 🚢 Deploying

mockpit is one binary, so it runs best on a **VPS or in a container** (Docker, Kubernetes, Fly.io…); shared hosting that only runs PHP or Node apps usually can't host it. For a shared or production mock:

```bash
mockpit run --read-only --auto-prune 14 --db "$DATABASE_URL" --tls-domain mock.example.com
mockpit compile --target linux/amd64 -o shop-mock   # or ship one self-contained file
mockpit compile --all                               # or one for every platform, zipped with checksums
```

- Team accounts for the console, `--read-only` to lock the config, MySQL, PostgreSQL or MongoDB instead of SQLite, automatic HTTPS, `/__health` and Prometheus `/__metrics`, and OpenAPI docs at `/__docs` (public, team-only or behind a shared password).
- Full guide with systemd and Docker examples: [docs/deploy.md](docs/deploy.md).

---

## 🛠️ Development

```bash
go build ./...
go test -race ./...
gofmt -l . && go vet ./...
```

The console source is in `internal/console/web` (Preact + htm, built with Vite). After changing it, rebuild the embedded files and commit them:

```bash
go generate ./internal/console
```

For a live dev loop, run `mockpit run` on port 4010 and `npm run dev` in `internal/console/web`: Vite proxies the API. See [.github/copilot-instructions.md](.github/copilot-instructions.md) for the architecture and rules.

---

Made by [MLabs](https://opensource.mlabs.ng), the open-source side of [MLabs Technologies](https://mlabs.ng). MIT licensed.
