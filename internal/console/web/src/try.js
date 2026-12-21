// The "Try it" playground: send a request to a route from the console and
// read the answer. Calls go through POST /api/try, which runs the mock with
// every control (auth, validation, delays, chaos, resource changes) but
// keeps them out of the request history.
import { useState, useMemo, useRef, useEffect } from 'preact/hooks'
import { html, cx, Icon, pretty, bytes } from './lib.js'
import { api } from './api.js'
import { Modal, Field, Input, Segmented, KeyValue } from './ui.js'
import { Code } from './editor.js'

const BODY_METHODS = ['POST', 'PUT', 'PATCH', 'DELETE']
const PICK = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE']

// parts splits a route path into text and parameters (:id, {id}, *, **)
function parts(path = '') {
  return path.split(/(:[A-Za-z0-9_]+|\{[^}]+\}|\*\*?)/).map((p, i) => (i % 2 ? { param: p.replace(/^[:{]|\}$/g, '') || p, raw: p } : { text: p }))
}

// credentials pre-fills auth headers or query values the route accepts
function credentials(auth) {
  const h = {}, q = {}
  if (!auth || auth.type === 'none') return [h, q]
  if (auth.type === 'bearer') h.Authorization = 'Bearer ' + (auth.tokens?.[0] || 'test-token')
  if (auth.type === 'apiKey') {
    if (auth.header || !auth.query) h[auth.header || 'X-API-Key'] = auth.keys?.[0] || 'test-key'
    else q[auth.query] = auth.keys?.[0] || 'test-key'
  }
  if (auth.type === 'basic') {
    const [u, p] = Object.entries(auth.users || {})[0] || ['user', 'password']
    h.Authorization = 'Basic ' + btoa(`${u}:${p}`)
  }
  if (auth.type === 'jwt') h.Authorization = 'Bearer <a JWT>'
  return [h, q]
}

// sampleBody starts the body with the fields the route validates, typed
// from their rules, so trying a validated route takes one edit
function sampleBody(rules) {
  const out = {}
  for (const [field, spec] of Object.entries(rules || {})) {
    if (field.includes('*') || field.includes('.')) continue
    const text = JSON.stringify(spec)
    out[field] = /integer|numeric|decimal|digits/.test(text) ? 0 : /boolean|accepted|declined/.test(text) ? false : /"array|"list|\barray\b|\blist\b/.test(text) ? [] : ''
  }
  return Object.keys(out).length ? JSON.stringify(out, null, 2) : '{\n  \n}'
}

function origin(url) {
  try { return new URL(url).origin } catch { return '' }
}

function langOf(type = '') {
  if (/json/.test(type)) return 'json'
  if (/html/.test(type)) return 'html'
  if (/xml/.test(type)) return 'xml'
  return 'text'
}

