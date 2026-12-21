// The field rules editor: one block per field, one row per rule, and a
// value input made for each rule's arguments (numbers, other fields, lists
// of values, date formats, patterns, resources, file types…). The rule list
// and argument kinds come from the server's catalog.
import { useState, useRef, useEffect, useMemo } from 'preact/hooks'
import { html, cx, Icon, same } from './lib.js'
import { Combo, Chips, Select, Toggle, Popover, Input, KeyValue } from './ui.js'
import { useCatalog } from './catalog.js'

// ---------- reading and writing the config's forms ----------

const ORDER = { bail: 0, sometimes: 0, nullable: 0, required: 1, present: 1, filled: 1 }
let seq = 0
const uid = () => ++seq

function parseRule(s) {
  const i = s.indexOf(':')
  if (i < 0) return { id: uid(), name: s.trim(), args: [] }
  const name = s.slice(0, i).trim()
  const arg = s.slice(i + 1)
  return { id: uid(), name, args: name === 'regex' || name === 'not_regex' ? [arg] : arg.split(',').map((a) => a.trim()) }
}

// parseValue reads a rule string ("a|b:1,2"), a list, or an object such as
// {type: string, required: true, min: 3}, like the server does
export function parseValue(v) {
  if (typeof v === 'string') return v.split('|').map((x) => x.trim()).filter(Boolean).map(parseRule)
  if (Array.isArray(v)) return v.flatMap((x) => (typeof x === 'string' ? (x.trim() ? [parseRule(x.trim())] : []) : x && typeof x === 'object' ? parseValue(x) : []))
  if (v && typeof v === 'object') {
    const out = []
    if (typeof v.type === 'string') out.push(parseRule(v.type))
    const keys = Object.keys(v).filter((k) => k !== 'type' && k !== 'rules')
      .sort((a, b) => (ORDER[a] ?? 2) - (ORDER[b] ?? 2) || (a < b ? -1 : a > b ? 1 : 0))
    for (const k of keys) {
      const x = v[k]
      if (k === 'any_of') out.push({ id: uid(), name: k, args: [], alts: (Array.isArray(x) ? x : []).map((a) => parseValue(a)) })
      else if (x === true) out.push({ id: uid(), name: k, args: [] })
      else if (Array.isArray(x)) out.push({ id: uid(), name: k, args: x.map(String) })
      else if (x !== false && x != null) out.push({ id: uid(), name: k, args: [String(x)] })
    }
    if (v.rules) out.push(...parseValue(v.rules))
    return out
  }
  return []
}

const ruleText = (r) => (r.args.length ? r.name + ':' + r.args.join(',') : r.name)

// serialize writes "a|b:1" when it can, and a list when a rule needs it
// (any_of, or a | inside a pattern)
export function serialize(rules) {
  const list = rules.filter((r) => r.name)
  if (!list.some((r) => r.name === 'any_of' || r.args.some((a) => a.includes('|')))) return list.map(ruleText).join('|')
  return list.map((r) => (r.name === 'any_of' ? { any_of: (r.alts || []).map(serialize).filter((a) => a.length) } : ruleText(r)))
}

const strip = (rules) => rules.filter((r) => r.name).map((r) => ({ n: r.name, a: r.args, alts: r.alts?.map(strip) }))

function toRows({ rules, messages }) {
  const msgs = { ...(messages || {}) }
  const rows = Object.entries(rules || {}).map(([field, raw]) => {
    const list = parseValue(raw).map((r) => {
      const key = field + '.' + r.name
      if (key in msgs) { r.message = msgs[key]; delete msgs[key] }
      return r
    })
    return { id: uid(), field, rules: list, raw, key: JSON.stringify(strip(list)) }
  })
  return { rows, general: msgs, order: Object.keys(messages || {}) }
}

function fromRows({ rows, general, order = [] }) {
  const rules = {}
  const found = { ...general }
  for (const row of rows) {
    const field = row.field.trim()
    const named = row.rules.filter((r) => r.name)
    if (!field || !named.length) continue
    // a field whose rules didn't change keeps the form it was written in
    rules[field] = row.raw !== undefined && JSON.stringify(strip(named)) === row.key ? row.raw : serialize(named)
    for (const r of named) if (r.message) found[field + '.' + r.name] = r.message
  }
  // keep the order messages were written in; new ones go last
  const messages = {}
  for (const k of [...order, ...Object.keys(found)]) if (k in found && !(k in messages)) messages[k] = found[k]
  return { rules: Object.keys(rules).length ? rules : undefined, messages: Object.keys(messages).length ? messages : undefined }
}

