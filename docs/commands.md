# Command reference

Global flag: `--non-interactive` (never prompt; on automatically when `CI=true`). Without a terminal mockpit doesn't prompt either and uses the defaults.

Status output goes to stderr; stdout carries only results (`export`, `routes --json`, `import openapi -o -`).

Commands that take `[file...]` read the named config files, or else `mockpit.yaml`, `mockpit.yml` or `mockpit.json` in the current folder, plus every file they `include`.

## Setup

### `mockpit init`

Writes a starter config in the current folder and example files in `.mockpit/data/`: `todos.json` (a resource seed), `report.csv` (a download) and `schemas/login.json` (a request schema). Existing data files are left alone; an existing config makes `init` fail.

The starter shows the main features, each on its own route: templated JSON with fake data, a condition on a path parameter with a named template, a list built from a partial, JSON Schema validation, bearer auth, a sequence, file uploads, a file download, XML with a query value, and a redirect.

Also writes `.mockpit/.gitignore`, which keeps the history database out of git; commit everything else, `.mockpit/data/` included.

Asks for the format, port and base path.

| Flag | Default | |
| :-- | :-- | :-- |
| `--json` | off | write `mockpit.json` instead of `mockpit.yaml` |
| `-y`, `--yes` | off | use the defaults (or the flags) without asking |
| `--port` | `4010` | port |
| `--base-path` | `/api` | prefix for every route; `/` for none |

### `mockpit import openapi <spec>`

Creates a config from an OpenAPI 3.x or Swagger 2.0 document, in JSON or YAML.

