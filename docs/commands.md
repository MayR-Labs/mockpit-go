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

#### Console API

The console's JSON API lives under `<console path>/api` and needs the token in an `X-Mockpit-Token` header. It answers only on a loopback address, with a loopback `Host` header and no foreign `Origin`. Scripts can use it with a fixed token:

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

## Environment variables

| Variable | |
| :-- | :-- |
| `MOCKPIT_TOKEN` | console API token for `run` (`--token` wins) |
| `CI` | `true` turns prompts off |
| `NO_COLOR` | plain output |
| `HTTP_PROXY`, `HTTPS_PROXY`, `NO_PROXY` | used by the proxy to reach the target |
