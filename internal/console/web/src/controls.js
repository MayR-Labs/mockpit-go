// Visual editors for every control mockpit has, so nobody writes JSON by
// hand: conditions, auth, rate limits, chaos, delays, validation, cookies,
// headers, files and the server-wide settings.
import { useState } from 'preact/hooks'
import { html, cx, Icon, bytes, isEmpty } from './lib.js'
import { Field, Input, NumberInput, Select, Segmented, Toggle, Combo, Chips, KeyValue, Rate, useRows } from './ui.js'
import { Code, JsonValue } from './editor.js'
import { MATCH_SOURCES, OPERATORS, REQUEST_HEADERS, RESPONSE_HEADERS, CONTENT_TYPES, DURATIONS, STATUS, RULE_PRESETS } from './hints.js'

export const METHODS = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS', '*']
const kindOf = (op) => (OPERATORS.find((o) => o[0] === op) || [])[2] || 'text'
const statusOptions = (from = 100, to = 599) => STATUS.filter(([c]) => c >= from && c <= to).map(([c, t]) => [c, String(c), t])

// ---------- conditions (route match, response when) ----------

function specRows(src, key, spec) {
  if (spec === null) return [{ src, key, op: 'missing' }]
  if (Array.isArray(spec)) return [{ src, key, op: 'oneOf', val: spec.map(String) }]
  if (spec && typeof spec === 'object') {
    return Object.entries(spec).map(([op, arg]) => (op === 'exists' ? { src, key, op: arg ? 'exists' : 'missing' }
      : op === 'oneOf' ? { src, key, op, val: (arg || []).map(String) } : { src, key, op, val: arg === undefined ? '' : String(arg) }))
  }
  return [{ src, key, op: 'equals', val: String(spec) }]
}

export function matchToRows(m) {
  const rows = []
  for (const [src] of MATCH_SOURCES) {
    if (src === 'text') { if (m && m.text !== undefined) rows.push(...specRows('text', '', m.text)); continue }
    for (const [k, spec] of Object.entries((m && m[src]) || {})) rows.push(...specRows(src, k, spec))
  }
  return rows
}

function opValue(r) {
  if (r.op === 'exists') return ['exists', true]
  if (r.op === 'missing') return ['exists', false]
  if (r.op === 'oneOf') return ['oneOf', r.val || []]
  if (kindOf(r.op) === 'number' && r.val !== '' && !isNaN(Number(r.val))) return [r.op, Number(r.val)]
  return [r.op, r.val ?? '']
}

export function rowsToMatch(rows) {
  const groups = new Map()
  for (const r of rows) {
    const key = r.src === 'text' ? '' : String(r.key || '').trim()
    if (r.src !== 'text' && !key) continue
    const id = r.src + '\u0000' + key
    if (!groups.has(id)) groups.set(id, { src: r.src, key, rows: [] })
    groups.get(id).rows.push(r)
  }
  const out = {}
  for (const g of groups.values()) {
    const r = g.rows[0]
    const spec = g.rows.length > 1 ? Object.fromEntries(g.rows.map(opValue))
      : r.op === 'equals' ? (r.val ?? '') : r.op === 'oneOf' ? (r.val || []) : Object.fromEntries([opValue(r)])
    if (g.src === 'text') out.text = spec
    else (out[g.src] ||= {})[g.key] = spec
  }
  return Object.keys(out).length ? out : undefined
}

export function describeMatch(m) {
  const n = matchToRows(m).length
  return n ? `${n} condition${n > 1 ? 's' : ''}` : 'No conditions yet'
}

