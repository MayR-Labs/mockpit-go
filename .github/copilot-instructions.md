# Instructions for AI assistants working on mockpit

## Project overview

mockpit is a Go CLI that serves a mock API from `mockpit.yaml` or `mockpit.json`.
That file (plus the files it `include`s) is the single source of truth: it is
committed and shared by a team. `mockpit run` serves the mocks at
`localhost:<port>/` and an admin console at `localhost:<port>/__console`. SQLite
holds only request history. Everything except the config lives in `.mockpit/`
next to it: `data/` (committed) and `db.sqlite` (ignored by `.mockpit/.gitignore`). See README.md
and docs/.

## Architecture

```
mockpit-go/
├── cmd/                 # Cobra commands only: parse flags, prompt, call internal/, print
│   ├── root.go          # root command, --non-interactive, CI → non-interactive
│   ├── init.go          # starter config and data files
│   ├── run.go           # serve, watch, token
│   ├── validate.go      # validate; load() shared by other commands
│   ├── routes.go        # endpoint table
│   ├── export.go        # merged config as json, yaml or min-json
│   ├── importcmd.go     # import openapi
│   ├── record.go        # recording proxy
│   ├── doctor.go        # health checks
│   ├── prompt.go        # numbered-list prompts on stderr
│   └── output.go        # emoji + color helpers (stderr)
├── internal/
│   ├── config/          # types, load/merge/include, YAML↔JSON (order and comments kept), schema + semantic checks, save, starter
│   ├── mock/            # engine: matching, responses, templating, controls, errors, CORS, resources, proxy
│   ├── jsonschema/      # request validation with readable errors
│   ├── fake/            # fake data generators for templates; catalog.go lists the kinds for the console
│   ├── rules/           # field validation rules; catalog.go describes every rule (group, summary, arguments) for the console and docs/rules.md
│   ├── server/          # HTTP server: engine swap on reload, file watcher, console mount, history capture, request log
│   ├── history/         # SQLite history store (modernc.org/sqlite)
│   ├── console/         # console JSON API + embedded UI (dist/ built from web/)
│   ├── openapi/         # OpenAPI 3 / Swagger 2 → config
│   ├── record/          # reverse proxy that writes routes
│   └── utils/           # colors, atomic writes, .gitignore check
├── schema/              # mockpit.schema.json (embedded, used by validate)
└── main.go
```

## Rules

- The config file is the source of truth. Never store routes, templates or
  resources in SQLite; history is the only thing there.
- Only the config file sits in the project folder; everything else mockpit
  writes goes in `.mockpit/`. Its `.gitignore` lists only the database, since
  `.mockpit/data/` is committed.
- A config change must be added in three places: `internal/config/types.go`,
  `schema/mockpit.schema.json`, and docs/config.md. Strict decoding rejects
  unknown fields, so a field missing from the types breaks loading.
- Saving a file (console, record) goes through `config.Save` / `EncodeOver`,
  which keep the file's format, key order and YAML comments.
- Every path under `/__` is reserved for mockpit; routes may not use it.
- The console API answers only on loopback, checks the `Host` and `Origin`
  headers, and needs the `X-Mockpit-Token` header. Keep all three checks.
- Files named in a config are read through `os.OpenRoot` on the data folder,
  so templates can't reach outside it.
- A reload builds a new engine and swaps it in; a broken config never replaces
  a working one.
- Prompts go through `cmd/prompt.go` and respect `nonInteractive`. CI must
  never hang on a prompt.
- Status output goes to **stderr**; stdout is reserved for results.
- Files are written with `utils.WriteFileAtomic`.
- Keep dependencies pure Go (no cgo).

## Console UI

The UI (Preact + htm, built with Vite) lives in `internal/console/web/` and is
built into `internal/console/dist/`, which is committed so `go build` needs no
Node. After changing the UI run `go generate ./internal/console` and commit
`dist/`; CI fails when `dist/` doesn't match the sources. For live UI work run
`mockpit run --token dev` and `npm run dev` in `web/` (it proxies the API).

`web/src` modules: `api.js` (token, fetch, upload), `lib.js` (htm, helpers,
icons, logo), `ui.js` (form inputs: Field, Combo, Chips, Segmented, Toggle,
KeyValue, ControlCard, Modal, Popover…), `hints.js` (suggestion lists: statuses, headers,
content types, template functions), `editor.js` (CodeMirror code editor with
template completion), `catalog.js` (loads `/catalog`, template previews),
`insert.js` (the Insert template window), `rules.js` (the field rules editor),
`try.js` (the Try it playground, through `POST /api/try`),
`controls.js` (editors for match, auth, validate, rate
limit, chaos, delay, headers, cookies, CORS, errors, proxy, file picker),
`routes.js` (routes list, route and response editors, save bar), `views.js`
(templates, resources, data files, server, history) and `main.js` (shell,
drawer, routing). Editors keep the config's own shape: a field the form
leaves empty is removed, never written as an empty value.

## Coding standards

- `gofmt`, `go vet`, idiomatic Go; wrap errors with `fmt.Errorf("context: %w", err)`.
- Tests: `go test -race ./...`, using `httptest` for the engine, server and console.
- Update README.md, docs/ and CHANGELOG.md with user-visible changes. A new
  validation rule goes in `internal/rules` (the check, its message and its
  catalog entry) and in docs/rules.md; tests check that they agree.