// ---------- arguments ----------

const LIST_KINDS = ['fields', 'values', 'formats', 'flags', 'mimetypes', 'extensions', 'dimensions', 'rulesets']

// argsToValues spreads a rule's arguments over its params: a list param
// takes the rest
function argsToValues(info, args) {
  const ps = info?.params || []
  return ps.map((p, i) => (LIST_KINDS.includes(p.kind) ? args.slice(i).filter((a) => a !== '') : args[i] ?? ''))
}

function valuesToArgs(info, values) {
  const out = []
  ;(info?.params || []).forEach((p, i) => {
    const v = values[i]
    if (LIST_KINDS.includes(p.kind)) out.push(...(v || []))
    else out.push(v == null ? '' : String(v))
  })
  while (out.length && out[out.length - 1] === '') out.pop()
  return out
}

// unit says what size rules measure, from the field's other rules
const TEXT_RULES = ['string', 'email', 'url', 'active_url', 'uuid', 'ulid', 'alpha', 'alpha_num', 'alpha_dash', 'ascii', 'lowercase', 'uppercase',
  'regex', 'not_regex', 'starts_with', 'ends_with', 'doesnt_start_with', 'doesnt_end_with', 'ip', 'ipv4', 'ipv6', 'mac_address', 'hex_color', 'json', 'timezone']
function unitOf(rules) {
  const names = rules.map((r) => r.name)
  const has = (list) => names.some((n) => list.includes(n))
  if (has(['file', 'image', 'mimes', 'mimetypes', 'extensions', 'dimensions'])) return 'KB'
  if (has(['numeric', 'integer', 'decimal'])) return '='
  if (has(['array', 'list', 'distinct', 'contains', 'doesnt_contain'])) return 'items'
  if (has(TEXT_RULES)) return 'characters'
  return null // unknown: the hint explains
}
const SIZE_RULES = ['min', 'max', 'between', 'size']

const DATE_FORMATS = ['Y-m-d', 'Y-m-d H:i:s', 'Y-m-d\\TH:i:sP', 'd/m/Y', 'm/d/Y', 'd.m.Y', 'H:i', 'H:i:s', 'j F Y', 'M j, Y', 'c', 'U']

// phpDate shows what a date format looks like, for the suggestions
function phpDate(fmt, d = new Date()) {
  const p = (n, w = 2) => String(n).padStart(w, '0')
  const months = ['January', 'February', 'March', 'April', 'May', 'June', 'July', 'August', 'September', 'October', 'November', 'December']
  const days = ['Sunday', 'Monday', 'Tuesday', 'Wednesday', 'Thursday', 'Friday', 'Saturday']
  const off = -d.getTimezoneOffset()
  const tz = (off >= 0 ? '+' : '-') + p(Math.floor(Math.abs(off) / 60)) + ':' + p(Math.abs(off) % 60)
  const map = {
    d: p(d.getDate()), j: d.getDate(), D: days[d.getDay()].slice(0, 3), l: days[d.getDay()], m: p(d.getMonth() + 1), n: d.getMonth() + 1,
    F: months[d.getMonth()], M: months[d.getMonth()].slice(0, 3), Y: d.getFullYear(), y: p(d.getFullYear() % 100), H: p(d.getHours()), G: d.getHours(),
    h: p(d.getHours() % 12 || 12), g: d.getHours() % 12 || 12, i: p(d.getMinutes()), s: p(d.getSeconds()), a: d.getHours() < 12 ? 'am' : 'pm',
    A: d.getHours() < 12 ? 'AM' : 'PM', P: tz, O: tz.replace(':', ''), U: Math.floor(d / 1000), v: p(d.getMilliseconds(), 3), u: p(d.getMilliseconds() * 1000, 6),
  }
  map.c = `${map.Y}-${map.m}-${map.d}T${map.H}:${map.i}:${map.s}${tz}`
  let out = ''
  for (let i = 0; i < fmt.length; i++) {
    if (fmt[i] === '\\') { out += fmt[++i] ?? ''; continue }
    out += map[fmt[i]] ?? fmt[i]
  }
  return out
}