export function TryModal({ route, ctx, dirty, onClose }) {
  const routeMethod = (route.method || 'GET').toUpperCase()
  const anyMethod = routeMethod === '*' || routeMethod === 'ANY'
  const tokens = useMemo(() => parts(route.path), [route.path])
  const [auth0, query0] = useMemo(() => credentials(route.auth || ctx.server.auth), [])
  const [method, setMethod] = useState(anyMethod ? 'GET' : routeMethod)
  const [params, setParams] = useState(() => Object.fromEntries(tokens.filter((t) => t.param).map((t) => [t.raw, t.raw.startsWith('*') ? 'x' : '1'])))
  const [query, setQuery] = useState(Object.keys(query0).length ? query0 : undefined)
  const [headers, setHeaders] = useState(() => (Object.keys(auth0).length ? auth0 : undefined))
  const [body, setBody] = useState(() => sampleBody(route.validate?.rules))
  const [tab, setTab] = useState('body')
  const [busy, setBusy] = useState(false)
  const [res, setRes] = useState(null)
  const [err, setErr] = useState('')
  const sent = useRef(0)
  const resBox = useRef(null)
  useEffect(() => { if (res || err) resBox.current?.scrollIntoView({ block: 'nearest', behavior: 'smooth' }) }, [res, err])

  const base = ctx.info.basePath && ctx.info.basePath !== '/' ? ctx.info.basePath.replace(/\/$/, '') : ''
  const filled = tokens.map((t) => (t.text !== undefined ? t.text : (params[t.raw] ?? '').split('/').map(encodeURIComponent).join('/'))).join('')
  const qs = new URLSearchParams(Object.entries(query || {})).toString()
  const path = base + filled + (qs ? '?' + qs : '')
  const hasBody = BODY_METHODS.includes(method)

  const send = async () => {
    const n = ++sent.current
    setBusy(true); setErr('')
    const hs = { ...(headers || {}) }
    if (hasBody && body.trim() && !Object.keys(hs).some((k) => k.toLowerCase() === 'content-type')) {
      try { JSON.parse(body); hs['Content-Type'] = 'application/json' } catch { hs['Content-Type'] = 'text/plain' }
    }
    try {
      const out = await api('/try', { method: 'POST', body: { method, path, headers: hs, body: hasBody ? body : '' } })
      if (n === sent.current) { setRes(out); setTab('body') }
    } catch (e) {
      if (n === sent.current) setErr(e.message)
    } finally {
      if (n === sent.current) setBusy(false)
    }
  }
  // in the capture phase, so the body editor doesn't also add a line
  const key = (e) => { if (e.key === 'Enter' && (e.metaKey || e.ctrlKey)) { e.preventDefault(); e.stopPropagation(); send() } }

  const type = res?.headers?.['Content-Type']?.[0] || ''
  const shown = res && !res.base64 ? (langOf(type) === 'json' ? pretty(res.body) : res.body) : ''

  return html`<${Modal} title="Try it" subtitle="Calls run the real mock (auth, validation, delays, resource changes) and stay out of the history." onClose=${onClose} wide class="try-modal"
    footer=${html`<span class="faint keys"><kbd>⌘</kbd><kbd>Enter</kbd> send <kbd>Esc</kbd> close</span><span class="spacer"></span>
      <button class="primary" onClick=${send} disabled=${busy}><${Icon} name=${busy ? 'timer' : 'play'} size=${16} />${busy ? 'Sending…' : 'Send'}</button>`}>
    <div class="try-box" onKeyDownCapture=${key}>
      ${dirty && html`<p class="try-note"><${Icon} name="alert" size=${15} />This route has unsaved changes. The playground calls the saved version: save to try your edits.</p>`}
      <div class="try-url">
        ${anyMethod ? html`<${Segmented} size="small" value=${method} options=${PICK} onChange=${setMethod} />`
          : html`<span class=${'method m-' + method}>${method}</span>`}
        <code class="mono try-path" title=${origin(ctx.mockURL) + path}>${path}</code>
      </div>
      ${tokens.some((t) => t.param) && html`<div class="try-params">
        ${tokens.filter((t) => t.param).map((t) => html`<${Field} label=${t.raw.startsWith('*') ? (t.raw === '**' ? 'Rest of the path' : 'Path segment') : t.param} hint="path">
          <${Input} mono value=${params[t.raw]} onInput=${(v) => setParams({ ...params, [t.raw]: v })} /><//>`)}
      </div>`}
      <details class="try-section" open=${!!query}>
        <summary>Query ${query && html`<small>${Object.keys(query).length}</small>`}</summary>
        <${KeyValue} value=${query} onChange=${setQuery} keyPlaceholder="page" valuePlaceholder="2" addLabel="Add query value" />
      </details>
      <details class="try-section" open=${!!headers}>
        <summary>Headers ${headers && html`<small>${Object.keys(headers).length}</small>`}</summary>
        <${KeyValue} value=${headers} onChange=${setHeaders} keyPlaceholder="Authorization" valuePlaceholder="Bearer …" addLabel="Add header"
          keySuggestions=${['Authorization', 'Accept', 'Content-Type', 'X-API-Key', 'If-None-Match']} />
      </details>
      ${hasBody && html`<div class="try-body"><span class="field-label"><span>Body</span><small>JSON or text; Content-Type is set for you</small></span>
        <${Code} value=${body} onChange=${setBody} lang=${body.trim().startsWith('{') || body.trim().startsWith('[') ? 'json' : 'text'} minLines=${5} maxLines=${14} toolbar=${false} /></div>`}

      <div ref=${resBox} class="try-anchor">
      ${err && html`<p class="field-error"><${Icon} name="alert" size=${14} />${err}</p>`}
      ${res && html`<section class=${cx('try-res', busy && 'stale')}>
        <header class="try-res-head">
          ${res.dropped ? html`<span class="status-chip s5">dropped</span><span>Chaos closed the connection without an answer</span>`
            : html`<span class=${'status-chip s' + String(res.status)[0]}>${res.status}</span><span>${res.statusText}</span>`}
          <span class="spacer"></span>
          <span class="faint">${res.ms < 1 ? '<1' : Math.round(res.ms)} ms · ${bytes(res.size || 0)}</span>
        </header>
        <p class="try-match faint">${res.kind === 'route' ? html`Answered by route <code>${res.route}</code>${res.response ? html` › ${res.response}` : ''}`
          : res.kind === 'resource' ? html`Answered by resource <code>${res.route}</code>${res.response ? html` › ${res.response}` : ''}`
          : res.kind === 'none' ? 'No route matched' : html`Answered by ${res.kind}${res.response ? html` › ${res.response}` : ''}`}</p>
        ${!res.dropped && html`<${Segmented} size="small" value=${tab} options=${[['body', 'Body'], ['headers', `Headers (${Object.keys(res.headers || {}).length})`]]} onChange=${setTab} />
          ${tab === 'body' ? (res.base64 ? html`<p class="muted">A binary body of ${bytes(res.size)}${type ? ' (' + type + ')' : ''}.</p>`
              : shown ? html`<${Code} key=${sent.current} value=${shown} lang=${langOf(type)} readOnly minLines=${3} maxLines=${22} toolbar=${false} />` : html`<p class="muted">An empty body.</p>`)
            : html`<table class="try-headers">${Object.entries(res.headers || {}).sort().map(([k, vs]) => vs.map((v) => html`<tr><th class="mono">${k}</th><td class="mono">${v}</td></tr>`))}</table>`}
          ${res.truncated && html`<p class="faint">Showing the first 2 MB.</p>`}`}
      </section>`}
      </div>
    </div>
  <//>`
}
