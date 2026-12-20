# mockpit build: phased delivery

Started 2026-12-20 18:21. Reference for standards: `deployer-go` (read only).

| Phase | Goal | Scope | Status |
|---|---|---|---|
| 1 | Config + full mock engine + basic CLI | repo files (LICENSE, .gitignore, workflows, install.sh), config load/merge/save (JSON + YAML, order-preserving), JSON Schema, route matching, every request body and response type, response selection, templates/partials/templating/fake data, controls (delay, jitter, chaos, auth, validation, rate limit, error formats), CRUD resources, proxy, CORS; commands `init`, `run` (basic), `validate`, `routes`, `export` | done |
| 2 | Run loop: history, hot reload, logging | SQLite history in `.mockpit/`, hot reload by polling, `.gitignore` offer | done |
| 3 | Console | Vite + Preact console embedded with go:embed (built files committed), token-protected API: file editing that writes back in the file's format, server settings, history browser | done |
| 4 | Import, record, doctor, docs | `import openapi`, `record --target`, `doctor`, README, docs/commands.md, docs/config.md, CHANGELOG, copilot instructions | pending |

Plan change (phase 1): the original phases 1 and 2 (core engine, then controls/resources/proxy) were merged, because controls, resources and the proxy hook into request dispatch; splitting them would have meant writing stubs only to replace them.

## Log

### Phase 1: config, engine, basic CLI (done)

- **Config** (`internal/config`): YAML is converted to JSON through `yaml.Node`, so key order survives; free-form values (JSON bodies, seeds, schemas) are `json.RawMessage`. Saving re-emits JSON (2-space) or block YAML (multi-line strings as `|` blocks) in the same order. Comments in YAML are not kept on save (noted for docs). Strict decoding + embedded JSON Schema (`schema/mockpit.schema.json`) + semantic checks (`/__` reserved, `use` references and cycles, duplicate ids, `**` placement). `include:` globs and extra CLI files are merged; only one file may hold `server`.
- **Engine** (`internal/mock`): first-match routing in file order (routes, then resources, then proxy/404). Path `:p`, `{p}`, `*`, `**`. Matchers: literal, list, operators (equals, not, contains, regex, startsWith, endsWith, exists, oneOf, gt/gte/lt/lte) over params, query, headers, cookies, JSON body paths, form fields, raw text. If none of a route's responses pass their `when`, matching continues with the next route. Strategies first/sequence/random(weight). Text/template with partials, request data (`.params`, `.query`, `.headers` lowercase, `.body`, `.form`, `.files`, `.auth`, ...) and fake helpers; JSON bodies are templated string-by-string, `"{{= expr }}"` inserts raw JSON. Files served via `os.OpenRoot` (no traversal) and `http.ServeContent` (ranges).
- **Controls** order: delay → chaos → rate limit → auth → validation. Error bodies: simple / RFC 9457 problem / custom template.
- **Resources**: CRUD with json-server-style query params, merge-patch PATCH, envelope option; state carried across reloads when the resource definition is unchanged.
- **CLI**: `init` (interactive or `--yes`, `--json`), `run` (basic: serve + request log), `validate`, `routes` (table or `--json`), `export --format json|yaml|min-json`.
- **Repo**: LICENSE, .gitignore, build/release workflows (release now runs tests before building), dependabot, install.sh adapted from deployer-go.
- Decisions: JSON Schema draft 2020-12 for request validation with `format` assertions on; weight minimum 1 (0 can't be told apart from unset).
- Verified: `go vet`, `gofmt`, `go test ./...` pass; `mockpit init --yes && mockpit run` checked with curl for every starter route.
- Open: README/docs/CHANGELOG are written in phase 4.

### Phase 2: history, hot reload, .mockpit (done)

- `internal/history`: SQLite via `modernc.org/sqlite` (no cgo), WAL, one connection. Entries keep method, path, query, status, duration, what served it (kind/route/response), headers and bodies cut to `server.history.maxBodyBytes` (default 64 KiB). Non-UTF-8 bodies come back as base64. Pruned to `server.history.keep` (default 5000) every 100 inserts. Filters: method, status (`404` or `4xx`), path substring (LIKE-escaped), route, kind, cursor (`BeforeID`), limit.
- `internal/server`: history writes go through a buffered channel so a slow disk never slows a mock (entries are dropped if 1024 are queued). `Reload` swaps engines atomically; a failed reload keeps the last good engine. The watcher polls every 500 ms: named files, included files (globs re-expanded, so new matches reload), and data files the engine read (seed files, schema files). Polling was chosen over fsnotify: no dependency, and editors that save by rename work.
- `.mockpit/` gets its own `.gitignore` (`*`), so it is never committed even without a root `.gitignore`; `run` also offers once per project to add `.mockpit/` to an existing `.gitignore` (marker file in `.mockpit/`).
- `/__` paths other than the console answer 404; the console (phase 3) only answers loopback clients.
- `run` flags: `--no-watch`, `--no-history`; warns when a reload changes host/port (needs a restart).
- Verified: unit tests for the store and for reload/broken-edit/seed-file/history capture; manual run with live edits.

### Phase 3: console (done)

- `internal/console`: `//go:embed all:dist` serves the prebuilt UI; `go generate ./internal/console` rebuilds it (`web/` → `npm ci && npm run build`). Asset names carry no hash, so CI (`console` job in build.yml, using the runner's Node) rebuilds and fails if `dist/` is stale.
- API under `<consolePath>/api/`: `info`, `files/{i}` GET/PUT, `history` list/clear, `history/{id}`, `resources/reset[?name=]`, `reload`. Every call needs `X-Mockpit-Token`; also requires a loopback `Host` (DNS rebinding) and a same-origin `Origin` when sent; the console path only answers loopback clients. Token: random per run, or `--token` / `MOCKPIT_TOKEN` (for scripts that reset resources). The link carries it in the URL fragment (`#token=`), which never reaches server logs.
- Saving: the edit must be based on the file's current hash (409 otherwise), pass the schema, and the whole config must load and compile with it (`config.LoadWith` + `mock.New`) before anything is written; then it is written in the file's own format and the server reloads. YAML comments are carried over to keys/items still present (items matched by `id`/`name`, else position) — added after seeing the first browser test drop them.
- UI (Preact + htm, no JSX build plugin; 41 KB): routes table in matching order, route editor (form or raw JSON; responses with body type, status, headers, when, cookies, use/weight; controls as JSON with hints; curl line), templates & partials, resources (edit, reset data, open), server settings, history with filters, live refresh, paging and request/response detail.
- Verified: console API tests (auth, rebinding/CSRF guards, stale hash, schema and semantic rejection, edit served without restart, YAML kept block-style, history excludes console calls, resource reset); in the browser: edited the health route's body and status, saved, and curl got the new 202 response immediately; history list/detail, resources and server pages render.
- Open: UI is checked in Chromium (built-in browser) only; no automated UI tests.