- One route per operation; the `id` is the `operationId` (or method and path), the `description` its summary. Path templates such as `/pets/{petId}` are kept as they are.
- Each route answers with its lowest 2xx response by default. Its body is the spec's `example`, else the first of its `examples`, else a sample built from the schema (`$ref`s followed, `allOf` merged, the first `oneOf`/`anyOf`, formats such as `date-time` and `email` filled in).
- Every other documented response answers when the request sends `Prefer: code=<status>`, e.g. `curl -H 'Prefer: code=404' …`.
- Required query and header parameters become `validate.query` and `validate.headers`; the request body schema becomes `validate.body`.
- The base path comes from the first `servers` URL (or Swagger's `basePath`).
- Security becomes `auth`: HTTP bearer (`jwt` when the bearer format is JWT), basic, API key in a header or query, and OAuth 2 or OpenID Connect as bearer. `security: []` on an operation makes it public.

Anything without a mockpit equivalent is reported as a warning.

| Flag | Default | |
| :-- | :-- | :-- |
| `-o`, `--output` | `mockpit.yaml` | file to write (`.json` for JSON, `-` for stdout as YAML) |
| `--force` | off | replace the output file if it exists |

### `mockpit import postman <collection.json>`

Creates a config from a Postman collection (v2.0 or v2.1; export it from Postman as *Collection v2.1*). One route per request, named after it; folders are flattened. Saved example responses become the route's responses: a 2xx example answers by default, the others when the request sends `Prefer: code=<status>`. `{{variable}}` and `:variable` path segments become `:variable` parameters and the host (often `{{baseUrl}}`) is dropped. Requests without a saved example answer `{}`, with a note.

### `mockpit import har <file.har>`

Creates a config from a HAR capture (browser DevTools → Network → *Save all as HAR*, or Charles, Proxyman, mitmproxy). Each method, path and query becomes a route with the response that was received (the last one wins), the same way `mockpit record` saves them. `--base https://api.example.com/v1` keeps only requests under that URL (default: the host of the first request) and strips it from the paths.

All `import` commands take `-o <file>` (default `mockpit.yaml`; `.json` for JSON, `-` for stdout) and `--force`.

### `mockpit record --target <url>`

Starts a proxy that stands in for the target: with `--target https://api.example.com/v1`, a request to `http://localhost:4011/users?page=1` is forwarded to `https://api.example.com/v1/users?page=1`, answered as usual, and saved as a route `GET /users` that matches `page=1`. Calling the same method, path and query again updates that route instead of adding another.

- JSON bodies are saved as `json` (compacted), other text as `body` with its content type (marked `noTemplate` when it contains `{{`), binary bodies as `base64`. Bodies over 4 MiB are passed through but not saved.
- The status is kept, and the headers `Cache-Control`, `Content-Disposition`, `ETag`, `Link`, `Location` and `X-Total-Count`.
- The file is written after each response, so stopping at any time keeps what was recorded. An existing file is added to.

Review the file before committing it: it holds whatever the real API returned, personal data and tokens included.

| Flag | Default | |
| :-- | :-- | :-- |
| `-t`, `--target` | required | the real API's base URL |
| `-o`, `--output` | `recorded.yaml` | config file to write |
| `-p`, `--port` | `4011` | proxy port |
| `--host` | `127.0.0.1` | proxy host |

## Serving

### `mockpit run [file...]`

Serves the mock API and the console, and logs each request:

```
18:42:29 GET    /api/users/7 200 get-user › found 0.2ms
18:42:30 POST   /api/login 422 login 0.3ms
```

- **Hot reload.** The config files, the files their `include` patterns match (new matches count), and the seed and schema files they use are checked every 500 ms. A change is loaded without a restart; an invalid one is reported and the last good config keeps serving. Resource data survives a reload while the resource's definition and seed are unchanged. Host and port changes need a restart.
- **History.** Requests and responses (bodies cut to `server.history.maxBodyBytes`) go to `.mockpit/db.sqlite` next to the first file, keeping the newest `server.history.keep`. `.mockpit/.gitignore` keeps the database out of git. A v0.1.0 `.mockpit/` (with `history.db` and a `.gitignore` that ignored everything) is moved to this layout on the first run.
- **Console.** Printed as a link with the run's token: `http://localhost:4010/__console/#token=…`. See the README's console section.

| Flag | Default | |
| :-- | :-- | :-- |
| `-p`, `--port` | `server.port` | port (`0` picks a free one) |
| `--host` | `server.host` | host to listen on |
| `-q`, `--quiet` | off | don't log requests |
| `--no-watch` | off | don't reload on changes |
| `--no-history` | off | don't store history |
| `--token` | random | console API token; also `MOCKPIT_TOKEN` |
| `--read-only` | off | serve the mock, but refuse console changes to the config and data files (accounts, the docs password and history still work). For production. |
| `--auto-prune <days>` | `server.history.pruneDays` | delete history older than this many days, at start and hourly |
| `--db <path or URL>` | `.mockpit/db.sqlite` | the database for history, console accounts and settings: a SQLite path, `mysql://user:pass@host:3306/db`, `postgres://user:pass@host/db?sslmode=disable` or `mongodb://host/db` (MongoDB needs a `mockpit-full` build). Also `MOCKPIT_DATABASE_URL`. Tables are created on first use. |
| `--record [file]` | off (`recorded.yaml`) | send unmatched requests to `server.proxy.target` and save each answer as a route in the file, which is served at once |
| `--tls-domain <domain>` | none | serve HTTPS with Let's Encrypt certificates (repeatable); see [deploy.md](deploy.md#https) |
| `--tls-email` | none | email for Let's Encrypt notices |
| `--tls-cert`, `--tls-key` | none | serve HTTPS with your own certificate |

Besides the console, `run` serves `/__health`, `/__metrics` and `/__docs`; see [config.md](config.md#health-and-metrics).

#### Console API

The console's JSON API lives under `<console path>/api` and needs the token in an `X-Mockpit-Token` header (with `server.console.auth: password`, the session cookie from signing in instead). In token mode it answers only on a loopback address, with a loopback `Host` header; it never accepts a foreign `Origin`. Scripts can use it with a fixed token:

```bash
mockpit run --token dev &
curl -X POST -H 'X-Mockpit-Token: dev' 'localhost:4010/__console/api/resources/reset?name=todos'
```

| Endpoint | |
| :-- | :-- |
| `GET /info` | version, files (index, path, format, hash), endpoints, base path |
| `GET /files/{i}` | a file as JSON: `{path, format, hash, doc}` |
| `PUT /files/{i}` | `{hash, doc}`: replace a file. 409 if it changed since `hash`, 422 if the result doesn't validate or compile. Written in the file's format, then reloaded. |
| `POST /reload` | reload the files now |
| `POST /resources/reset[?name=a,b]` | restore resources to their seed |
| `GET /data` | files in the data folder: `{dir, files: [{path, size, modified}], maxUpload}`; dot files are left out |
| `PUT /data?path=a/b.csv[&overwrite=1]` | upload the raw request body to that path in the data folder (folders are created). 409 if the file exists and `overwrite` isn't set, 413 over 32 MiB. |
| `GET /history` | newest first; filters `method`, `status` (`404` or `4xx`), `path` (contains), `route`, `kind`, `before` (an id, for paging), `limit` (up to 500) |
| `GET /history/{id}` | one entry with headers and bodies (non-UTF-8 bodies as base64) |
| `DELETE /history` | clear the history |
| `POST /try` | `{method, path, headers, body}`: send a request through the mock, with every route control, and get `{status, statusText, headers, body, base64, size, ms, kind, route, response, dropped}`. The console's *Try it* uses it; these requests are not recorded in the history, the metrics or the request log. `path` includes the base path and query, e.g. `/api/users/7?x=1` |
| `GET /catalog` | what the editors offer: `{rules, ruleGroups, fake, fakeGroups}`, every validation rule with its group, summary, arguments and default message, and every fake data kind with an example |
| `POST /preview` | `{template}`: render a response template against a sample request (`POST /users/42?page=2` with a small JSON body): `{output}`, or 422 `invalid_template` |
| `GET /access` | sign-in mode, current user, accounts, docs access and docs password |
| `PUT /access/mode` | `{mode: "token" \| "password"}`: switch how the console signs in (refused with `--read-only`) |
| `PUT /access/docs` | `{access?, docsPassword?}`: who can read `/__docs`, and the shared docs password |
| `POST /users` | `{username, password}`: add an account |
| `PUT /users/{name}/password` | `{password}`: set a password (signs that user out) |
| `DELETE /users/{name}` | remove an account |

## Checking

### `mockpit validate [file...]`

Loads the files, checks them against the JSON Schema, and compiles them as `run` would (templates, partials, matchers, request schemas, seed files). Prints the first problems and exits 1, or a summary. Warns about files without a `$schema` key.

### `mockpit routes [file...]`

Prints the endpoints in matching order: routes, then each resource's six endpoints, with the response count, the controls that apply (`auth bearer`, `delay 200ms+100`, `limit 10/1m0s`, `chaos`) and the file. `--json` prints them as JSON.

### `mockpit doctor [file...]`

Checks, in order: the files load and compile; each has a `$schema` key; the data folder exists (and points out a `data/` folder left from v0.1.0); no route is hidden behind an earlier route with the same method and path shape that always answers; the port is free; the history database opens; `.mockpit/` isn't in your `.gitignore` (that would keep the data folder out of git); the proxy target answers a `HEAD` (skip with `--offline`). Exits 1 when the config doesn't load or compile, or the history database is broken.

## Exporting

### `mockpit export [file...]`

Merges the files and everything they include into one config and prints it.

| Flag | Default | |
| :-- | :-- | :-- |
| `-f`, `--format` | `json` | `json` (indented), `yaml` or `min-json` (one line) |
| `-o`, `--output` | stdout | write to a file |

## Deploying

### `mockpit compile [file...]`

Builds one executable that holds mockpit, the config files, their includes and the data folder. Copy it to a server and run it: no mockpit install, no config files.

```bash
mockpit compile --port 8080 --host 0.0.0.0 --auto-prune 14 -o shop-mock
./shop-mock                       # serves the mock (read-only)
./shop-mock --db "$DATABASE_URL"  # flags still work and win over the baked ones

mockpit compile --all             # every platform in shop.zip, with SHA256SUMS
```

| Flag | |
| :-- | :-- |
| `-o`, `--output` | file to write (default: named after the config file or folder); with `--all`, the zip |
| `--target os/arch` | build for `linux/amd64`, `linux/arm64`, `darwin/amd64`, `darwin/arm64` or `windows/amd64`: downloads that platform's mockpit release of the same version and checks it against the release's `checksums.txt`, or use `--base` |
| `--all` | build for all five platforms and write one zip (`<name>.zip`) holding `<name>-<os>-<arch>` executables (`.exe` on Windows) and a `SHA256SUMS` file. Check them with `shasum -a 256 -c SHA256SUMS` (or `sha256sum -c`) |
| `--base <binary>` | the mockpit binary to start from |
| `--base-dir <folder>` | take the base binaries (`mockpit-<os>-<arch>`, as the releases name them) from a folder instead of downloading them; useful offline or with a development build |
| `--writable` | let the console edit the bundled config (default: read-only; edits are lost when the binary is replaced) |
| `--port`, `--host`, `--auto-prune`, `--no-history`, `--quiet` | baked into the `run` flags |

The database goes to `.mockpit/db.sqlite` in the working directory (or `$MOCKPIT_DATA_DIR`, `--db`, `$MOCKPIT_DATABASE_URL`). Other commands still work, e.g. `./shop-mock users add ada`. macOS binaries are re-signed with `codesign`, so build them on a Mac (or run `codesign -f -s - <file>` on one). The bundle is not encrypted: keep secrets in environment variables.

### `mockpit users`

Manages console accounts for `server.console.auth: password`: `users list`, `users add <name>`, `users passwd <name>` (also signs the user out everywhere) and `users delete <name>`. Passwords come from a prompt, or `MOCKPIT_PASSWORD` in scripts. `--db` (or `MOCKPIT_DATABASE_URL`) picks the database, `-c` the config files whose `.mockpit/` holds it.

See [deploy.md](deploy.md) for running mockpit on a server.

## Environment variables

| Variable | |
| :-- | :-- |
| `MOCKPIT_TOKEN` | console API token for `run` (`--token` wins) |
| `MOCKPIT_DATABASE_URL` | database for `run` and `users` (`--db` wins) |
| `MOCKPIT_DOCS_PASSWORD` | sets the `/__docs` password when `run` starts |
| `MOCKPIT_PASSWORD` | password for `users add` and `users passwd` without a prompt |
| `MOCKPIT_DATA_DIR` | where a compiled mock keeps its database (default `.mockpit`) |
| `CI` | `true` turns prompts off |
| `NO_COLOR` | plain output |
| `HTTP_PROXY`, `HTTPS_PROXY`, `NO_PROXY` | used by the proxy to reach the target |