export function ConditionsEditor({ value, onChange, params = [], empty }) {
  const [rows, update] = useRows(value, matchToRows, rowsToMatch, onChange)
  const set = (i, patch) => update(rows.map((r, j) => (j === i ? { ...r, ...patch } : r)))
  const keyOptions = (src) => (src === 'params' ? params : src === 'headers' ? REQUEST_HEADERS : [])
  const setOp = (i, r, op) => {
    const list = kindOf(op) === 'list'
    const val = list ? (Array.isArray(r.val) ? r.val : r.val ? [r.val] : []) : Array.isArray(r.val) ? r.val.join(',') : r.val
    set(i, { op, val })
  }
  const add = () => update([...rows, { src: params.length ? 'params' : 'query', key: params[0] || '', op: 'equals', val: '' }])
  return html`<div class="conditions">
    ${!rows.length && empty && html`<p class="hint-text">${empty}</p>`}
    ${rows.map((r, i) => {
      const kind = kindOf(r.op)
      return html`<div class="cond-row">
        <span class="cond-word">${i ? 'and' : 'when'}</span>
        <${Select} value=${r.src} options=${MATCH_SOURCES} onChange=${(src) => set(i, { src, key: src === 'params' ? params[0] || '' : r.key })} />
        ${r.src === 'text' ? html`<span class="cond-fill">the request body</span>`
          : html`<${Combo} value=${r.key} onInput=${(key) => set(i, { key })} options=${keyOptions(r.src)} mono
              placeholder=${{ params: 'id', query: 'page', headers: 'Authorization', cookies: 'session', body: 'user.email', form: 'name' }[r.src]} />`}
        <${Select} value=${r.op} options=${OPERATORS.map(([k, l]) => [k, l])} onChange=${(op) => setOp(i, r, op)} />
        ${kind === 'none' ? html`<span class="cond-fill"></span>`
          : kind === 'list' ? html`<${Chips} value=${r.val} onChange=${(val) => set(i, { val })} placeholder="type a value, press Enter" />`
          : html`<${Input} value=${r.val} onInput=${(val) => set(i, { val })} mono type=${kind === 'number' ? 'number' : 'text'} placeholder=${kind === 'number' ? '0' : r.op === 'regex' ? '^admin' : 'value'} />`}
        <button type="button" class="icon-btn" aria-label="Remove condition" onClick=${() => update(rows.filter((_, j) => j !== i))}><${Icon} name="trash" size=${16} /></button>
      </div>`
    })}
    <button type="button" class="add-btn" onClick=${add}><${Icon} name="plus" size=${16} />Add condition</button>
  </div>`
}

// ---------- auth ----------

export const AUTH_TYPES = [['bearer', 'Bearer token'], ['apiKey', 'API key'], ['basic', 'Username & password'], ['jwt', 'JWT']]

export function describeAuth(a) {
  if (!a) return ''
  if (a.type === 'none') return 'Public: no credentials needed'
  const any = (list, what) => (list && list.length ? `${list.length} ${what}${list.length > 1 ? 's' : ''}` : `any ${what}`)
  switch (a.type) {
    case 'bearer': return `Bearer token · ${any(a.tokens, 'token')}`
    case 'apiKey': return `API key in ${a.header || 'X-API-Key'}${a.query ? ' or ?' + a.query : ''} · ${any(a.keys, 'key')}`
    case 'basic': return `Username & password · ${any(Object.keys(a.users || {}), 'user')}`
    case 'jwt': return `JWT${a.secret ? ', signature checked' : ''}${a.scopes?.length ? ' · scopes ' + a.scopes.join(', ') : ''}`
  }
  return a.type
}

