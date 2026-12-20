// Suggestions offered by the console's inputs and editors.

export const STATUS = [
  [200, 'OK'], [201, 'Created'], [202, 'Accepted'], [204, 'No Content'],
  [301, 'Moved Permanently'], [302, 'Found'], [304, 'Not Modified'], [307, 'Temporary Redirect'], [308, 'Permanent Redirect'],
  [400, 'Bad Request'], [401, 'Unauthorized'], [403, 'Forbidden'], [404, 'Not Found'], [405, 'Method Not Allowed'],
  [409, 'Conflict'], [410, 'Gone'], [415, 'Unsupported Media Type'], [422, 'Unprocessable Content'], [429, 'Too Many Requests'],
  [500, 'Internal Server Error'], [501, 'Not Implemented'], [502, 'Bad Gateway'], [503, 'Service Unavailable'], [504, 'Gateway Timeout'],
]
export const statusText = (code) => (STATUS.find(([c]) => c === Number(code)) || [])[1] || ''

export const CONTENT_TYPES = [
  'application/json', 'application/problem+json', 'text/plain; charset=utf-8', 'text/html; charset=utf-8',
  'application/xml', 'text/csv', 'application/pdf', 'image/png', 'image/jpeg', 'image/svg+xml',
  'application/octet-stream', 'application/x-ndjson', 'text/event-stream',
]

// Response headers worth suggesting, with typical values
export const RESPONSE_HEADERS = {
  'Cache-Control': ['no-store', 'no-cache', 'max-age=60', 'public, max-age=3600'],
  'Content-Type': CONTENT_TYPES,
  'Content-Disposition': ['attachment; filename="report.csv"', 'inline'],
  ETag: ['"{{ uuid }}"', '"v1"'],
  'Last-Modified': ['{{ now "http" }}'],
  Location: ['{{ .path }}/{{ uuid }}'],
  Link: ['<{{ .path }}?page=2>; rel="next"'],
  'Retry-After': ['30', '120'],
  'X-Request-Id': ['{{ uuid }}', '{{ index .headers "x-request-id" }}'],
  'X-Total-Count': ['100'],
  'X-RateLimit-Limit': ['100'],
  'X-RateLimit-Remaining': ['99'],
  Vary: ['Accept', 'Origin', 'Authorization'],
  'Access-Control-Allow-Origin': ['*'],
  'WWW-Authenticate': ['Bearer realm="api"'],
  'Content-Language': ['en'],
}

// Request headers, for conditions and validation
export const REQUEST_HEADERS = [
  'Accept', 'Accept-Language', 'Authorization', 'Content-Type', 'Cookie', 'If-None-Match', 'Origin',
  'Prefer', 'User-Agent', 'X-Api-Key', 'X-Request-Id', 'X-Forwarded-For', 'X-Tenant-Id',
]

export const DURATIONS = ['1s', '10s', '30s', '1m', '5m', '15m', '1h', '24h']

// Template helpers: name, arguments, what it gives
export const TEMPLATE_FUNCS = [
  ['uuid', '', 'a random UUID v4'],
  ['name', '', 'a full name'], ['firstName', '', 'a first name'], ['lastName', '', 'a last name'], ['username', '', 'a username'],
  ['email', '', 'an email address'], ['phone', '', 'a phone number'], ['company', '', 'a company name'],
  ['city', '', 'a city'], ['country', '', 'a country'], ['street', '', 'a street address'], ['url', '', 'a URL'], ['ip', '', 'an IP address'],
  ['word', '', 'a word'], ['sentence', '', 'a sentence'], ['paragraph', '', 'a paragraph'], ['lorem', 'n', 'n lorem ipsum words'],
  ['number', '[min] max', 'a random whole number'], ['float', 'min max [decimals]', 'a random decimal'], ['bool', '', 'true or false'],
  ['fake', '"kind"', 'any generator by name'],
  ['now', '[layout]', 'the time now: "iso", "unix", "http" or a Go layout'],
  ['date', '[offset] [layout]', 'a date relative to now: "-7d", "+2h"'],
  ['pastDate', '[layout]', 'a date in the last year'], ['timestamp', '', 'Unix seconds'],
  ['pick', 'a b c', 'one of the values at random'], ['list', 'a b', 'a list'], ['repeat', 'n', '0..n-1, to range over'],
  ['json', 'v', 'v as JSON text'], ['get', 'v "a.b"', 'the value at a path, or nothing'], ['default', 'def v', 'v, or def when empty'],
  ['index', '.headers "x-name"', 'a map value by key'],
  ['int', 'v', 'v as a number'], ['string', 'v', 'v as text'], ['upper', 's', 'UPPERCASE'], ['lower', 's', 'lowercase'], ['trim', 's', 'without outer spaces'],
  ['replace', 'old new s', 'replace text'], ['split', 'sep s', 'split into a list'], ['join', 'sep list', 'join a list'],
  ['contains', 'sub s', 'whether s contains sub'], ['base64', 's', 'base64 of s'],
  ['add', 'a b', 'a + b'], ['sub', 'a b', 'a − b'], ['mul', 'a b', 'a × b'], ['div', 'a b', 'a ÷ b'], ['mod', 'a b', 'remainder'], ['seq', 'i', 'i + 1'],
  ['len', 'v', 'length'], ['eq', 'a b', 'a equals b'], ['ne', 'a b', 'a differs from b'], ['and', 'a b', 'both'], ['or', 'a b', 'either'], ['not', 'a', 'negation'],
  ['printf', '"%d" v', 'formatted text'],
]

