// The Insert template dialog: every fake data kind, date helper, request
// value and bit of logic a body or header can use, in categories with a
// search, live examples, and small forms for the ones that take values.
import { useState, useEffect, useRef, useMemo } from 'preact/hooks'
import { html, cx, Icon } from './lib.js'
import { Modal, Field, Input, NumberInput, Combo, Chips, Select } from './ui.js'
import { useCatalog, preview } from './catalog.js'
import { REQUEST_HEADERS } from './hints.js'

const q = (s) => JSON.stringify(String(s ?? ''))

// field paths become .a.b, or index calls when a part isn't an identifier
function dataPath(root, path) {
  const parts = String(path || '').split('.').filter(Boolean)
  if (parts.every((p) => /^[A-Za-z_][A-Za-z0-9_]*$/.test(p))) return root + (parts.length ? '.' + parts.join('.') : '')
  return `(index ${root} ${parts.map(q).join(' ')})`
}

const TIME_FORMATS = [['iso', 'ISO 8601, 2025-12-21T09:30:00Z'], ['2006-01-02', 'date, 2025-12-21'], ['unix', 'Unix seconds'],
  ['http', 'HTTP date'], ['15:04', 'time, 09:30'], ['02 Jan 2006', 'day month year'], ['Monday, January 2', 'weekday and day']]

