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
| `console` | on, `/__console` | `enabled`, `path` (must start with `/__`), `auth` (`token` or `password`; see [Console access](#console-access)), `remote` (token mode: answer other machines too). |
| `history` | on | `enabled`, `keep` (entries, default 5000), `maxBodyBytes` (stored per body, default 64 KiB), `pruneDays` (delete entries older than this, hourly; `run --auto-prune` overrides it). |
| `docs` | public, `/__docs` | OpenAPI docs of the mock; see [API docs](#api-docs). |
| `metrics` | on | Prometheus metrics at `/__metrics`: `enabled`, `token` (scrapers send `Authorization: Bearer <token>`). |
| `tls` | none | HTTPS: `domains` (Let's Encrypt), `email`, `cacheDir` (default `.mockpit/certs`), or `cert` and `key` files. See [the deploy guide](deploy.md#https). |
| `fakeSeed` | random | Seed for fake data, so every run starts with the same values. |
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

### webhooks

A response can call other services after it is sent, for example to mimic a payment provider's callback:

```yaml
responses:
  - status: 202
    json: { id: "{{ uuid }}", status: pending }
    webhooks:
      - url: "{{ .body.callbackUrl }}"         # every field is a template over the request
        method: POST                           # default POST
        headers: { X-Signature: test-signature }
        json: { event: payment.succeeded, orderId: "{{ .body.orderId }}" }
        delay: 2000                            # ms after the response (default 0)
```

`json` sends a JSON body, `body` any text. Webhooks run in the background with a 15-second timeout; failures and 4xx/5xx answers are logged, never retried.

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
| `fake "kind"` | `{{ fake "city" }}` | any of the above by name, plus the kinds below |

`fake` kinds beyond the functions above: `middleName`, `prefix`, `suffix`, `gender`, `age`, `jobTitle`, `hobby`, `bio`, `avatar`, `password`, `ssn`, `address`, `streetName`, `state`, `stateAbbr`, `zip`, `countryCode`, `latitude`, `longitude`, `timezone`, `domain`, `ipv6`, `mac`, `userAgent`, `slug`, `httpMethod`, `httpStatus`, `imageUrl`, `emoji`, `companySuffix`, `catchPhrase`, `buzzword`, `product`, `productCategory`, `price`, `currency`, `currencyName`, `creditCard`, `creditCardType`, `cvv`, `cardExpiry`, `iban`, `bitcoin`, `sku`, `title`, `quote`, `question`, `color`, `hexColor`, `language`, `animal`, `hex`, `ulid`, `float`, `date`, `datetime`, `pastDate`, `futureDate`, `time`, `timestamp`, `month`, `weekday`, `year`. Card numbers pass the Luhn check but are test data. Set `server.fakeSeed` for repeatable values.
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
  rules:                            # Laravel-style rules, see below
    email: required|email
  status: 422                       # for schema and rule failures (default 422)
```

Schemas are JSON Schema 2020-12, with `format` checked (`email`, `date-time`, `uuid`, …). Query values are converted to the `integer`, `number`, `boolean` or `array` type their property declares before checking; form fields likewise for the body. Results:

- Malformed JSON body: 400 `invalid_json`.
- No body when a body schema is set: 400 `body_required`.
- An XML, text or binary body when a body schema is set: 415.
- Schema failures: `status` (422) `validation_failed`, with one detail per problem: `{location: body|query|headers, field: "/items/0/qty", message}`.

#### Rules

`rules` checks fields with [Laravel's validation rules](https://laravel.com/docs/validation#available-validation-rules), for people who'd rather not write JSON Schema. They run on the query string and the body merged (the body wins), like Laravel's `$request->validate()`. Each field takes a pipe string, a list (use one when a regex holds a `|`), or an object where each key is a rule:

```yaml
validate:
  rules:
    name:
      type: string                  # the type is a rule too
      required: true
      min: 12
      max: 60
    email: required|email|max:120
    age: integer|between:18,99      # "17" in a query string counts as a number
    role: { in: [admin, editor] }
    items: required|array|min:1
    items.*.sku: required|distinct  # dot paths; * is every item
    items.*.qty: required|integer|gte:1
    code: ["regex:/^[A-Z]{3}|[0-9]{4}$/"]
    password: required|min:8|confirmed   # needs password_confirmation
  messages:
    email.required: We need your email   # field.rule, or just rule
    min: ":attribute is too short (:min)"
```

Rules other than the `required…`, `present`, `filled`, `accepted…`, `declined…`, `prohibited…` and `missing…` families are skipped for fields that are missing or empty, as in Laravel; `nullable` also skips them for `null`, `sometimes` skips every rule when the field is missing, and `bail` stops at a field's first failure. `size`, `min`, `max`, `between`, `gt`… compare characters for strings, items for lists, and the value for numbers (or for strings when the field has `integer`, `numeric` or `decimal`).

| Kind | Rules |
| :-- | :-- |
| Presence | `required`, `required_if:field,value…`, `required_unless`, `required_with:a,b`, `required_with_all`, `required_without`, `required_without_all`, `required_if_accepted`, `present`, `filled`, `missing`, `missing_if`, `prohibited`, `prohibited_if`, `prohibited_unless`, `accepted`, `accepted_if`, `declined`, `declined_if`, `nullable`, `sometimes`, `bail` |
| Types | `string`, `integer` (`integer:strict`), `numeric` (`numeric:strict`), `boolean` (`boolean:strict`), `array` (`array:key1,key2` limits the keys), `list`, `json` |
| Sizes | `size`, `min`, `max`, `between`, `gt`, `gte`, `lt`, `lte` (a number or another field), `digits`, `digits_between`, `min_digits`, `max_digits`, `decimal:min,max`, `multiple_of` |
| Strings | `email`, `url` (`url:https`), `uuid`, `ulid`, `ip`, `ipv4`, `ipv6`, `mac_address`, `hex_color`, `timezone`, `alpha`, `alpha_num`, `alpha_dash`, `ascii`, `lowercase`, `uppercase`, `starts_with`, `ends_with`, `doesnt_start_with`, `doesnt_end_with`, `regex:/…/i`, `not_regex` |
| Lists and fields | `in`, `not_in`, `in_array:other.*`, `distinct` (`distinct:ignore_case`), `same`, `different`, `confirmed` |
| Dates | `date`, `date_format:Y-m-d` (PHP or Go layout), `before`, `before_or_equal`, `after`, `after_or_equal`, `date_equals` (a date, `today`, `tomorrow`, `yesterday`, `now`, or another field) |

Rules that need a real database (`exists`, `unique`) and file rules aren't supported. Failures use Laravel's English messages and the usual error body, with `location` `query` or `body`:

```json
{"error": "validation_failed", "message": "The request is invalid",
 "details": [{"location": "body", "field": "name", "message": "The name field must be at least 12 characters."}]}
```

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

To turn a real API's answers into routes, use [`mockpit record`](commands.md#mockpit-record---target-url), or `mockpit run --record`: unmatched requests still go to the target, and each answer is saved as a route in `recorded.yaml` (or the file you name), which mockpit loads with your config. The next identical request is answered by the mock, so the real API can go away.

## Console access

By default the console answers only this machine, with the per-run link `mockpit run` prints (`server.console.auth: token`). To let a team use a deployed mockpit, switch to accounts: on the console's **Access** page, or in the config:

```yaml
server:
  console:
    auth: password
```

Then the console answers any machine and asks for a username and password. While there is no account, `mockpit run` prints a setup link (it carries the run's token, so only whoever sees the terminal can create the first account); later accounts are added on the Access page or with [`mockpit users`](commands.md#mockpit-users). Passwords are stored as bcrypt hashes; sessions last 7 days, in an HttpOnly cookie. Ten failed sign-ins from one address lock it out for 15 minutes. Locked out? Set `auth` back to `token`.

## API docs

mockpit serves OpenAPI 3 documentation of the mock at `/__docs` (the page) and `/__docs/openapi.json`: every route and resource, path and query parameters, request bodies from `validate` schemas and rules, responses with their examples, and auth.

```yaml
server:
  docs:
    access: password        # public (default), team, password, off
    path: /__docs
    title: Shop API
    description: Mock of the shop backend
```

- `public`: anyone who can reach the server.
- `team`: console users (signed in, or with the console token in token mode).
- `password`: one shared password, set on the console's Access page (or with `MOCKPIT_DOCS_PASSWORD` at start). It is stored as plain text so you can see and share it. Readers get a cookie bound to the current password: change it and everyone is signed out on their next request; the page checks every 30 seconds.
- `off`: not served.

## Health and metrics

`GET /__health` answers `200 {"status": "ok", "version", "uptimeSeconds", "endpoints", "database", "readOnly"}`, or 503 when the database fails: point load balancers and uptime checks at it.

`GET /__metrics` is in Prometheus text format: `mockpit_requests_total{kind,route,status}`, `mockpit_request_duration_seconds` (histogram), `mockpit_endpoints`, `mockpit_uptime_seconds`, `mockpit_history_pruned_total`. Turn it off with `metrics.enabled: false` or protect it with `metrics.token`.