export const TEMPLATE_KEYWORDS = [
  ['if', ' cond }}…{{ end', 'only when cond is set'], ['else', '', 'the other branch'], ['end', '', 'closes if, range, with'],
  ['range', ' $i := repeat 3 }}…{{ end', 'repeat for each item'], ['with', ' .body.user }}…{{ end', 'when set, with . set to it'],
  ['template', ' "partial" .', 'insert a partial'],
]

// Request data available to templates
export const TEMPLATE_DATA = [
  ['.params', 'path parameters: .params.id'], ['.query', 'first value of each query parameter'], ['.queryAll', 'all values of each query parameter'],
  ['.headers', 'request headers, lowercase names: index .headers "x-id"'], ['.cookies', 'request cookies'],
  ['.body', 'the JSON body, form fields or text'], ['.form', 'form fields'], ['.files', 'uploaded files'], ['.raw', 'the raw body'],
  ['.method', 'the request method'], ['.path', 'the path without the base path'], ['.ip', 'the client address'], ['.auth', 'JWT claims, username, token or key'],
]

// Where a condition looks, in the order the builder offers them
export const MATCH_SOURCES = [
  ['params', 'Path param'], ['query', 'Query param'], ['headers', 'Header'], ['cookies', 'Cookie'],
  ['body', 'Body field'], ['form', 'Form field'], ['text', 'Raw body'],
]

// Condition operators: key in the config, label, what the value is
export const OPERATORS = [
  ['equals', 'is', 'text'], ['not', 'is not', 'text'], ['contains', 'contains', 'text'], ['startsWith', 'starts with', 'text'],
  ['endsWith', 'ends with', 'text'], ['regex', 'matches regex', 'text'], ['oneOf', 'is one of', 'list'],
  ['gt', '>', 'number'], ['gte', '≥', 'number'], ['lt', '<', 'number'], ['lte', '≤', 'number'],
  ['exists', 'is present', 'none'], ['missing', 'is missing', 'none'],
]

// Kinds accepted by {{ fake "kind" }}
export const FAKE_KINDS = [
  ['name', 'full name'], ['firstName', 'first name'], ['middleName', 'middle name'], ['lastName', 'last name'], ['prefix', 'Mr, Dr…'],
  ['suffix', 'Jr, III…'], ['gender', 'gender'], ['age', '18 to 80'], ['username', 'username'], ['email', 'email address'], ['phone', 'phone number'],
  ['password', 'strong password'], ['jobTitle', 'job title'], ['hobby', 'hobby'], ['bio', 'one-line bio'], ['avatar', 'avatar image URL'], ['ssn', 'US SSN (test)'],
  ['address', 'full address'], ['street', 'street address'], ['streetName', 'street name'], ['city', 'city'], ['state', 'state'], ['stateAbbr', 'state code'],
  ['zip', 'postal code'], ['country', 'country'], ['countryCode', 'country code'], ['latitude', 'latitude'], ['longitude', 'longitude'], ['timezone', 'IANA time zone'],
  ['url', 'URL'], ['domain', 'domain name'], ['ip', 'IPv4 address'], ['ipv6', 'IPv6 address'], ['mac', 'MAC address'], ['userAgent', 'browser user agent'],
  ['slug', 'url-slug'], ['imageUrl', 'image URL'], ['emoji', 'emoji'], ['httpMethod', 'HTTP method'], ['httpStatus', 'HTTP status code'],
  ['company', 'company'], ['companySuffix', 'Inc, LLC…'], ['catchPhrase', 'business phrase'], ['buzzword', 'buzzword'], ['product', 'product name'],
  ['productCategory', 'product category'], ['price', 'price 1–1000'], ['currency', 'currency code'], ['currencyName', 'currency name'], ['sku', 'SKU'],
  ['creditCard', 'card number (test)'], ['creditCardType', 'card brand'], ['cvv', 'card CVV'], ['cardExpiry', 'card expiry'], ['iban', 'IBAN'], ['bitcoin', 'bitcoin address'],
  ['word', 'word'], ['sentence', 'sentence'], ['paragraph', 'paragraph'], ['title', 'book-style title'], ['quote', 'quote'], ['question', 'question'],
  ['color', 'color name'], ['hexColor', '#hex color'], ['language', 'language'], ['animal', 'animal'], ['uuid', 'UUID'], ['ulid', 'ULID'], ['hex', 'hex string'],
  ['number', 'number 1–1000'], ['float', 'decimal 0–1000'], ['bool', 'true or false'],
  ['date', 'YYYY-MM-DD'], ['datetime', 'RFC 3339 time'], ['pastDate', 'date in the past year'], ['futureDate', 'date in the future'], ['time', 'HH:MM:SS'],
  ['timestamp', 'Unix seconds'], ['month', 'month name'], ['weekday', 'weekday name'], ['year', 'year'],
]

// Common Laravel-style rule strings, for validate.rules
export const RULE_PRESETS = [
  'required|string|max:255', 'required|string|min:3|max:60', 'required|email', 'nullable|string', 'required|integer|min:1',
  'required|numeric|between:0,1000', 'required|boolean', 'required|uuid', 'required|date', 'required|date_format:Y-m-d',
  'required|in:draft,published', 'required|array|min:1', 'required|min:8|confirmed', 'required|url', 'sometimes|string',
  'required|regex:/^[A-Z]{3}$/', 'required|alpha_dash|lowercase', 'required_with:email|string', 'required|digits:6',
]
