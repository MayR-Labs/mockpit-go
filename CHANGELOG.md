# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [0.6.0] - 2026-12-21

### Added
- Install with Homebrew, Scoop or winget. See the README for the commands.
- `go install github.com/MayR-Labs/mockpit-go/cmd/mockpit@latest`, which installs the binary as `mockpit`.
- Windows ARM64 binaries, and an archive for every platform with the licence, README and changelog.

### Changed
- Binaries built with `go install` report the version they were built from in `mockpit --version`.

### Fixed
- Try it: sending with Cmd/Ctrl+Enter no longer adds a line to the request body.

## [0.5.0] - 2026-12-21

### Added

- **Insert template.** One window replaces the fake data, dates and request
  menus of the code editors. It groups every template by category (person,
  address, internet, commerce, finance, text, numbers and IDs, dates, logic,
  the request…), searches them, shows a live example of each, and asks for
  the values a template needs (a range, a date offset, a list to pick from)
  before inserting it. In a JSON body it quotes the snippet when needed and
  inserts numbers and booleans as raw JSON with `{{= }}`.
- **A new field rules editor** in *Validate requests*: one block per field,
  one row per rule, picked from a searchable list grouped by purpose, and an
  input made for each rule's value (numbers, other fields, lists of values,
  date formats with examples, a regex with a live test, image dimensions,
  file types, resources). Rules that take no value show no input. Each rule
  can carry its own error message.
- **Every validation rule** now works, 111 in all, among them `exists` and
  `unique` (against the config's resources), file rules (`file`, `image`,
  `mimes`, `mimetypes`, `extensions`, `dimensions`, `encoding`, and sizes in
  kilobytes for uploads), `current_password` (basic auth), `any_of`, `enum`,
  `contains`, `doesnt_contain`, `required_array_keys`, `in_array_keys`, the
  `exclude…`, `present_…`, `missing_…` and `prohibited_if_…` families,
  `prohibits`, `required_if_declined` and `active_url`. `email` takes its
  checks (`rfc`, `strict`, `dns`, `spoof`, `filter`, `filter_unicode`),
  `timezone` its zone groups, `uuid` a version, `alpha…` the `ascii` option,
  and `date_format` several formats.
- [docs/rules.md](docs/rules.md) lists every rule and its arguments.
- **Try it.** Every route page has a playground: it fills in the path
  parameters, auth headers (from the route's or the server's auth) and a body
  with the validated fields, sends the request through the mock and shows the
  status, headers and body. These calls run every control but are not saved
  to the history, the metrics or the request log.
- **The API docs list each route's field rules**, with a sentence on what
  each checks (`x-mockpit-rules` in `openapi.json`).
- **`mockpit compile --all`** builds the mock for every platform and writes
  one zip with the executables and a `SHA256SUMS` file. `--base-dir` takes
  the base binaries from a folder instead of downloading them, and downloads
  are now checked against the release's `checksums.txt`.
- Console API: `GET /catalog` (rules and fake data kinds),
  `POST /preview` (render a template against a sample request) and
  `POST /try` (send a request through the mock, outside the history).

### Changed

- A rule naming an unknown resource, a bad date format, a malformed
  `dimensions` or an unknown `email` check is now a config error.
- `distinct` compares values loosely by default (`1` equals `"1"`), with
  `distinct:strict` for exact comparison.
- Saving from the console keeps the order of keys in YAML files.

### Fixed

- Rule lists may hold objects (`[required, {any_of: [...]}]`) in the JSON
  Schema of the config.

## [0.4.1] - 2026-12-20

### Fixed

- `mockpit compile` without `-o` failed with "open .: is a directory" when
  the config file was named mockpit.yaml.
- The console edits validation rules and offers the new fake data kinds.
- The console edits webhooks (a *Webhooks* section in every response) and
  the server settings added in 0.4.0: history clean-up after days, API docs
  title, HTTPS, metrics and the fake data seed.

## [0.4.0] - 2026-12-20

### Added

- **Laravel-style validation rules.** `validate.rules` checks fields with
  rules such as `required|string|min:12|max:60`, `items.*.qty: integer|gte:1`
  or `{type: string, min: 12}`: about 90 of Laravel's rules, its messages,
  custom `messages`, and the query and body merged.
- **Deploying to servers.** Team accounts for the console
  (`server.console.auth: password`, with a setup link, an Access page and
  `mockpit users`), `run --read-only`, `run --auto-prune <days>` (and
  `history.pruneDays`), and `--db` for MySQL, PostgreSQL or MongoDB (in the
  new `mockpit-full` builds) besides SQLite.
- **API docs at `/__docs`**: OpenAPI 3 generated from the routes, resources,
  rules and schemas, with `openapi.json`. Access is public, team, a shared
  password (changing it signs every reader out) or off.
- **`mockpit compile`** builds one executable holding mockpit and the mock,
  for any platform.