// helpers that aren't fake data kinds, by section
function helperItems(context) {
  const params = context?.params || []
  const partials = context?.partials || []
  return {
    popular: [
      { key: 'h:num', label: 'Whole number between', summary: 'A random number in a range', raw: true,
        params: [{ key: 'min', label: 'From', kind: 'number', def: 1 }, { key: 'max', label: 'To', kind: 'number', def: 100 }],
        build: (v) => `{{ number ${v.min ?? 1} ${v.max ?? 100} }}` },
      { key: 'h:now', label: 'Current time', summary: 'The time of the request', params: [{ key: 'fmt', label: 'Format', kind: 'combo', def: 'iso', options: TIME_FORMATS }],
        build: (v) => `{{ now ${q(v.fmt || 'iso')} }}` },
      { key: 'h:pick', label: 'One of these values', summary: 'Picks one at random', params: [{ key: 'values', label: 'Values', kind: 'list', def: ['pending', 'paid', 'shipped'] }],
        build: (v) => `{{ pick ${(v.values?.length ? v.values : ['a', 'b']).map(q).join(' ')} }}` },
    ],
    request: [
      { key: 'r:param', label: 'Path parameter', summary: params.length ? 'A part of the path: ' + params.map((p) => ':' + p).join(', ') : 'A :name part of the route path',
        params: [{ key: 'name', label: 'Parameter', kind: params.length ? 'select' : 'text', def: params[0] || 'id', options: params }],
        build: (v) => `{{ ${dataPath('.params', v.name || 'id')} }}` },
      { key: 'r:query', label: 'Query parameter', summary: 'The first value of ?name=…', params: [{ key: 'name', label: 'Parameter', kind: 'text', def: 'page' }],
        build: (v) => `{{ ${dataPath('.query', v.name || 'page')} }}` },
      { key: 'r:body', label: 'Body field', summary: 'A JSON or form field; dots reach nested fields', params: [{ key: 'name', label: 'Field', kind: 'text', def: 'name', placeholder: 'user.email' }],
        build: (v) => `{{ ${dataPath('.body', v.name || 'name')} }}` },
      { key: 'r:header', label: 'Request header', summary: 'A header the client sent', params: [{ key: 'name', label: 'Header', kind: 'combo', def: 'X-Request-Id', options: REQUEST_HEADERS }],
        build: (v) => `{{ index .headers ${q(String(v.name || 'x-request-id').toLowerCase())} }}` },
      { key: 'r:cookie', label: 'Cookie', summary: 'A cookie the client sent', params: [{ key: 'name', label: 'Cookie', kind: 'text', def: 'session' }],
        build: (v) => `{{ index .cookies ${q(v.name || 'session')} }}` },
      { key: 'r:claim', label: 'Signed-in user', summary: 'A JWT claim, or username with basic auth', params: [{ key: 'name', label: 'Claim', kind: 'combo', def: 'sub', options: ['sub', 'username', 'email', 'name', 'role', 'scope'] }],
        build: (v) => `{{ ${dataPath('.auth', v.name || 'sub')} }}` },
      { key: 'r:method', label: 'Method', summary: 'GET, POST…', snippet: '{{ .method }}' },
      { key: 'r:path', label: 'Path', summary: 'The path, without the base path', snippet: '{{ .path }}' },
      { key: 'r:ip', label: 'Client IP address', summary: 'Who sent the request', snippet: '{{ .ip }}' },
      { key: 'r:json', label: 'Whole body as JSON', summary: 'Echo the request body back', snippet: '{{ json .body }}', raw: true },
    ],
    numbers: [
      { key: 'h:num2', label: 'Whole number between', summary: 'A random number in a range', raw: true,
        params: [{ key: 'min', label: 'From', kind: 'number', def: 1 }, { key: 'max', label: 'To', kind: 'number', def: 100 }],
        build: (v) => `{{ number ${v.min ?? 1} ${v.max ?? 100} }}` },
      { key: 'h:float', label: 'Decimal between', summary: 'A random decimal in a range', raw: true,
        params: [{ key: 'min', label: 'From', kind: 'number', def: 0 }, { key: 'max', label: 'To', kind: 'number', def: 100 }, { key: 'dp', label: 'Decimals', kind: 'number', def: 2 }],
        build: (v) => `{{ float ${v.min ?? 0} ${v.max ?? 100} ${v.dp ?? 2} }}` },
      { key: 'h:pick2', label: 'One of these values', summary: 'Picks one at random', params: [{ key: 'values', label: 'Values', kind: 'list', def: ['pending', 'paid', 'shipped'] }],
        build: (v) => `{{ pick ${(v.values?.length ? v.values : ['a', 'b']).map(q).join(' ')} }}` },
      { key: 'h:lorem', label: 'Lorem ipsum', summary: 'Filler words', params: [{ key: 'n', label: 'Words', kind: 'number', def: 8 }],
        build: (v) => `{{ lorem ${v.n ?? 8} }}` },
    ],
    dates: [
      { key: 'd:now', label: 'Current time', summary: 'The time of the request', params: [{ key: 'fmt', label: 'Format', kind: 'combo', def: 'iso', options: TIME_FORMATS }],
        build: (v) => `{{ now ${q(v.fmt || 'iso')} }}` },
      { key: 'd:rel', label: 'Time relative to now', summary: 'Like a week ago or in two hours',
        params: [{ key: 'off', label: 'Offset', kind: 'combo', def: '-7d', options: [['-7d', 'a week ago'], ['-1d', 'yesterday'], ['+1d', 'tomorrow'], ['+2h', 'in two hours'], ['-30m', 'half an hour ago'], ['+30d', 'in 30 days']] },
          { key: 'fmt', label: 'Format', kind: 'combo', def: '2006-01-02', options: TIME_FORMATS }],
        build: (v) => `{{ date ${q(v.off || '-7d')} ${q(v.fmt || '2006-01-02')} }}` },
      { key: 'd:unix', label: 'Unix time now', summary: 'Seconds since 1970', snippet: '{{ timestamp }}', raw: true },
    ],
    logic: [
      { key: 'l:if', label: 'Only when a value is set', summary: 'Show text when the request has a value', block: true,
        params: [{ key: 'cond', label: 'Value', kind: 'combo', def: '.query.debug', options: ['.query.debug', '.body.name', '.params.id', '.auth'] }],
        build: (v) => `{{ if ${v.cond || '.query.debug'} }}…{{ else }}…{{ end }}` },
      { key: 'l:range', label: 'Repeat', summary: 'Repeat a block; $i counts from 0', block: true, params: [{ key: 'n', label: 'Times', kind: 'number', def: 3 }],
        build: (v) => `{{ range $i := repeat ${v.n ?? 3} }}{{ if $i }},{{ end }}…{{ end }}` },
      { key: 'l:default', label: 'Value with a fallback', summary: 'The value, or a default when it is empty',
        params: [{ key: 'value', label: 'Value', kind: 'combo', def: '.query.page', options: ['.query.page', '.query.limit', '.body.name', '.params.id'] }, { key: 'def', label: 'Fallback', kind: 'text', def: '1' }],
        build: (v) => `{{ default ${q(v.def ?? '')} ${v.value || '.query.page'} }}` },
      { key: 'l:upper', label: 'Upper or lower case', summary: 'Change the case of a value',
        params: [{ key: 'fn', label: 'Case', kind: 'select', def: 'upper', options: [['upper', 'UPPERCASE'], ['lower', 'lowercase']] }, { key: 'value', label: 'Value', kind: 'combo', def: '.body.name', options: ['.body.name', '.query.q', '.params.id'] }],
        build: (v) => `{{ ${v.fn || 'upper'} ${v.value || '.body.name'} }}` },
      ...(partials.length ? [{ key: 'l:partial', label: 'Partial', summary: 'Insert a shared snippet from Templates', block: true,
        params: [{ key: 'name', label: 'Partial', kind: 'select', def: partials[0], options: partials }], build: (v) => `{{ template ${q(v.name || partials[0])} . }}` }] : []),
    ],
  }
}