// jsRegex reads /pattern/flags (or a bare pattern) for a live check
function jsRegex(s) {
  const m = /^(.)(.*)\1([a-z]*)$/s.exec(s)
  const delimited = m && !/[A-Za-z0-9\\\s]/.test(m[1])
  return new RegExp(delimited ? m[2] : s, delimited ? m[3].replace(/[^ims]/g, '') : '')
}

const MIME_TYPES = ['image/*', 'image/png', 'image/jpeg', 'image/webp', 'image/gif', 'image/svg+xml', 'application/pdf', 'text/csv', 'text/plain',
  'application/json', 'application/zip', 'audio/*', 'audio/mpeg', 'video/*', 'video/mp4']
const EXTENSIONS = ['jpg', 'jpeg', 'png', 'gif', 'webp', 'svg', 'pdf', 'csv', 'txt', 'json', 'xml', 'doc', 'docx', 'xls', 'xlsx', 'ppt', 'pptx', 'zip', 'mp3', 'mp4']
const DIMENSION_LABELS = { width: 'Width', height: 'Height', min_width: 'Min width', max_width: 'Max width', min_height: 'Min height', max_height: 'Max height', ratio: 'Ratio', min_ratio: 'Min ratio', max_ratio: 'Max ratio' }

function PatternInput({ value, onChange, placeholder }) {
  const [sample, setSample] = useState('')
  let err = ''
  let re = null
  if (value) { try { re = jsRegex(value) } catch (e) { err = e.message.replace(/^Invalid regular expression: /, '') } }
  const hit = re && sample !== '' ? re.test(sample) : null
  return html`<div class="pattern">
    <${Input} value=${value} onInput=${onChange} placeholder=${placeholder} mono />
    ${err ? html`<p class="field-error"><${Icon} name="alert" size=${14} />${err}</p>`
      : value && html`<div class="pattern-try">
        <input class="mono" value=${sample} placeholder="Try a value" spellcheck="false" onInput=${(e) => setSample(e.target.value)} />
        ${hit !== null && html`<span class=${cx('pattern-hit', hit ? 'ok' : 'no')}><${Icon} name=${hit ? 'check' : 'x'} size=${14} />${hit ? 'matches' : 'no match'}</span>`}
      </div>`}
  </div>`
}

function DimensionsInput({ value, onChange, keys }) {
  const vals = Object.fromEntries((value || []).map((a) => a.split('=')))
  const set = (k, v) => {
    const next = { ...vals, [k]: v }
    onChange(keys.filter((x) => next[x] !== undefined && next[x] !== '').map((x) => `${x}=${next[x]}`))
  }
  return html`<div class="dims">
    ${keys.map((k) => html`<label class="dim"><span>${DIMENSION_LABELS[k] || k}</span>
      <div class="affix"><input class="mono" value=${vals[k] ?? ''} placeholder=${k.includes('ratio') ? '3/2' : '—'} inputmode=${k.includes('ratio') ? 'text' : 'numeric'}
        onInput=${(e) => set(k, e.target.value.trim())} />${!k.includes('ratio') && html`<span>px</span>`}</div></label>`)}
  </div>`
}

function Flags({ value, onChange, options, labels = {} }) {
  const on = value || []
  return html`<div class="flags" role="group">${options.map((o) => html`<button type="button" class=${cx('chip-btn', on.includes(o) && 'on')} aria-pressed=${on.includes(o)} title=${labels[o]}
    onClick=${() => onChange(on.includes(o) ? on.filter((x) => x !== o) : [...on, o])}>${on.includes(o) && html`<${Icon} name="check" size=${13} />`}${o}</button>`)}</div>`
}