- **Automatic HTTPS** with Let's Encrypt (`--tls-domain`, `server.tls`), or
  your own certificate.
- `/__health` and Prometheus `/__metrics`.
- **Record while serving**: `run --record` saves what the proxy target
  answers as routes and serves them from then on.
- **Webhooks**: a response can call other services after it is sent, with
  templated URL, headers and body, and a delay.
- `mockpit import postman` and `mockpit import har`.
- About 60 more fake data kinds (addresses, commerce, cards, IBANs, internet,
  dates…) and `server.fakeSeed` for repeatable values.
- [docs/deploy.md](docs/deploy.md): VPS, systemd, Docker, HTTPS, databases.

## [0.3.0] - 2026-12-20

### Added

- **A rebuilt console.** Every route, resource and server setting has its own
  form, so you never type JSON: a status picker with reason phrases, body type
  tabs, condition rows, header and content-type suggestions, sliders for chaos
  rates, presets for delays, and a field-by-field builder for body schemas.
- Response bodies, templates and partials get a code editor with syntax
  highlighting for JSON, XML and HTML, a Format button, completion for
  template functions, data and path parameter names, and menus that insert
  fake data, dates and request values.
- A **Data files** page, and upload from any file field: files are saved to
  the data folder. The console API has `GET /data` and `PUT /data?path=`.
- Responses that start from a template show its status and body.
- *Copy curl* on routes and *Copy as curl* on history entries.
- The console works on phones: the sidebar becomes a drawer and forms stack.

### Changed

- The console has roomier spacing, a sidebar, and a save bar that says when
  there are unsaved changes.
- A console link can point at a page: `#/history&token=…`.
- New logo: a JSON object with placeholder dots, `{•••}`, a stand-in API
  response. The console and README say they are made by MLabs.

## [0.2.0] - 2026-12-20

### Changed

- **Everything except the config lives in `.mockpit/`.** The data folder
  default is now `.mockpit/data/` (was `data/`) and the history database is
  `.mockpit/db.sqlite` (was `.mockpit/history.db`). `.mockpit/.gitignore`
  ignores only the database, so commit the folder. To keep using `data/`, set
  `server.dataDir: data`.
- `run` and `init` no longer offer to add `.mockpit/` to your `.gitignore`;
  `doctor` warns when it is listed there, since that hides the data folder.
- A v0.1.0 `.mockpit/` is moved to the new layout on the first run: the
  database is renamed and its `.gitignore` rewritten.

### Fixed

- The console link works with any `--token`, not only hex ones.

## [0.1.0] - 2026-12-20

### Added

- **`mockpit run`** serves a mock API from `mockpit.yaml` or `mockpit.json`
  (plus the files they `include`), logs each request, reloads on changes
  without a restart, and keeps the last good config when an edit is invalid.
- **Routes** match on method, path parameters and wildcards, query, headers,
  cookies and body fields, with operators such as `regex`, `gt` and `in`.
  Responses can be JSON, text, XML, HTML, base64, a file (with range requests
  and downloads), a redirect, or empty, and a route can pick among several by
  condition, sequence, weight or random.
- **Templating** with request data, fake data helpers, partials, named
  response templates and `"{{= expr }}"` to insert JSON values.
- **Controls** at server or route level: delay and jitter, bearer, JWT, basic
  and API key auth, JSON Schema request validation, rate limiting, and chaos
  (errors, timeouts, dropped connections). Error bodies come as a simple
  object, RFC 9457 problem details, or a custom template.
- **Resources**: in-memory CRUD collections with filters, sorting, paging and
  seeds, reset from the console.
- **Proxy**: unmatched requests go to a real API.
- **Console** at `/__console`: edit routes, templates, resources and server
  settings, browse request history, reset resources. Saves go to the config
  file in its own format, keeping YAML comments. Guarded by a per-run token.
  Light and dark themes follow the system setting.
- **History** of requests and responses in `.mockpit/history.db` (SQLite).
- **`mockpit init`**, **`validate`**, **`routes`**, **`export`** (json, yaml,
  min-json), **`import openapi`**, **`record --target`** and **`doctor`**.
- JSON Schema for the config at `schema/mockpit.schema.json`.

[Unreleased]: https://github.com/MayR-Labs/mockpit-go/compare/v0.5.0...HEAD
[0.5.0]: https://github.com/MayR-Labs/mockpit-go/compare/v0.4.1...v0.5.0
[0.4.1]: https://github.com/MayR-Labs/mockpit-go/compare/v0.4.0...v0.4.1
[0.4.0]: https://github.com/MayR-Labs/mockpit-go/compare/v0.3.0...v0.4.0
[0.3.0]: https://github.com/MayR-Labs/mockpit-go/compare/v0.2.0...v0.3.0
[0.2.0]: https://github.com/MayR-Labs/mockpit-go/compare/v0.1.0...v0.2.0
[0.1.0]: https://github.com/MayR-Labs/mockpit-go/releases/tag/v0.1.0
