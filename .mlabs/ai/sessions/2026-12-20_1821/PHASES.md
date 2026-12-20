# mockpit build: phased delivery

Started 2026-12-20 18:21. Reference for standards: `deployer-go` (read only).

| Phase | Goal | Scope | Status |
|---|---|---|---|
| 1 | Config + full mock engine + basic CLI | repo files (LICENSE, .gitignore, workflows, install.sh), config load/merge/save (JSON + YAML, order-preserving), JSON Schema, route matching, every request body and response type, response selection, templates/partials/templating/fake data, controls (delay, jitter, chaos, auth, validation, rate limit, error formats), CRUD resources, proxy, CORS; commands `init`, `run` (basic), `validate`, `routes`, `export` | done |
| 2 | Run loop: history, hot reload, logging | SQLite history in `.mockpit/`, hot reload by polling, `.gitignore` offer, admin reset | pending |
| 3 | Console | Vite + Preact console embedded with go:embed (built files committed), token-protected API: file editing that writes back in the file's format, server settings, history browser | pending |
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