function ParamInput({ p, value, onChange, env, rule, siblings }) {
  const fields = env.fields.filter((f) => f && f !== env.field)
  const unit = SIZE_RULES.includes(rule) ? unitOf(siblings) : null
  switch (p.kind) {
    case 'number':
    case 'integer':
      return html`<div class="affix"><input type="number" inputmode=${p.kind === 'integer' ? 'numeric' : 'decimal'} step=${p.kind === 'integer' ? 1 : 'any'}
        value=${value} placeholder=${p.optional ? 'optional' : '0'} onInput=${(e) => onChange(e.target.value)} />${unit && unit !== '=' && html`<span>${unit}</span>`}</div>`
    case 'choice':
      if (p.options.length === 1) return html`<${Toggle} checked=${value === p.options[0]} onChange=${(on) => onChange(on ? p.options[0] : '')} label=${p.options[0]} />`
      return html`<${Select} value=${value} onChange=${onChange} options=${[['', p.optional ? 'Any' : 'Choose…'], ...p.options.map((o) => [o, p.labels?.[o] ? `${o} · ${p.labels[o]}` : o])]} />`
    case 'flags':
      return html`<${Flags} value=${value} onChange=${onChange} options=${p.options} labels=${p.labels} />`
    case 'field':
      return html`<${Combo} value=${value} onInput=${onChange} options=${fields} placeholder=${p.optional ? 'default' : 'field'} mono />`
    case 'fields':
      return html`<${Chips} value=${value} onChange=${onChange} suggestions=${fields} placeholder="field, field…" />`
    case 'values':
      return html`<${Chips} value=${value} onChange=${onChange} suggestions=${p.options || []} placeholder=${p.optional ? 'any (optional)' : 'value, value…'} />`
    case 'date':
      return html`<${Combo} value=${value} onInput=${onChange} options=${[...(p.options || []).map((o) => [o, 'keyword']), ...fields.map((f) => [f, 'field'])]} placeholder="2025-12-31 or today" mono />`
    case 'formats':
      return html`<${Chips} value=${value} onChange=${onChange} suggestions=${DATE_FORMATS.map((f) => [f, f, phpDate(f)])} placeholder="Y-m-d" />`
    case 'pattern':
      return html`<${PatternInput} value=${value} onChange=${onChange} placeholder="/^[A-Z]{3}$/i" />`
    case 'resource':
      return env.resources.length
        ? html`<${Select} value=${value} onChange=${onChange} options=${[['', 'Choose a resource…'], ...env.resources.map((r) => r.name)]} />`
        : html`<${Input} value=${value} onInput=${onChange} placeholder="resource name" mono />`
    case 'column':
      return html`<${Combo} value=${value} onInput=${onChange} options=${env.columns} placeholder=${p.optional ? 'default' : 'field'} mono />`
    case 'dimensions':
      return html`<${DimensionsInput} value=${value} onChange=${onChange} keys=${p.options} />`
    case 'mimetypes':
      return html`<${Chips} value=${value} onChange=${onChange} suggestions=${MIME_TYPES} placeholder="image/*" />`
    case 'extensions':
      return html`<${Chips} value=${value} onChange=${onChange} suggestions=${EXTENSIONS} placeholder="jpg, png…" />`
    default:
      return (p.options || []).length
        ? html`<${Combo} value=${value} onInput=${onChange} options=${p.options} placeholder=${p.optional ? 'optional' : ''} mono />`
        : html`<${Input} value=${value} onInput=${onChange} placeholder=${p.optional ? 'optional' : ''} mono />`
  }
}

// ---------- the rule picker ----------