export function AuthEditor({ value, onChange, allowPublic }) {
  const a = value || {}
  const set = (k, v) => onChange({ ...a, [k]: isEmpty(v) ? undefined : v })
  const types = allowPublic ? [['none', 'Public'], ...AUTH_TYPES] : AUTH_TYPES
  return html`<div class="stack">
    <${Segmented} value=${a.type} options=${types} onChange=${(type) => onChange({ type })} />
    ${a.type === 'none' && html`<p class="hint-text">This route skips the server's authentication.</p>`}
    ${a.type === 'bearer' && html`<${Field} label="Accepted tokens" help="Clients send Authorization: Bearer <token>. Leave empty to accept any token.">
      <${Chips} value=${a.tokens} onChange=${(v) => set('tokens', v)} placeholder="dev-token" suggestions=${['dev-token', 'admin-token']} /><//>`}
    ${a.type === 'apiKey' && html`<div class="row">
        <${Field} label="Header"><${Combo} value=${a.header} onInput=${(v) => set('header', v)} options=${['X-API-Key', 'Api-Key', 'X-Auth-Token']} placeholder="X-API-Key" mono /><//>
        <${Field} label="Or query parameter" hint="optional"><${Combo} value=${a.query} onInput=${(v) => set('query', v)} options=${['api_key', 'key', 'token']} placeholder="api_key" mono /><//>
      </div>
      <${Field} label="Accepted keys" help="Leave empty to accept any key."><${Chips} value=${a.keys} onChange=${(v) => set('keys', v)} placeholder="key-123" /><//>`}
    ${a.type === 'basic' && html`<${Field} label="Users" help="Leave empty to accept any username and password.">
        <${KeyValue} value=${a.users} onChange=${(v) => set('users', v)} keyPlaceholder="username" valuePlaceholder="password" addLabel="Add user" /><//>
      <div class="row"><${Field} label="Realm" hint="optional"><${Input} value=${a.realm} onInput=${(v) => set('realm', v)} placeholder="mockpit" /><//></div>`}
    ${a.type === 'jwt' && html`<div class="row">
        <${Field} label="Secret" hint="HS256/384/512" help="Leave empty to read tokens without checking their signature.">
          <${Input} value=${a.secret} onInput=${(v) => set('secret', v)} placeholder="dev-secret" mono /><//>
        <${Field} label="Issuer" hint="optional"><${Input} value=${a.issuer} onInput=${(v) => set('issuer', v)} placeholder="https://auth.example.com" mono /><//>
        <${Field} label="Audience" hint="optional"><${Input} value=${a.audience} onInput=${(v) => set('audience', v)} placeholder="my-api" mono /><//>
      </div>
      <${Field} label="Required scopes" help="Read from the scope, scp or scopes claim; a missing scope gets 403."><${Chips} value=${a.scopes} onChange=${(v) => set('scopes', v)} placeholder="orders:read" /><//>
      <${Field} label="Required claims" help="Each claim must have this value, or the request gets 403.">
        <${KeyValue} value=${a.claims} onChange=${(v) => set('claims', v)} keyPlaceholder="role" valuePlaceholder="admin" keySuggestions=${['role', 'sub', 'tenant', 'email_verified']} addLabel="Add claim" /><//>
      <${Toggle} checked=${a.allowExpired} onChange=${(v) => set('allowExpired', v)} label="Accept expired tokens" />`}
  </div>`
}

// ---------- rate limit ----------

export const describeRate = (r) => (r ? `${r.limit || '?'} requests per ${r.window || '1m'}, ${r.by === 'global' ? 'shared by everyone' : r.by?.startsWith('header:') ? 'per ' + r.by.slice(7) : 'per client IP'}` : '')

export function RateLimitEditor({ value, onChange }) {
  const r = value || {}
  const set = (k, v) => onChange({ ...r, [k]: v === '' ? undefined : v })
  const by = r.by === 'global' ? 'global' : r.by?.startsWith('header:') ? 'header' : 'ip'
  return html`<div class="stack">
    <div class="row">
      <${Field} label="Allow"><${NumberInput} value=${r.limit} onChange=${(v) => set('limit', v)} min="1" placeholder="10" suffix="requests" /><//>
      <${Field} label="Every"><${Combo} value=${r.window} onInput=${(v) => set('window', v)} options=${DURATIONS} placeholder="1m" mono /><//>
    </div>
    <${Field} label="Counted"><${Segmented} value=${by} options=${[['ip', 'Per client IP'], ['global', 'For everyone'], ['header', 'Per header value']]}
      onChange=${(v) => set('by', v === 'ip' ? undefined : v === 'global' ? 'global' : 'header:X-API-Key')} /><//>
    ${by === 'header' && html`<div class="row"><${Field} label="Header"><${Combo} value=${r.by.slice(7)} onInput=${(v) => set('by', 'header:' + v)} options=${REQUEST_HEADERS} mono /><//></div>`}
    <p class="hint-text">Requests over the limit get 429 Too Many Requests.</p>
  </div>`
}

// ---------- chaos ----------

export function describeChaos(c) {
  if (!c) return ''
  if (c.force) return { error: `Always fails with ${c.status || 500}`, timeout: 'Always times out', drop: 'Always drops the connection' }[c.force]
  const parts = []
  if (c.errorRate) parts.push(`${Math.round(c.errorRate * 100)}% errors`)
  if (c.timeoutRate) parts.push(`${Math.round(c.timeoutRate * 100)}% timeouts`)
  if (c.dropRate) parts.push(`${Math.round(c.dropRate * 100)}% drops`)
  return parts.join(' · ') || 'Nothing fails yet: raise a rate'
}

export function ChaosEditor({ value, onChange }) {
  const c = value || {}
  const set = (k, v) => onChange({ ...c, [k]: v === '' ? undefined : v })
  const mode = c.force ? 'force' : 'random'
  return html`<div class="stack">
    <${Segmented} value=${mode} options=${[['random', 'Fail sometimes'], ['force', 'Always fail']]}
      onChange=${(m) => onChange(m === 'force' ? { force: 'error', status: c.status } : { errorRate: 0.1, status: c.status })} />
    ${mode === 'random' ? html`
      <div class="rate-grid">
        <${Rate} value=${c.errorRate} onChange=${(v) => set('errorRate', v)} label="Server errors" help=${`Answers ${c.status || 500} instead.`} />
        <${Rate} value=${c.timeoutRate} onChange=${(v) => set('timeoutRate', v)} label="Timeouts" help=${`Waits ${((c.timeout || 30000) / 1000)} s, then 504.`} />
        <${Rate} value=${c.dropRate} onChange=${(v) => set('dropRate', v)} label="Dropped connections" help="Closes the connection without answering." />
      </div>`
      : html`<${Field} label="Every request"><${Segmented} value=${c.force} options=${[['error', 'Gets an error'], ['timeout', 'Times out'], ['drop', 'Is dropped']]} onChange=${(v) => set('force', v)} /><//>`}
    <div class="row">
      <${Field} label="Error status"><${Combo} value=${c.status} onInput=${(v) => set('status', v ? Number(v) || v : undefined)} options=${statusOptions(500)} placeholder="500" mono /><//>
      <${Field} label="Timeout after"><${NumberInput} value=${c.timeout} onChange=${(v) => set('timeout', v)} placeholder="30000" suffix="ms" /><//>
    </div>
  </div>`
}

// ---------- delay ----------

export const describeDelay = (d, j) => (d || j ? `Waits ${d || 0}${j ? '–' + ((d || 0) + j) : ''} ms` : '')

export function DelayEditor({ delay, jitter, onChange }) {
  const presets = [[100, '100 ms'], [300, '300 ms'], [1000, '1 s'], [3000, '3 s']]
  return html`<div class="stack">
    <div class="presets">${presets.map(([ms, label]) => html`<button type="button" class=${cx('chip-btn', delay === ms && 'on')} onClick=${() => onChange(ms, jitter)}>${label}</button>`)}</div>
    <div class="row">
      <${Field} label="Wait"><${NumberInput} value=${delay} onChange=${(v) => onChange(v, jitter)} min="0" placeholder="0" suffix="ms" /><//>
      <${Field} label="Plus up to" hint="random"><${NumberInput} value=${jitter} onChange=${(v) => onChange(delay, v)} min="0" placeholder="0" suffix="ms" /><//>
    </div>
  </div>`
}

// ---------- files in the data folder ----------

export function FilePicker({ value, onChange, ctx, filter = () => true, placeholder = 'report.csv' }) {
  const [drag, setDrag] = useState(false)
  const [busy, setBusy] = useState(false)
  const files = ctx.data.files.filter((f) => filter(f.path))
  const upload = async (file) => {
    if (!file) return
    const dir = value && value.includes('/') && !value.includes('{{') ? value.slice(0, value.lastIndexOf('/') + 1) : ''
    const path = dir + file.name
    const exists = ctx.data.files.some((f) => f.path === path)
    if (exists && !confirm(`Replace ${path} in ${ctx.data.dir}/?`)) return
    setBusy(true)
    const r = await ctx.upload(path, file, exists)
    setBusy(false)
    if (r) onChange(r.path)
  }
  return html`<div class=${cx('file-picker', drag && 'drag')}
      onDragOver=${(e) => { e.preventDefault(); setDrag(true) }} onDragLeave=${() => setDrag(false)}
      onDrop=${(e) => { e.preventDefault(); setDrag(false); upload(e.dataTransfer.files[0]) }}>
    <div class="file-row">
      <${Combo} value=${value} onInput=${onChange} options=${files.map((f) => [f.path, f.path, bytes(f.size)])} placeholder=${placeholder} mono />
      <label class=${cx('button', 'ghost', busy && 'busy')}><${Icon} name="upload" size=${16} />${busy ? 'Uploading…' : 'Upload'}
        <input type="file" hidden onChange=${(e) => { upload(e.target.files[0]); e.target.value = '' }} /></label>
    </div>
    <p class="field-help">${drag ? html`<strong>Drop it to upload into ${ctx.data.dir}/</strong>` : html`A file in <code>${ctx.data.dir}/</code>. Pick one, upload one, or drop it here.`}</p>
  </div>`
}

// ---------- validation ----------

const FIELD_TYPES = [['string', 'Text'], ['integer', 'Whole number'], ['number', 'Number'], ['boolean', 'true / false'],
  ['email', 'Email'], ['uuid', 'UUID'], ['date-time', 'Date & time'], ['date', 'Date'], ['object', 'Object'], ['array', 'List']]
const FORMATS = ['email', 'uuid', 'date-time', 'date']

function schemaToFields(s) {
  if (!s || typeof s !== 'object' || Array.isArray(s)) return null
  if (Object.keys(s).some((k) => !['type', 'required', 'properties'].includes(k)) || (s.type && s.type !== 'object')) return null
  const req = s.required || []
  const rows = []
  for (const [name, p] of Object.entries(s.properties || {})) {
    if (!p || typeof p !== 'object' || Object.keys(p).some((k) => !['type', 'format'].includes(k))) return null
    if (p.format && !FORMATS.includes(p.format)) return null
    rows.push({ name, type: p.format || p.type || 'string', required: req.includes(name) })
  }
  for (const name of req) if (!rows.some((r) => r.name === name)) rows.push({ name, type: 'string', required: true })
  return rows
}

function fieldsToSchema(rows) {
  const props = {}
  const required = []
  for (const r of rows) {
    const name = r.name.trim()
    if (!name) continue
    props[name] = FORMATS.includes(r.type) ? { type: 'string', format: r.type } : { type: r.type }
    if (r.required) required.push(name)
  }
  if (!Object.keys(props).length) return undefined
  return { type: 'object', ...(required.length ? { required } : {}), properties: props }
}

function FieldsBuilder({ value, onChange, names = [], simpleTypes }) {
  const [rows, update] = useRows(value, (v) => schemaToFields(v) || [], fieldsToSchema, onChange)
  const set = (i, patch) => update(rows.map((r, j) => (j === i ? { ...r, ...patch } : r)))
  const types = simpleTypes ? FIELD_TYPES.filter(([t]) => ['string', 'integer', 'number', 'boolean', 'uuid', 'email', 'date'].includes(t)) : FIELD_TYPES
  return html`<div class="fields-builder">
    ${rows.map((r, i) => html`<div class="field-row">
      <${Combo} value=${r.name} onInput=${(name) => set(i, { name })} options=${names} placeholder="name" mono />
      <${Select} value=${r.type} options=${types} onChange=${(type) => set(i, { type })} />
      <${Toggle} checked=${r.required} onChange=${(required) => set(i, { required })} label="Required" />
      <button type="button" class="icon-btn" aria-label="Remove field" onClick=${() => update(rows.filter((_, j) => j !== i))}><${Icon} name="trash" size=${16} /></button>
    </div>`)}
    <button type="button" class="add-btn" onClick=${() => update([...rows, { name: '', type: 'string', required: true }])}><${Icon} name="plus" size=${16} />Add field</button>
  </div>`
}

function SchemaInput({ label, value, onChange, ctx, names, simpleTypes, setValid }) {
  const initial = value === undefined ? 'off' : typeof value === 'string' ? 'file' : schemaToFields(value) ? 'fields' : 'schema'
  const [mode, setMode] = useState(initial)
  const change = (m) => {
    setMode(m)
    if (m === 'off') onChange(undefined)
    else if (m === 'file' && typeof value !== 'string') onChange('')
    else if (m === 'fields' && (typeof value !== 'object' || !schemaToFields(value))) onChange(undefined)
    else if (m === 'schema' && typeof value !== 'object') onChange({ type: 'object', required: [], properties: {} })
  }
  return html`<div class="schema-input">
    <div class="schema-head"><strong>${label}</strong>
      <${Segmented} size="small" value=${mode} options=${[['off', 'Off'], ['fields', 'Fields'], ['schema', 'JSON Schema'], ['file', 'File']]} onChange=${change} /></div>
    ${mode === 'fields' && html`<${FieldsBuilder} value=${value} onChange=${onChange} names=${names} simpleTypes=${simpleTypes} />`}
    ${mode === 'schema' && html`<${JsonValue} value=${value} onChange=${onChange} onValid=${setValid} minLines=${6} label="JSON SCHEMA" />`}
    ${mode === 'file' && html`<${FilePicker} value=${value} onChange=${onChange} ctx=${ctx} filter=${(p) => p.endsWith('.json')} placeholder="schemas/order.json" />`}
  </div>`
}

export function describeValidate(v) {
  if (!v) return ''
  const parts = ['body', 'query', 'headers'].filter((k) => v[k] !== undefined).map((k) => 'the ' + k)
  const n = Object.keys(v.rules || {}).length
  if (n) parts.unshift(`${n} field rule${n > 1 ? 's' : ''}`)
  return parts.length ? `Checks ${parts.join(', ')}; failures get ${v.status || 422}` : 'Nothing checked yet'
}

// rulesAsText shows list and object rule forms as one pipe string
function rulesAsText(rules) {
  if (!rules) return undefined
  const out = {}
  for (const [k, r] of Object.entries(rules)) {
    if (typeof r === 'string') out[k] = r
    else if (Array.isArray(r)) out[k] = r.join('|')
    else if (r && typeof r === 'object') {
      const parts = []
      if (r.type) parts.push(r.type)
      for (const [name, a] of Object.entries(r)) {
        if (name === 'type' || name === 'rules' || a === false || a == null) continue
        parts.push(a === true ? name : `${name}:${Array.isArray(a) ? a.join(',') : a}`)
      }
      if (r.rules) parts.push(Array.isArray(r.rules) ? r.rules.join('|') : r.rules)
      out[k] = parts.join('|')
    }
  }
  return out
}

export function ValidateEditor({ value, onChange, ctx, setValid }) {
  const v = value || {}
  const set = (k, x) => onChange({ ...v, [k]: x === '' && k === 'status' ? undefined : x })
  return html`<div class="stack">
    <div class="schema-input">
      <div class="schema-head"><strong>Field rules</strong><span class="muted">Laravel style, checked on the query and body together</span></div>
      <${KeyValue} value=${rulesAsText(v.rules)} onChange=${(x) => set('rules', x)} keyPlaceholder="field, e.g. name or items.*.qty"
        valuePlaceholder="required|string|min:3|max:60" valueSuggestions=${() => RULE_PRESETS} addLabel="Add field rule" />
      <details class="muted"><summary>Custom messages</summary>
        <${KeyValue} value=${v.messages} onChange=${(x) => set('messages', x)} keyPlaceholder="name.required, or min" valuePlaceholder="We need your :attribute" monoValue=${false} addLabel="Add message" />
      </details>
    </div>
    <${SchemaInput} label="Body" value=${v.body} onChange=${(x) => set('body', x)} ctx=${ctx} setValid=${setValid} />
    <${SchemaInput} label="Query parameters" value=${v.query} onChange=${(x) => set('query', x)} ctx=${ctx} simpleTypes setValid=${setValid} />
    <${SchemaInput} label="Headers" value=${v.headers} onChange=${(x) => set('headers', x)} ctx=${ctx} names=${REQUEST_HEADERS} simpleTypes setValid=${setValid} />
    <div class="row"><${Field} label="Status for invalid requests"><${Combo} value=${v.status} onInput=${(x) => set('status', x ? Number(x) || x : undefined)} options=${statusOptions(400, 499)} placeholder="422" mono /><//></div>
  </div>`
}

// ---------- response headers and cookies ----------

export function HeadersEditor({ value, onChange }) {
  return html`<${KeyValue} value=${value} onChange=${onChange} keyPlaceholder="Header" valuePlaceholder="Value (templates work)"
    keySuggestions=${Object.keys(RESPONSE_HEADERS)} valueSuggestions=${(k) => RESPONSE_HEADERS[Object.keys(RESPONSE_HEADERS).find((h) => h.toLowerCase() === k.toLowerCase())] || []}
    addLabel="Add header" />`
}

export function CookiesEditor({ value, onChange }) {
  const list = value || []
  const set = (i, k, v) => onChange(list.map((c, j) => (j === i ? { ...c, [k]: isEmpty(v) ? undefined : v } : c)))
  return html`<div class="stack">
    ${list.map((c, i) => html`<div class="sub-card">
      <div class="row">
        <${Field} label="Name"><${Input} value=${c.name} onInput=${(v) => set(i, 'name', v)} placeholder="session" mono /><//>
        <${Field} label="Value"><${Input} value=${c.value} onInput=${(v) => set(i, 'value', v)} placeholder="{{ uuid }}" mono /><//>
        <${Field} label="Path"><${Input} value=${c.path} onInput=${(v) => set(i, 'path', v)} placeholder="/" mono /><//>
        <${Field} label="Expires after"><${NumberInput} value=${c.maxAge} onChange=${(v) => set(i, 'maxAge', v)} placeholder="session" suffix="s" /><//>
        <${Field} label="SameSite"><${Select} value=${c.sameSite || ''} options=${[['', 'Default'], ['lax', 'Lax'], ['strict', 'Strict'], ['none', 'None']]} onChange=${(v) => set(i, 'sameSite', v)} /><//>
      </div>
      <div class="inline">
        <${Toggle} checked=${c.httpOnly} onChange=${(v) => set(i, 'httpOnly', v)} label="HttpOnly" />
        <${Toggle} checked=${c.secure} onChange=${(v) => set(i, 'secure', v)} label="Secure" />
        <span class="spacer"></span>
        <button type="button" class="link-btn danger" onClick=${() => onChange(list.filter((_, j) => j !== i))}><${Icon} name="trash" size=${15} />Remove</button>
      </div>
    </div>`)}
    <button type="button" class="add-btn" onClick=${() => onChange([...list, { name: '', value: '', httpOnly: true }])}><${Icon} name="plus" size=${16} />Add cookie</button>
  </div>`
}

// ---------- webhooks ----------

export function WebhooksEditor({ value, onChange, context }) {
  const list = value || []
  const put = (i, wh) => onChange(list.map((w, j) => (j === i ? wh : w)))
  const set = (i, k, v) => put(i, { ...list[i], [k]: isEmpty(v) ? undefined : v })
  return html`<div class="stack">
    <p class="muted">Requests mockpit sends after answering, e.g. a payment provider's callback. Every field can use templates over the request, like <code>{{ .body.callbackUrl }}</code>.</p>
    ${list.map((w, i) => {
      const mode = w.body !== undefined && w.json === undefined ? 'text' : 'json'
      const switchMode = (m) => put(i, { ...w, json: m === 'json' ? (w.json ?? { event: 'created', id: '{{ .params.id }}' }) : undefined, body: m === 'text' ? (w.body ?? '') : undefined })
      return html`<div class="sub-card">
        <div class="row">
          <${Field} label="URL" wide><${Input} value=${w.url} onInput=${(v) => set(i, 'url', v)} placeholder="https://example.com/hooks/orders" mono /><//>
          <${Field} label="Method"><${Select} value=${w.method || 'POST'} options=${['POST', 'PUT', 'PATCH', 'GET', 'DELETE']} onChange=${(v) => set(i, 'method', v === 'POST' ? undefined : v)} /><//>
          <${Field} label="Send after"><${NumberInput} value=${w.delay} onChange=${(v) => set(i, 'delay', v)} min="0" placeholder="0" suffix="ms" /><//>
        </div>
        <${Field} label="Headers"><${KeyValue} value=${w.headers} onChange=${(v) => set(i, 'headers', v)} keyPlaceholder="Header" valuePlaceholder="Value (templates work)"
          keySuggestions=${['Authorization', 'X-Signature', 'X-Event', 'Content-Type']} addLabel="Add header" /><//>
        <div class="schema-head"><strong>Body</strong><${Segmented} size="small" value=${mode} options=${[['json', 'JSON'], ['text', 'Text']]} onChange=${switchMode} /></div>
        ${mode === 'json'
          ? html`<${JsonValue} value=${w.json} onChange=${(v) => set(i, 'json', v)} minLines=${4} context=${context} />`
          : html`<${Code} value=${w.body || ''} onChange=${(v) => set(i, 'body', v)} lang="text" minLines=${3} context=${context} />`}
        <div class="inline"><span class="spacer"></span>
          <button type="button" class="link-btn danger" onClick=${() => onChange(list.filter((_, j) => j !== i).length ? list.filter((_, j) => j !== i) : undefined)}><${Icon} name="trash" size=${15} />Remove</button></div>
      </div>`
    })}
    <button type="button" class="add-btn" onClick=${() => onChange([...list, { url: '', json: { event: 'created', id: '{{ uuid }}' } }])}><${Icon} name="plus" size=${16} />Add webhook</button>
  </div>`
}

// ---------- server-wide ----------

export function CorsEditor({ value, onChange }) {
  const c = value || {}
  const set = (k, v) => onChange({ ...c, [k]: isEmpty(v) ? undefined : v })
  return html`<div class="stack">
    <${Field} label="Allowed origins" help="Leave empty to allow any origin."><${Chips} value=${c.origins} onChange=${(v) => set('origins', v)}
      suggestions=${['*', 'http://localhost:3000', 'http://localhost:5173', 'http://localhost:8080', 'http://localhost:4200']} placeholder="http://localhost:3000" /><//>
    <div class="row">
      <${Field} label="Methods" help="Empty: the usual ones."><${Chips} value=${c.methods} onChange=${(v) => set('methods', v)} suggestions=${METHODS.slice(0, -1)} placeholder="GET" /><//>
      <${Field} label="Request headers" help="Empty: whatever the browser asks for."><${Chips} value=${c.headers} onChange=${(v) => set('headers', v)} suggestions=${REQUEST_HEADERS} placeholder="Authorization" /><//>
    </div>
    <div class="row">
      <${Field} label="Exposed headers"><${Chips} value=${c.exposeHeaders} onChange=${(v) => set('exposeHeaders', v)} suggestions=${Object.keys(RESPONSE_HEADERS)} placeholder="X-Total-Count" /><//>
      <${Field} label="Preflight cache"><${NumberInput} value=${c.maxAge} onChange=${(v) => set('maxAge', v)} placeholder="600" suffix="s" /><//>
    </div>
    <${Toggle} checked=${c.credentials} onChange=${(v) => set('credentials', v)} label="Allow credentials" help="cookies and Authorization from the browser" />
  </div>`
}

const ERROR_PREVIEW = {
  simple: '{"error": "not_found", "message": "No mock matches GET /api/nope"}',
  problem: '{"type": "about:blank", "title": "Not Found", "status": 404, "detail": "No mock matches GET /api/nope", "instance": "/api/nope", "code": "not_found"}',
}

export function ErrorsEditor({ value, onChange, context }) {
  const e = value || {}
  const set = (k, v) => onChange({ ...e, [k]: isEmpty(v) ? undefined : v })
  const format = e.format || 'simple'
  return html`<div class="stack">
    <${Segmented} value=${format} options=${[['simple', 'Simple'], ['problem', 'Problem details (RFC 9457)'], ['custom', 'Custom']]} onChange=${(v) => set('format', v === 'simple' ? undefined : v)} />
    ${format !== 'custom' ? html`<pre class="preview">${ERROR_PREVIEW[format]}</pre>` : html`
      <${Field} label="Template" help="Gets .status, .code, .message, .details, .method and .path.">
        <${Code} value=${e.template} onChange=${(v) => set('template', v)} lang=${(e.contentType || 'json').includes('xml') ? 'xml' : 'json'} minLines=${4} context=${context}
          placeholder=${'{"errors": [{"status": "{{ .status }}", "detail": "{{ .message }}"}]}'} /><//>
      <div class="row"><${Field} label="Content-Type"><${Combo} value=${e.contentType} onInput=${(v) => set('contentType', v)} options=${CONTENT_TYPES} placeholder="application/json" mono /><//></div>`}
  </div>`
}

export function ProxyEditor({ value, onChange }) {
  const p = value || {}
  const set = (k, v) => onChange({ ...p, [k]: isEmpty(v) ? undefined : v })
  return html`<div class="stack">
    <div class="row">
      <${Field} label="Real API" class="grow"><${Input} value=${p.target} onInput=${(v) => set('target', v)} placeholder="https://api.example.com" mono /><//>
      <${Field} label="Timeout"><${NumberInput} value=${p.timeout} onChange=${(v) => set('timeout', v)} placeholder="30000" suffix="ms" /><//>
    </div>
    <${Field} label="Extra headers sent to it"><${KeyValue} value=${p.headers} onChange=${(v) => set('headers', v)} keySuggestions=${['Authorization', 'X-API-Key']} addLabel="Add header" /><//>
  </div>`
}
