# Changelog

All notable changes to this project are documented here. The format follows
[Keep a Changelog](https://keepachangelog.com/en/1.1.0/) and the project uses
[Semantic Versioning](https://semver.org/).

## [Unreleased]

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

[Unreleased]: https://github.com/MayR-Labs/mockpit-go/compare/v0.1.0...HEAD
[0.1.0]: https://github.com/MayR-Labs/mockpit-go/releases/tag/v0.1.0