const FAKE_ICON = { Person: 'user', Address: 'pin', Internet: 'globe', 'Company & commerce': 'cart', Finance: 'card', Text: 'text', 'IDs & numbers': 'hash', 'Dates & times': 'calendar', 'Colors & more': 'sparkle' }

function buildSections(cat, context, lang) {
  const h = helperItems(context)
  const fake = (group) => (cat?.fake || []).filter((k) => k.group === group).map((k) => ({
    key: 'f:' + k.name, label: k.label, summary: k.name, snippet: k.snippet, example: k.example,
    raw: typeof k.example === 'number' || typeof k.example === 'boolean',
  }))
  const byName = Object.fromEntries((cat?.fake || []).map((k) => [k.name, k]))
  const pop = ['name', 'email', 'uuid'].filter((n) => byName[n]).map((n) => ({ key: 'p:' + n, label: byName[n].label, summary: n, snippet: byName[n].snippet, example: byName[n].example }))
  const sections = [
    { id: 'popular', label: 'Popular', icon: 'star', items: [...pop, ...h.popular, h.request[0], h.request[2]] },
    { id: 'request', label: 'From the request', icon: 'download', items: h.request },
    ...['Person', 'Address', 'Internet', 'Company & commerce', 'Finance', 'Text'].map((g) => ({ id: g, label: g === 'Company & commerce' ? 'Commerce' : g, icon: FAKE_ICON[g], items: fake(g) })),
    { id: 'numbers', label: 'Numbers & IDs', icon: 'hash', items: [...h.numbers, ...fake('IDs & numbers')] },
    { id: 'dates', label: 'Dates & times', icon: 'calendar', items: [...h.dates, ...fake('Dates & times')] },
    { id: 'more', label: 'Colors & more', icon: 'sparkle', items: fake('Colors & more') },
    { id: 'logic', label: 'Logic', icon: 'code', items: h.logic },
  ]
  // blocks (if, range, partials) make no sense inside a JSON value
  return sections.map((s) => ({ ...s, items: s.items.filter((i) => !(lang === 'json' && i.block)) })).filter((s) => s.items.length)
}