function RulePicker({ value, onChange, catalog, used, autoOpen }) {
  const btn = useRef(null)
  const [open, setOpen] = useState(!!autoOpen)
  const [q, setQ] = useState('')
  const [hi, setHi] = useState(0)
  const list = useRef(null)
  const info = catalog.ruleByName[value]
  const needle = q.trim().toLowerCase().replace(/\s+/g, '_')
  const words = q.trim().toLowerCase()
  const matches = catalog.rules.filter((r) => !needle || r.name.includes(needle) || r.summary.toLowerCase().includes(words) || r.group.toLowerCase().includes(words))
  const groups = catalog.ruleGroups.map((g) => [g, matches.filter((r) => r.group === g)]).filter(([, rs]) => rs.length)
  const flat = groups.flatMap(([, rs]) => rs)
  // with no search, start on the current rule so the list opens where it is
  useEffect(() => setHi(needle ? 0 : Math.max(0, flat.findIndex((r) => r.name === value))), [q, open])
  const centre = useRef(false)
  useEffect(() => { centre.current = open }, [open])
  useEffect(() => {
    // a frame later: the popover renders its list once it has been placed.
    // On opening the current rule is centred; arrow keys then scroll as needed
    const f = requestAnimationFrame(() => {
      const el = list.current?.querySelector('.pick-item.hi')
      if (!el) return
      el.scrollIntoView({ block: centre.current ? 'center' : 'nearest' })
      centre.current = false
    })
    return () => cancelAnimationFrame(f)
  }, [hi, open])
  const pick = (r) => { onChange(r.name); setOpen(false); setQ(''); requestAnimationFrame(() => btn.current?.focus()) }
  const key = (e) => {
    if (e.key === 'ArrowDown') { e.preventDefault(); setHi(Math.min(hi + 1, flat.length - 1)) }
    else if (e.key === 'ArrowUp') { e.preventDefault(); setHi(Math.max(hi - 1, 0)) }
    else if (e.key === 'Enter' && flat[hi]) { e.preventDefault(); pick(flat[hi]) }
  }
  return html`<div class="rule-pick">
    <button type="button" ref=${btn} class=${cx('pick-btn', !value && 'unset')} aria-haspopup="listbox" aria-expanded=${open} onClick=${() => setOpen(!open)}
      title=${info?.summary}>
      ${value ? html`<span class="pick-name mono">${value}</span>` : html`<span class="faint">Choose a rule</span>`}
      <${Icon} name="down" size=${15} />
    </button>
    ${open && html`<${Popover} anchor=${btn} width=${440} onClose=${() => { setOpen(false); setQ('') }} class="rule-pop">
      <div class="pick-search"><${Icon} name="search" size=${15} />
        <input autofocus value=${q} onInput=${(e) => setQ(e.target.value)} onKeyDown=${key} placeholder="Search rules: email, min, date, file…" aria-label="Search rules" /></div>
      <div class="pick-list" ref=${list} role="listbox">
        ${!flat.length && html`<p class="muted pick-none">No rule matches “${q}”.</p>`}
        ${groups.map(([g, rs]) => html`<div class="pick-group"><h5>${g}</h5>
          ${rs.map((r) => {
            const i = flat.indexOf(r)
            return html`<button type="button" role="option" aria-selected=${r.name === value} class=${cx('pick-item', i === hi && 'hi', r.name === value && 'on', used.includes(r.name) && r.name !== value && 'used')}
              onMouseMove=${() => i !== hi && setHi(i)} onClick=${() => pick(r)}>
              <span class="mono">${r.name}</span><small>${r.summary}</small>
              ${used.includes(r.name) && r.name !== value && html`<em>in use</em>`}
            </button>`
          })}</div>`)}
      </div>
    <//>`}
  </div>`
}

// ---------- rows ----------

function RuleRow({ rule, onChange, onRemove, catalog, env, siblings, nested }) {
  const info = catalog.ruleByName[rule.name]
  const params = info?.params || []
  const values = argsToValues(info, rule.args)
  const [msgOpen, setMsgOpen] = useState(!!rule.message)
  const setValue = (i, v) => { const next = [...values]; next[i] = v; onChange({ ...rule, args: valuesToArgs(info, next) }) }
  const setName = (name) => {
    onChange({ ...rule, name, args: [], alts: name === 'any_of' ? (rule.alts?.length ? rule.alts : [[], []]) : undefined, fresh: false })
  }
  const single = params.length === 1
  const unknown = rule.name && !info
  const unitKnown = SIZE_RULES.includes(rule.name) && unitOf(siblings) !== null
  const hint = single && !SIZE_RULES.includes(rule.name) ? params[0].hint : ''
  const defaultMsg = info?.message?.replace(/:attribute/g, (env.field || 'field').replace(/_/g, ' ').replace(/\.\*\./g, ' ').replace(/\.\*$/, ''))
  return html`<div class=${cx('rule-row', !params.length && 'bare', params[0]?.kind === 'rulesets' && 'has-alts')}>
    <${RulePicker} value=${rule.name} onChange=${setName} catalog=${catalog} used=${siblings.map((r) => r.name)} autoOpen=${rule.fresh} />
    <div class="rule-value">
      ${unknown && html`<p class="field-error"><${Icon} name="alert" size=${14} />Unknown rule</p>`}
      ${params[0]?.kind === 'rulesets'
        ? html`<${Alternatives} alts=${rule.alts || []} onChange=${(alts) => onChange({ ...rule, alts })} catalog=${catalog} env=${env} />`
        : params.length > 0 && html`<div class=${cx('params', single ? 'one' : 'many')}>
          ${params.map((p, i) => html`<div class="param">
            ${!single && html`<span class="param-label">${p.name}${p.optional && html`<small> optional</small>`}</span>`}
            <${ParamInput} p=${p} value=${values[i]} onChange=${(v) => setValue(i, v)} env=${{ ...env, columns: columnsFor(env, values[0]) }} rule=${rule.name} siblings=${siblings} />
          </div>`)}
        </div>`}
      ${hint && html`<p class="field-help">${single && params[0].optional ? 'Optional: ' : ''}${hint}</p>`}
      ${SIZE_RULES.includes(rule.name) && !unitKnown && html`<p class="field-help">Counts characters for text, the value for numbers, items for lists and kilobytes for files. Add <code>string</code>, <code>integer</code>, <code>array</code> or <code>file</code> to say which.</p>`}
      ${!single && !SIZE_RULES.includes(rule.name) && params.length > 1 && params.some((p) => p.hint) && html`<p class="field-help">${params.filter((p) => p.hint).map((p) => p.hint).join(' · ')}</p>`}
      ${params.some((p) => p.kind === 'flags' && p.labels) && values.some((v, i) => params[i].kind === 'flags' && v?.length) && html`<p class="field-help">${params.flatMap((p, i) => (p.kind === 'flags' ? (values[i] || []).map((o) => `${o}: ${p.labels?.[o] || o}`) : [])).join(' · ')}</p>`}
      ${info && !params.length && html`<p class="field-help rule-summary" title=${info.summary}>${info.summary}</p>`}
      ${!nested && msgOpen && html`<div class="rule-msg"><${Icon} name="message" size=${14} />
        <input value=${rule.message || ''} placeholder=${defaultMsg || 'Error message'} onInput=${(e) => onChange({ ...rule, message: e.target.value || undefined })} aria-label="Error message" /></div>`}
    </div>
    <div class="rule-actions">
      ${!nested && html`<button type="button" class=${cx('icon-btn', (msgOpen || rule.message) && 'on')} title=${rule.message ? 'Custom error message' : 'Write the error message'} aria-label="Error message"
        onClick=${() => { if (msgOpen) onChange({ ...rule, message: undefined }); setMsgOpen(!msgOpen) }}><${Icon} name="message" size=${16} /></button>`}
      <button type="button" class="icon-btn" aria-label="Remove rule" title="Remove rule" onClick=${onRemove}><${Icon} name="trash" size=${16} /></button>
    </div>
  </div>`
}

function columnsFor(env, resourceName) {
  const r = env.resources.find((x) => x.name === resourceName)
  return r ? r.columns : []
}

function RuleList({ rules, onChange, catalog, env, nested, addLabel = 'Add rule' }) {
  const set = (i, r) => onChange(rules.map((x, j) => (j === i ? r : x)))
  return html`<div class="rule-list">
    ${rules.map((r, i) => html`<${RuleRow} key=${r.id} rule=${r} onChange=${(x) => set(i, x)} onRemove=${() => onChange(rules.filter((_, j) => j !== i))}
      catalog=${catalog} env=${env} siblings=${rules} nested=${nested} />`)}
    <button type="button" class="link-btn add-rule" onClick=${() => onChange([...rules, { id: uid(), name: '', args: [], fresh: true }])}><${Icon} name="plus" size=${15} />${addLabel}</button>
  </div>`
}

function Alternatives({ alts, onChange, catalog, env }) {
  const objs = alts.map((a) => (Array.isArray(a) ? a : []))
  return html`<div class="alts">
    ${objs.map((rules, i) => html`<div class="alt">
      <div class="alt-head"><span class="eyebrow">${i ? 'or' : 'either'}</span>
        <button type="button" class="icon-btn small" aria-label="Remove alternative" onClick=${() => onChange(objs.filter((_, j) => j !== i))}><${Icon} name="x" size=${14} /></button></div>
      <${RuleList} rules=${rules} onChange=${(rs) => onChange(objs.map((x, j) => (j === i ? rs : x)))} catalog=${catalog} env=${env} nested addLabel="Add rule to this alternative" />
    </div>`)}
    <button type="button" class="link-btn" onClick=${() => onChange([...objs, []])}><${Icon} name="plus" size=${15} />Add alternative</button>
  </div>`
}

const COMMON_FIELDS = ['name', 'email', 'password', 'password_confirmation', 'phone', 'age', 'title', 'status', 'type', 'quantity', 'price', 'tags', 'tags.*', 'items.*.id', 'items.*.qty', 'date', 'avatar', 'terms']

// FieldRules edits validate.rules and validate.messages together
export function FieldRules({ rules, messages, onChange, ctx, params = [] }) {
  const [catalog, err] = useCatalog()
  const [state, setState] = useState(() => toRows({ rules, messages }))
  const last = useRef({ rules, messages })
  useEffect(() => {
    if (!same({ rules, messages }, last.current)) { last.current = { rules, messages }; setState(toRows({ rules, messages })) }
  }, [rules, messages])
  const update = (next) => {
    setState(next)
    const out = fromRows(next)
    last.current = out
    onChange(out)
  }
  const resources = useMemo(() => (ctx?.docs || []).flatMap((d) => d.doc.resources || []).map((r) => {
    const cols = new Set([r.idField || 'id'])
    for (const it of Array.isArray(r.seed) ? r.seed : []) for (const k of Object.keys(it || {})) cols.add(k)
    return { name: r.name, columns: [...cols] }
  }), [ctx?.docs])
  const fieldNames = state.rows.map((r) => r.field.trim()).filter(Boolean)
  const setRow = (i, row) => update({ ...state, rows: state.rows.map((r, j) => (j === i ? row : r)) })

  if (err) return html`<p class="field-error"><${Icon} name="alert" size=${14} />Couldn't load the rule list: ${err}</p>`
  if (!catalog) return html`<p class="muted">Loading rules…</p>`
  const general = Object.entries(state.general)
  return html`<div class="field-rules">
    ${state.rows.length > 0 && html`<div class="fr-head" aria-hidden="true"><span>Field</span><div><span>Rule</span><span>Value</span></div></div>`}
    ${state.rows.map((row, i) => {
      const env = { field: row.field.trim(), fields: [...new Set([...fieldNames, ...params])], resources }
      return html`<div class="fr-field" key=${row.id}>
        <div class="fr-name" ref=${(el) => { if (el && row.fresh && !el.dataset.focused) { el.dataset.focused = '1'; el.querySelector('input')?.focus() } }}>
          <${Combo} value=${row.field} onInput=${(field) => setRow(i, { ...row, field })} placeholder="field name" mono
            options=${[...params.map((p) => [p, 'path parameter']), ...COMMON_FIELDS.filter((f) => !fieldNames.includes(f)).map((f) => [f, f.includes('*') ? 'each item' : ''])]} />
          <button type="button" class="link-btn danger fr-remove" onClick=${() => update({ ...state, rows: state.rows.filter((_, j) => j !== i) })}><${Icon} name="trash" size=${14} />Remove field</button>
        </div>
        <${RuleList} rules=${row.rules} onChange=${(rs) => setRow(i, { ...row, rules: rs })} catalog=${catalog} env=${env} />
      </div>`
    })}
    <div class="fr-foot">
      <button type="button" class="add-btn" onClick=${() => update({ ...state, rows: [...state.rows, { id: uid(), field: '', rules: [{ id: uid(), name: 'required', args: [] }], fresh: true }] })}>
        <${Icon} name="plus" size=${16} />Add field</button>
      <span class="field-help">Fields are names in the query or the body. Use dots for nested fields (<code>user.email</code>) and <code>*</code> for every item of a list (<code>items.*.qty</code>).</span>
    </div>
    <details class="fr-general" open=${general.length > 0}>
      <summary>Messages for a rule on every field</summary>
      <p class="field-help">The per-rule message button above writes a message for one field. These apply to the rule wherever it fails. <code>:attribute</code> is replaced by the field's name.</p>
      <${KeyValue} value=${state.general} onChange=${(g) => update({ ...state, general: g || {} })} keyPlaceholder="rule, e.g. required"
        keySuggestions=${catalog.rules.map((r) => r.name)} valuePlaceholder="We need your :attribute." monoValue=${false} addLabel="Add message" />
    </details>
  </div>`
}
