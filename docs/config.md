# Config reference

A mockpit config is a YAML or JSON file with the same fields either way. `mockpit run` looks for `mockpit.yaml`, `mockpit.yml` or `mockpit.json` in the current folder, or takes the files you name. The JSON Schema is [schema/mockpit.schema.json](../schema/mockpit.schema.json); start the file with its `$schema` key for completion in your editor (`mockpit init` does).

```yaml
$schema: https://raw.githubusercontent.com/MayR-Labs/mockpit-go/main/schema/mockpit.schema.json
version: 1
include: [mocks/*.yaml]   # more files
server: { ... }
templates: { ... }        # named responses
partials: { ... }         # named template snippets
resources: [ ... ]        # seeded CRUD collections
routes: [ ... ]
```

Contents:

- [Files](#files)
- [server](#server)
- [routes](#routes)
- [Matching conditions](#matching-conditions)
- [responses](#responses)
- [Templating](#templating)
- [templates and partials](#templates-and-partials)
- [Controls](#controls): delay, chaos, auth, validate, rateLimit
- [Error bodies](#error-bodies)
- [resources](#resources)
- [Proxy](#proxy)

## Files

- **Several files.** Name them on the command line (`mockpit run base.yaml users.yaml`) or list glob patterns in `include` (relative to the file that includes them). Routes and resources are added in load order; templates and partials share one namespace, so a name may be defined once. Only one file may have a `server` section.
- **Next to the config, everything mockpit uses lives in `.mockpit/`.** Commit the folder: `.mockpit/.gitignore` keeps only the history database (`db.sqlite`) out of git. Don't list `.mockpit/` in your own `.gitignore`, or the data folder won't be committed.
- **The data folder** (`server.dataDir`, default `.mockpit/data/`) holds files served by `file` responses, `seedFile`s and JSON Schema files. Paths in the config are relative to it and can't leave it.
- **Saving from the console** rewrites the file in its own format: JSON with two-space indents, or block YAML with multi-line strings as `|` blocks. YAML comments stay attached to the keys and list items they were on (list items are matched by `id` or `name`, else by position). Anchors and aliases are expanded.

## server

| Field | Default | Meaning |
| :-- | :-- | :-- |
| `port` | `4010` | Port. `run --port` overrides it. |
| `host` | `127.0.0.1` | `0.0.0.0` listens on every interface; the console still only answers this machine. |
| `basePath` | none | Prefix for every route and resource, e.g. `/api/v1`. |
| `dataDir` | `.mockpit/data` | The data folder, relative to the first file. |
| `maxBodyBytes` | 32 MiB | Larger request bodies get 413. |
| `headers` | none | Headers added to every response. |
| `cors` | on, any origin | `enabled`, `origins` (`["*"]` or a list), `methods`, `headers` (default: what the browser asks for), `exposeHeaders`, `credentials`, `maxAge` (seconds, default 600). Preflights get 204. |
| `console` | on, `/__console` | `enabled`, `path` (must start with `/__`). |
| `history` | on | `enabled`, `keep` (entries, default 5000), `maxBodyBytes` (stored per body, default 64 KiB). |
| `errors` | simple | Shape of mockpit's own error bodies; see [Error bodies](#error-bodies). |
| `proxy` | none | Send unmatched requests to a real API; see [Proxy](#proxy). |
| `delay`, `jitter`, `auth`, `rateLimit`, `chaos` | none | Defaults for every route and resource; see [Controls](#controls). |

Every path starting with `/__` is reserved for mockpit: routes, resources and `basePath` can't use it.

Host and port changes need a restart; everything else reloads live.

## routes

```yaml
routes:
  - id: get-order            # optional, unique; shown in logs and history
    description: One order
    method: GET              # default GET; * or ANY matches any method
    path: /orders/:id
    match: { headers: { X-Tenant: acme } }   # the route only applies when these pass
    strategy: first          # first (default), sequence or random
    responses: [ ... ]
    validate: { ... }        # controls, see below
    auth: { type: bearer }
    delay: 200
    disabled: false
```

**Paths.** Segments are literal, `:name` or `{name}` (a parameter), `*` (any one segment) or `**` (the rest of the path, last segment only; read it as `{{ index .params "**" }}`). A trailing slash doesn't matter. `HEAD` requests match `GET` routes.

**Order.** Routes are tried in file order, so put specific routes (`/users/me`) before general ones (`/users/:id`). `mockpit doctor` warns about a route that can never match because an earlier one always answers.

**Strategy.** Among the responses whose `when` passes:

- `first`: the first one.
- `sequence`: each in turn, starting over after the last (the counter resets on reload).
- `random`: picked by `weight` (default 1).

When no response passes, matching continues with the next route. A route without responses answers 200 with an empty body.

## Matching conditions

`match` (on a route) and `when` (on a response) take the same conditions. All of them must pass.

```yaml
when:
  params:  { id: "0" }
  query:   { tab: [inbox, archive] }            # a list means one of
  headers: { X-Mode: { regex: "^test" } }       # header names are case-insensitive
  cookies: { session: { exists: true } }
  body:    { user.roles.0: admin, user.age: { gte: 18 } }   # JSON paths with dots
  form:    { kind: { startsWith: up } }         # urlencoded or multipart fields
  text:    { contains: "<id>1</id>" }           # the raw body as text
```

A value is a literal (compared as text, so `1` matches `"1"`), a list (one of), `null` (must be absent), or an object of operators, all of which must pass:

| Operator | Passes when the value… |
| :-- | :-- |
| `equals`, `not` | equals / doesn't equal the argument |
| `contains`, `startsWith`, `endsWith` | contains / starts / ends with the text |
| `regex` | matches the regular expression (Go syntax) |
| `oneOf` | equals one of the list |
| `exists` | is present (`true`) or absent (`false`) |
| `gt`, `gte`, `lt`, `lte` | is a number greater / less than the argument |

For a query parameter, header or form field sent more than once, a condition passes when any of the values passes. `body` paths also read form fields when the body is a form.

## responses

```yaml
responses:
  - name: created           # shown in logs and history
    when: { ... }
    status: 201              # default 200, or 302 for a redirect
    headers: { X-Request-Id: "{{ uuid }}" }
    cookies:
      - { name: session, value: "{{ uuid }}", httpOnly: true, sameSite: lax, maxAge: 3600, path: /, secure: false }
    json: { id: "{{= .params.id }}" }
    delay: 50               # replaces the route's delay for this response
```

Set at most one body:

| Field | Sends | Default Content-Type |
| :-- | :-- | :-- |
| `json` | a JSON value (any YAML/JSON value); key order is kept | `application/json` |
| `text` | text | `text/plain; charset=utf-8` |
| `html` | HTML | `text/html; charset=utf-8` |
| `xml` | XML | `application/xml; charset=utf-8` |
| `body` | anything; set `contentType` | `application/json` if it is JSON, else sniffed |
| `base64` | binary, written as base64 | sniffed |
| `file` | a file from the data folder (the path may be a template) | from the extension |
| `redirect` | nothing; sets `Location` | none |
| none | an empty body | none |

`contentType` overrides the default. For `file`, `download: true` (or a `filename`) adds `Content-Disposition: attachment`; with status 200 the file supports `Range` and conditional requests. A missing file answers 404.

`use: <template>` starts from a named template; fields set on the response replace the template's (headers and cookies are merged, a body replaces the template's body). `noTemplate: true` sends strings exactly as written.

## Templating

Every string in a response (body, `json` strings, headers, cookie values, `file`, `redirect`) is a [Go template](https://pkg.go.dev/text/template) when it contains `{{`. The request is available as:

| Value | Holds |
| :-- | :-- |
| `.method`, `.path` | method; path without the base path |
| `.params.id` | path parameters |
| `.query.page`, `.queryAll.tag` | first value / all values of a query parameter |
| `.headers` | headers, names in lowercase: `{{ index .headers "x-request-id" }}` |
| `.cookies.session` | cookies |
| `.body` | the JSON body, the form fields, or the text; `{{ .body.user.email }}` |
| `.form.name`, `.files` | form fields; uploaded files (`field`, `filename`, `contentType`, `size`) |
| `.raw` | the raw body as text |
| `.auth` | after auth: JWT claims, `.auth.username` (basic), `.auth.token`, `.auth.key` |
| `.ip` | the client address |

A missing value prints as an empty string. Use `index` for names with dashes, and `get` for paths that may not exist (`{{ get .body "user.name" }}`).

**Raw JSON.** Inside a `json` body every string stays a string: `"{{ .params.id }}"` gives `"7"`. A string written as `"{{= expr }}"` inserts the result as JSON instead, when it is valid JSON: `"{{= .params.id }}"` gives `7`, `"{{= json .body.tags }}"` gives a list.

**Helpers:**

| Helper | Example | Gives |
| :-- | :-- | :-- |
| `uuid` | `{{ uuid }}` | a random UUID v4 |
| `name`, `firstName`, `lastName`, `username` | `{{ name }}` | `Grace Hopper` |
| `email`, `phone`, `company`, `city`, `country`, `street`, `url`, `ip` | `{{ email }}` | `ada.lovelace@example.com` |
| `word`, `sentence`, `paragraph`, `lorem n` | `{{ lorem 5 }}` | lorem ipsum |
| `number [min] max`, `float min max [decimals]`, `bool` | `{{ number 1 100 }}` | `42` |
| `fake "kind"` | `{{ fake "city" }}` | any of the above by name, plus `date`, `datetime` |
| `now [layout]` | `{{ now "iso" }}` | the time now |
| `date [offset] [layout]` | `{{ date "-7d" "2006-01-02" }}` | a date relative to now (`-7d`, `+2h`, `30m`) |
| `pastDate [layout]`, `timestamp` | `{{ timestamp }}` | a date in the last year; Unix seconds |
| `pick a b c`, `list a b`, `repeat n` | `{{ pick "new" "paid" }}` | one at random; a list; `0..n-1` to range over |
| `json v`, `get v "a.b"`, `default def v` | `{{ json .body }}` | JSON text; a value at a path; a fallback |
| `int`, `string`, `upper`, `lower`, `trim`, `replace old new s`, `split sep s`, `join sep list`, `contains sub s`, `base64` | `{{ .query.q \| upper }}` | text helpers |
| `add`, `sub`, `mul`, `div`, `mod`, `seq i` | `{{ add .query.page 1 }}` | arithmetic; `seq` is `i+1` |

Layouts are Go layouts (`2006-01-02T15:04:05Z07:00`) or `iso`, `rfc3339`, `unix`, `unixms`, `http`.

A list built with a template:

```yaml
- contentType: application/json
  body: '[{{ range $i := repeat 3 }}{{ if $i }},{{ end }}{"id": {{ seq $i }}, "name": "{{ name }}"}{{ end }}]'
```

A template error answers 500 with `template_error` and is logged.

## templates and partials

```yaml
templates:
  notFound:
    status: 404
    json: { error: not_found, message: "No {{ .params.id }}" }
  created: { status: 201, headers: { Location: "{{ .path }}/{{ uuid }}" } }
partials:
  user: '{"id": "{{ uuid }}", "name": "{{ name }}"}'
routes:
  - path: /users/:id
    responses:
      - { use: notFound, when: { params: { id: "0" } } }
      - { contentType: application/json, body: '{{ template "user" . }}' }
```

Templates may `use` other templates. Partials are used in any templated string as `{{ template "name" . }}`; pass `.` (or `$` inside `range`) so the partial sees the request.

## Controls

Set on `server` (the default for everything), on a route, or on a resource. A route's value replaces the server's.

### delay and jitter

`delay: 300` waits 300 ms before answering; `jitter: 200` adds up to 200 ms at random. A response's own `delay` replaces the route's.

### chaos

```yaml
chaos:
  force: error        # error, timeout or drop: always fail this way
  status: 503         # for errors (default 500)
  errorRate: 0.1      # or fail at random: 10% of requests get the error status
  timeoutRate: 0.02   # hang for `timeout` ms (default 30000), then 504
  dropRate: 0.01      # close the connection without an answer
```

### auth

```yaml
auth: { type: bearer, tokens: [dev-token] }        # empty tokens: any bearer token
auth: { type: apiKey, header: X-API-Key, query: api_key, keys: [k1] }   # empty keys: any key
auth: { type: basic, users: { ada: lovelace }, realm: Staff }          # empty users: any
auth:
  type: jwt
  secret: dev-secret      # HS256/384/512 signatures are checked when set; without it only the shape is
  issuer: https://auth.example.com
  audience: my-api
  claims: { role: admin } # a list value means every item must be in the claim
  scopes: [orders:read]   # from scope, scp or scopes
  allowExpired: false
auth: { type: none }      # make a route public when the server has auth
```

Missing or bad credentials get 401 with a `WWW-Authenticate` challenge, and so does a JWT that is malformed, expired, badly signed, or for another issuer or audience. Valid credentials without the required claims or scopes get 403 (`forbidden` / `insufficient_scope`). After auth, `.auth` holds the claims, username, token or key for templates.

### validate

```yaml
validate:
  body: schemas/order.json          # a file in the data folder, or an inline schema
  query:
    type: object
    properties: { page: { type: integer, minimum: 1 }, tags: { type: array } }
  headers:
    type: object
    required: [x-tenant]            # header names in lowercase
  status: 422                       # for schema failures (default 422)
```

Schemas are JSON Schema 2020-12, with `format` checked (`email`, `date-time`, `uuid`, …). Query values are converted to the `integer`, `number`, `boolean` or `array` type their property declares before checking; form fields likewise for the body. Results:

- Malformed JSON body: 400 `invalid_json`.
- No body when a body schema is set: 400 `body_required`.
- An XML, text or binary body when a body schema is set: 415.
- Schema failures: `status` (422) `validation_failed`, with one detail per problem: `{location: body|query|headers, field: "/items/0/qty", message}`.

### rateLimit

```yaml
rateLimit: { limit: 10, window: 1m, by: ip }   # by: ip (default), global, or header:X-API-Key
```

A fixed window per client. Every response carries `X-RateLimit-Limit`, `X-RateLimit-Remaining` and `X-RateLimit-Reset`; over the limit, 429 `rate_limited` with `Retry-After` in seconds. A route with its own `rateLimit` counts separately from the server's.

## Error bodies

mockpit writes its own errors (404 for no match, auth, validation, rate limits, chaos, missing files, template errors) in the format set by `server.errors`:

- `simple` (default): `{"error": "validation_failed", "message": "The request is invalid", "details": [...]}`.
- `problem`: [RFC 9457](https://www.rfc-editor.org/rfc/rfc9457) `application/problem+json`: `type`, `title`, `status`, `detail`, `instance`, `code`, and `errors` for details.
- `custom`: your template, given `.status`, `.code`, `.message`, `.details`, `.method`, `.path` and `.request` (the template data above):

```yaml
errors:
  format: custom
  contentType: application/vnd.api+json
  template: '{"errors": [{"status": "{{ .status }}", "code": "{{ .code }}", "detail": "{{ .message }}"}]}'
```

## resources

```yaml
resources:
  - name: orders
    path: /orders
    seed: [{ id: 1, item: Book, qty: 2 }]   # or seedFile: orders.json (in the data folder)
    idField: id          # default id
    idType: int          # int or uuid; default: int unless the seed has text ids
    envelope: false      # true: lists answer {data, meta: {total, page, limit, pages}}
    auth: { type: bearer }   # any control works here too
```

| Request | Does | Answers |
| :-- | :-- | :-- |
| `GET /orders` | list | 200, `X-Total-Count` |
| `POST /orders` | create (JSON object or form); assigns the id when missing | 201 + `Location`; 409 if the id exists |
| `GET /orders/:id` | get | 200 or 404 |
| `PUT /orders/:id` | replace (the id stays) | 200 or 404 |
| `PATCH /orders/:id` | JSON merge patch (`null` deletes a field) | 200 or 404 |
| `DELETE /orders/:id` | delete | 204 or 404 |

Other methods get 405 with `Allow`.

List queries:

- `?qty=2`: field equals (dot paths reach nested fields; a list field matches when it contains the value; repeat the parameter for "one of").
- `?item_like=bo` (contains, any case), `?qty_ne=2`, `?qty_gte=2`, `_gt`, `_lte`, `_lt`.
- `?q=book`: any field contains the text.
- `?_sort=qty,-item` (`-` for descending) or `?_sort=qty&_order=desc`.
- `?_page=2&_limit=20` (`_per_page` also works): adds a `Link` header with first/prev/next/last.

Data lives in memory. It is kept across reloads while the resource's definition and seed are unchanged, and reset by a restart, by the console's **Reset data** button, or by `POST /__console/api/resources/reset[?name=orders]` with the console token in `X-Mockpit-Token` (fix the token with `run --token` for scripts).

Routes are matched before resources, so a route can override one resource endpoint (`GET /orders/stats` before the resource, for example).

## Proxy

```yaml
server:
  proxy:
    target: https://staging.example.com   # the request path is appended as is
    headers: { Authorization: Bearer staging-token }
    timeout: 10000                         # ms to wait for response headers (default 30000)
```

Requests that match no route or resource are forwarded with their method, path (base path included), query, headers and body. mockpit's CORS headers replace the target's. An unreachable target answers 502 `bad_gateway`.

To turn a real API's answers into routes, use [`mockpit record`](commands.md#mockpit-record---target-url).