const defaults = (item) => Object.fromEntries((item.params || []).map((p) => [p.key, p.def]))
const snippetOf = (item, values) => (item.build ? item.build(values || defaults(item)) : item.snippet)
const show = (v) => (typeof v === 'string' ? v : JSON.stringify(v))

function ParamInput({ p, value, onChange, onEnter }) {
  const enter = (e) => { if (e.key === 'Enter' && !e.defaultPrevented) { e.preventDefault(); onEnter() } }
  if (p.kind === 'number') return html`<div onKeyDown=${enter}><${NumberInput} value=${value} onChange=${onChange} placeholder=${String(p.def ?? '')} /></div>`
  if (p.kind === 'select') return html`<${Select} value=${value} onChange=${onChange} options=${p.options} />`
  if (p.kind === 'combo') return html`<${Combo} value=${value} onInput=${onChange} options=${p.options} mono onEnter=${onEnter} />`
  if (p.kind === 'list') return html`<${Chips} value=${value} onChange=${onChange} placeholder="Type a value, then a comma" />`
  return html`<div onKeyDown=${enter}><${Input} value=${value} onInput=${onChange} placeholder=${p.placeholder || String(p.def ?? '')} mono /></div>`
}

// Detail shows the form, live example and Insert button for one item
function Detail({ item, onInsert }) {
  const [values, setValues] = useState(() => defaults(item))
  const [out, setOut] = useState({ text: item.example !== undefined ? show(item.example) : '', err: '' })
  const snippet = snippetOf(item, values)
  const seq = useRef(0)
  const run = () => {
    const n = ++seq.current
    preview(snippet).then((r) => n === seq.current && setOut({ text: r.output, err: '' }), (e) => n === seq.current && setOut({ text: '', err: e.message }))
  }
  useEffect(() => {
    const t = setTimeout(run, item.example !== undefined && snippet === item.snippet ? 0 : 200)
    return () => clearTimeout(t)
  }, [snippet])
  const go = () => onInsert(item, snippet)
  return html`<div class="insert-detail">
    ${item.params?.length > 0 && html`<div class="insert-params">
      ${item.params.map((p) => html`<${Field} label=${p.label}><${ParamInput} p=${p} value=${values[p.key]} onChange=${(v) => setValues({ ...values, [p.key]: v })} onEnter=${go} /><//>`)}
    </div>`}
    <div class="insert-out">
      <div><span class="eyebrow">Inserts</span><code class="insert-snippet">${snippet}</code></div>
      <div><span class="eyebrow">Example${item.block ? ' (on a sample request)' : ''}</span>
        ${out.err ? html`<span class="field-error"><${Icon} name="alert" size=${14} />${out.err}</span>`
          : html`<span class="insert-example">${out.text === '' ? html`<i class="faint">empty on the sample request</i>` : out.text}</span>`}
        <button type="button" class="icon-btn small" title="Another example" aria-label="Another example" onClick=${run}><${Icon} name="refresh" size=${14} /></button></div>
    </div>
    <div class="insert-actions"><button type="button" class="primary" onClick=${go}><${Icon} name="plus" size=${16} />Insert</button></div>
  </div>`
}

export function InsertModal({ context, lang, onInsert, onClose }) {
  const [cat, err] = useCatalog()
  const sections = useMemo(() => buildSections(cat, context, lang), [cat, lang, context?.params?.join(), context?.partials?.join()])
  const [section, setSection] = useState('popular')
  const [query, setQuery] = useState('')
  const [hi, setHi] = useState(0)
  const [open, setOpen] = useState(null)
  const list = useRef(null)

  const needle = query.trim().toLowerCase()
  const groups = needle
    ? sections.map((s) => ({ ...s, items: s.items.filter((i) => [i.label, i.summary, i.snippet, s.label].some((t) => String(t || '').toLowerCase().includes(needle))) }))
      .filter((s) => s.items.length && s.id !== 'popular')
    : sections.filter((s) => s.id === section)
  const flat = groups.flatMap((g) => g.items.map((i) => ({ ...i, uid: g.id + '/' + i.key })))
  const seen = new Set()
  const visible = flat.filter((i) => (needle && seen.has(i.key) ? false : seen.add(i.key)))

  useEffect(() => { setHi(0); setOpen(null) }, [needle, section])
  useEffect(() => { list.current?.querySelector('.insert-item.hi')?.scrollIntoView({ block: 'nearest' }) }, [hi])

  const choose = (item) => {
    if (item.params?.length) setOpen(open === item.uid ? null : item.uid)
    else onInsert(item, snippetOf(item))
  }
  const key = (e) => {
    if (e.key === 'ArrowDown') { e.preventDefault(); setHi(Math.min(hi + 1, visible.length - 1)) }
    else if (e.key === 'ArrowUp') { e.preventDefault(); setHi(Math.max(hi - 1, 0)) }
    else if (e.key === 'Enter' && visible[hi]) { e.preventDefault(); choose(visible[hi]) }
  }

  const row = (item) => {
    const i = visible.findIndex((v) => v.uid === item.uid)
    if (i < 0) return null
    const isOpen = open === item.uid
    return html`<li key=${item.uid} class=${cx('insert-item', i === hi && 'hi', isOpen && 'open')}>
      <button type="button" class="insert-row" onClick=${() => { setHi(i); choose(item) }} onMouseMove=${() => i !== hi && setHi(i)} aria-expanded=${item.params?.length ? isOpen : undefined}>
        <span class="insert-label"><strong>${item.label}</strong><small>${item.summary}</small></span>
        <span class="insert-side">
          ${item.example !== undefined ? html`<span class="insert-ex mono" title=${show(item.example)}>${show(item.example)}</span>` : html`<code class="insert-code">${snippetOf(item)}</code>`}
          ${item.params?.length ? html`<${Icon} name=${isOpen ? 'up' : 'down'} size=${16} />` : html`<${Icon} name="plus" size=${16} />`}
        </span>
      </button>
      ${isOpen && html`<${Detail} item=${item} onInsert=${onInsert} />`}
    </li>`
  }

  return html`<${Modal} title="Insert template" subtitle="Fake data, dates and request values that change on every call" onClose=${onClose} wide class="insert-modal"
    footer=${html`<span class="faint keys"><kbd>↑</kbd><kbd>↓</kbd> move <kbd>Enter</kbd> insert or open <kbd>Esc</kbd> close</span>`}>
    <div class="insert-search">
      <${Icon} name="search" size=${16} />
      <input autofocus value=${query} onInput=${(e) => setQuery(e.target.value)} onKeyDown=${key} placeholder="Search: email, price, tomorrow, header…" aria-label="Search templates" />
    </div>
    <div class="insert-layout">
      <nav class="insert-nav" aria-label="Categories">
        ${sections.map((s) => html`<button type="button" class=${cx(!needle && section === s.id && 'on')} onClick=${() => { setQuery(''); setSection(s.id) }}>
          <${Icon} name=${s.icon} size=${16} /><span>${s.label}</span><small>${s.items.length}</small></button>`)}
      </nav>
      <div class="insert-list" ref=${list}>
        ${err && html`<p class="field-error"><${Icon} name="alert" size=${14} />Couldn't load the fake data list: ${err}</p>`}
        ${!cat && !err && html`<p class="muted">Loading…</p>`}
        ${cat && !visible.length && html`<p class="muted insert-none">Nothing matches “${query}”.</p>`}
        ${groups.map((g) => {
          const items = g.items.map((i) => ({ ...i, uid: g.id + '/' + i.key })).filter((i) => visible.some((v) => v.uid === i.uid))
          return items.length > 0 && html`<section>
            ${needle && html`<h4>${g.label}</h4>`}
            <ul>${items.map(row)}</ul>
          </section>`
        })}
      </div>
    </div>
  <//>`
}
