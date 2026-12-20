import { h, render } from 'preact'
import { useState, useEffect, useCallback, useRef } from 'preact/hooks'
import htm from 'htm'
import { api, takeToken, setToken } from './api.js'
import './style.css'

const html = htm.bind(h)
const METHODS = ['GET', 'POST', 'PUT', 'PATCH', 'DELETE', 'HEAD', 'OPTIONS', '*']
const BODY_TYPES = ['json', 'text', 'html', 'xml', 'body', 'base64', 'file', 'redirect', 'none']
const clone = (v) => (v === undefined ? undefined : JSON.parse(JSON.stringify(v)))

// The brand mark: an instrument gauge (mock + cockpit). Same as docs/assets/logo.svg.
const Mark = () => html`<svg class="mark" viewBox="0 0 32 32" aria-hidden="true">
  <rect width="32" height="32" rx="8" fill="#FF5B1F" />
  <path d="M9.64 23.36A9 9 0 1 1 22.36 23.36" fill="none" stroke="#17120E" stroke-width="2.6" stroke-linecap="round" />
  <path d="M16 17 20.6 11.6" stroke="#17120E" stroke-width="2.6" stroke-linecap="round" />
  <circle cx="16" cy="17" r="2.4" fill="#17120E" />
</svg>`

// A route path with its parameters (:id, {id}, *, **) picked out.
const PathText = ({ p = '' }) => p.split(/(:[A-Za-z0-9_]+|\{[^}]+\}|\*\*?)/).map((part, i) => (i % 2 ? html`<span class="param">${part}</span>` : part))

// ---------- small helpers ----------

function useHash() {
  const [hash, setHash] = useState(location.hash || '#/routes')
  useEffect(() => {
    const on = () => setHash(location.hash || '#/routes')
    addEventListener('hashchange', on)
    return () => removeEventListener('hashchange', on)
  }, [])
  return hash.slice(1).split('/').filter(Boolean)
}

const go = (path) => (location.hash = path)

// prune drops empty optional fields the forms manage, so saved files stay tidy
function prune(obj, keys) {
  for (const k of keys) {
    const v = obj[k]
    if (v === undefined || v === null || v === '' || (Array.isArray(v) && !v.length) ||
        (typeof v === 'object' && !Array.isArray(v) && v && !Object.keys(v).length) || v === false) delete obj[k]
  }
  return obj
}

function bodyType(r) {
  for (const t of ['redirect', 'file', 'json', 'text', 'html', 'xml', 'body', 'base64']) if (r[t] !== undefined) return t
  return 'none'
}

function controlsOf(r) {
  const t = []
  if (r.auth) t.push(r.auth.type === 'none' ? 'public' : 'auth ' + r.auth.type)
  if (r.validate) t.push('validate')
  if (r.delay || r.jitter) t.push(`delay ${r.delay || 0}ms`)
  if (r.rateLimit) t.push(`limit ${r.rateLimit.limit}/${r.rateLimit.window || '1m'}`)
  if (r.chaos) t.push('chaos')
  if (r.disabled) t.push('disabled')
  return t
}

function pretty(text) {
  if (!text) return ''
  try { return JSON.stringify(JSON.parse(text), null, 2) } catch { return text }
}

// ---------- form fields ----------

function Field({ label, hint, children, wide }) {
  return html`<label class=${'field' + (wide ? ' wide' : '')}><span>${label}${hint && html` <small>${hint}</small>`}</span>${children}</label>`
}

function Text({ value, onInput, placeholder, mono }) {
  return html`<input class=${mono ? 'mono' : ''} value=${value ?? ''} placeholder=${placeholder} onInput=${(e) => onInput(e.target.value)} />`
}

function Num({ value, onInput, placeholder }) {
  return html`<input type="number" value=${value ?? ''} placeholder=${placeholder}
    onInput=${(e) => onInput(e.target.value === '' ? undefined : Number(e.target.value))} />`
}

function Select({ value, options, onChange }) {
  return html`<select value=${value} onChange=${(e) => onChange(e.target.value)}>
    ${options.map((o) => html`<option value=${o}>${o}</option>`)}
  </select>`
}

// JsonField edits a JSON value as text; it reports the value only when it parses
function JsonField({ value, onChange, rows = 6, allowEmpty = true, onValid }) {
  const [text, setText] = useState(value === undefined ? '' : JSON.stringify(value, null, 2))
  const [err, setErr] = useState('')
  const last = useRef(value)
  useEffect(() => {
    if (JSON.stringify(value) !== JSON.stringify(last.current)) {
      last.current = value
      setText(value === undefined ? '' : JSON.stringify(value, null, 2))
      setErr('')
    }
  }, [value])
  const input = (t) => {
    setText(t)
    if (t.trim() === '' && allowEmpty) {
      last.current = undefined
      setErr(''); onValid?.(true); onChange(undefined); return
    }
    try {
      const v = JSON.parse(t)
      last.current = v
      setErr(''); onValid?.(true); onChange(v)
    } catch (e) {
      setErr(e.message); onValid?.(false)
    }
  }
  return html`<div class="jsonfield">
    <textarea class=${'mono' + (err ? ' bad' : '')} rows=${rows} spellcheck="false" value=${text} onInput=${(e) => input(e.target.value)} />
    ${err && html`<div class="err">${err}</div>`}
  </div>`
}

// Pairs edits a string map (headers, partials)
function Pairs({ value = {}, onChange, keyLabel = 'Name', valueLabel = 'Value', multiline, newKey = 'X-Header' }) {
  const entries = Object.entries(value || {})
  const set = (i, k, v) => {
    const next = entries.slice()
    next[i] = [k, v]
    onChange(Object.fromEntries(next))
  }
  const del = (i) => onChange(Object.fromEntries(entries.filter((_, j) => j !== i)))
  return html`<div class="pairs">
    ${entries.map(([k, v], i) => html`<div class="pair">
      <input class="mono" placeholder=${keyLabel} value=${k} onInput=${(e) => set(i, e.target.value, v)} />
      ${multiline
        ? html`<textarea class="mono" rows="3" placeholder=${valueLabel} value=${v} onInput=${(e) => set(i, k, e.target.value)} />`
        : html`<input class="mono" placeholder=${valueLabel} value=${v} onInput=${(e) => set(i, k, e.target.value)} />`}
      <button class="ghost" onClick=${() => del(i)} title="Remove">✕</button>
    </div>`)}
    <button class="ghost small" onClick=${() => { let n = entries.length + 1; while (value && (newKey + n) in value) n++; onChange({ ...value, [newKey + n]: '' }) }}>+ Add</button>
  </div>`
}

// ---------- routes ----------

function RoutesView({ ctx }) {
  const [q, setQ] = useState('')
  const rows = []
  ctx.docs.forEach((d) => (d.doc.routes || []).forEach((r, i) => rows.push({ d, r, i })))
  const shown = rows.filter(({ r }) => !q || JSON.stringify([r.method, r.path, r.id, r.description]).toLowerCase().includes(q.toLowerCase()))
  return html`<section>
    <div class="bar">
      <h2>Routes <small>${rows.length}</small></h2>
      <input class="search" placeholder="Filter…" value=${q} onInput=${(e) => setQ(e.target.value)} />
      <button onClick=${() => go(`#/routes/${ctx.docs[0].index}/new`)}>+ New route</button>
    </div>
    <p class="muted">Matched in this order: the first route whose method, path and conditions fit wins. Then resources, then ${ctx.info.proxy ? 'the proxy' : '404'}.</p>
    <table class="list">
      <thead><tr><th>Method</th><th>Path</th><th>Name</th><th>Responses</th><th>Controls</th>${ctx.docs.length > 1 && html`<th>File</th>`}</tr></thead>
      <tbody>
        ${shown.map(({ d, r, i }) => html`<tr class=${r.disabled ? 'off' : ''} onClick=${() => go(`#/routes/${d.index}/${i}`)}>
          <td><span class=${'method m-' + (r.method || 'GET').toUpperCase().replace('*', 'ANY')}>${(r.method || 'GET').toUpperCase()}</span></td>
          <td class="mono">${ctx.info.basePath && ctx.info.basePath !== '/' && html`<span class="muted">${ctx.info.basePath}</span>`}<${PathText} p=${r.path} /></td>
          <td>${r.id || ''}${r.description && html` <small class="muted">${r.description}</small>`}</td>
          <td>${(r.responses || []).length}${r.strategy && r.strategy !== 'first' ? html` <small class="muted">${r.strategy}</small>` : ''}</td>
          <td>${controlsOf(r).map((t) => html`<span class="tag">${t}</span>`)}</td>
          ${ctx.docs.length > 1 && html`<td class="muted">${d.name}</td>`}
        </tr>`)}
      </tbody>
    </table>
    ${!rows.length && html`<p class="empty">No routes yet.</p>`}
  </section>`
}

function ResponseEditor({ resp, strategy, templates, onChange, onRemove, onMove, setValid }) {
  const type = bodyType(resp)
  const set = (k, v) => onChange({ ...resp, [k]: v })
  const setType = (t) => {
    const next = { ...resp }
    for (const k of BODY_TYPES) delete next[k]
    delete next.download; delete next.filename
    if (t === 'json') next.json = {}
    else if (t !== 'none') next[t] = ''
    onChange(next)
  }
  return html`<div class="card">
    <div class="card-head">
      <input class="title" placeholder="Response name" value=${resp.name || ''} onInput=${(e) => set('name', e.target.value)} />
      <span class="spacer"></span>
      <button class="ghost small" onClick=${() => onMove(-1)} title="Move up">↑</button>
      <button class="ghost small" onClick=${() => onMove(1)} title="Move down">↓</button>
      <button class="ghost small danger" onClick=${onRemove}>Remove</button>
    </div>
    <div class="grid">
      <${Field} label="Status"><${Num} value=${resp.status} placeholder=${type === 'redirect' ? '302' : '200'} onInput=${(v) => set('status', v)} /><//>
      <${Field} label="Body"><${Select} value=${type} options=${BODY_TYPES} onChange=${setType} /><//>
      <${Field} label="Content-Type" hint="optional"><${Text} value=${resp.contentType} onInput=${(v) => set('contentType', v)} mono /><//>
      <${Field} label="Delay ms" hint="overrides route"><${Num} value=${resp.delay} onInput=${(v) => set('delay', v)} /><//>
      ${templates.length > 0 && html`<${Field} label="Use template"><${Select} value=${resp.use || ''} options=${['', ...templates]} onChange=${(v) => set('use', v)} /><//>`}
      ${strategy === 'random' && html`<${Field} label="Weight"><${Num} value=${resp.weight} placeholder="1" onInput=${(v) => set('weight', v)} /><//>`}
    </div>
    ${type === 'json' && html`<${Field} label="JSON body" hint="strings are templates; \"{{= expr }}\" inserts raw JSON" wide>
      <${JsonField} value=${resp.json} rows=${8} allowEmpty=${false} onValid=${setValid} onChange=${(v) => set('json', v)} /><//>`}
    ${['text', 'html', 'xml', 'body', 'base64'].includes(type) && html`<${Field} label=${type === 'base64' ? 'Base64 body' : 'Body'} hint=${type === 'base64' ? '' : 'a template: {{ .params.id }}, {{ name }}, {{ template "partial" . }}'} wide>
      <textarea class="mono" rows="6" value=${resp[type]} onInput=${(e) => set(type, e.target.value)} /><//>`}
    ${type === 'file' && html`<div class="grid">
      <${Field} label="File" hint="in the data folder; may be a template"><${Text} value=${resp.file} onInput=${(v) => set('file', v)} mono /><//>
      <${Field} label="Download name" hint="sends it as an attachment"><${Text} value=${resp.filename} onInput=${(v) => set('filename', v)} /><//>
      <label class="check"><input type="checkbox" checked=${!!resp.download} onChange=${(e) => set('download', e.target.checked)} /> Download</label>
    </div>`}
    ${type === 'redirect' && html`<${Field} label="Location" wide><${Text} value=${resp.redirect} onInput=${(v) => set('redirect', v)} mono /><//>`}
    <details open=${!!(resp.headers && Object.keys(resp.headers).length)}>
      <summary>Headers</summary>
      <${Pairs} value=${resp.headers} onChange=${(v) => set('headers', v)} />
    </details>
    <details open=${!!resp.when}>
      <summary>When <small class="muted">conditions, e.g. {"query": {"tab": "a"}, "body": {"user.role": "admin"}}</small></summary>
      <${JsonField} value=${resp.when} rows=${4} onValid=${setValid} onChange=${(v) => set('when', v)} />
    </details>
    <details open=${!!resp.cookies}>
      <summary>Cookies <small class="muted">[{"name": "sid", "value": "{{ uuid }}", "httpOnly": true}]</small></summary>
      <${JsonField} value=${resp.cookies} rows=${3} onValid=${setValid} onChange=${(v) => set('cookies', v)} />
    </details>
  </div>`
}

const ROUTE_EXTRAS = ['match', 'validate', 'auth', 'rateLimit', 'chaos']

function RouteEditor({ ctx, fileIndex, idx }) {
  const d = ctx.docs.find((x) => x.index === Number(fileIndex))
  const isNew = idx === 'new'
  const original = d && (isNew ? { method: 'GET', path: '/new', responses: [{ json: { ok: true } }] } : (d.doc.routes || [])[Number(idx)])
  const [route, setRoute] = useState(() => clone(original))
  const [mode, setMode] = useState('form')
  const [invalid, setInvalid] = useState({})
  if (!d || !original) return html`<p class="empty">This route no longer exists. <a href="#/routes">Back to routes</a></p>`
  const set = (k, v) => setRoute({ ...route, [k]: v })
  const validity = (key) => (ok) => setInvalid((s) => ({ ...s, [key]: !ok }))
  const responses = route.responses || []
  const setResp = (i, r) => set('responses', responses.map((x, j) => (j === i ? r : x)))
  const move = (i, dir) => {
    const j = i + dir
    if (j < 0 || j >= responses.length) return
    const next = responses.slice()
    ;[next[i], next[j]] = [next[j], next[i]]
    set('responses', next)
  }
  const templates = ctx.docs.flatMap((x) => Object.keys(x.doc.templates || {}))
  const bad = Object.values(invalid).some(Boolean)

  const save = async () => {
    const r = prune(clone(route), ['id', 'description', 'strategy', 'disabled', 'delay', 'jitter', ...ROUTE_EXTRAS])
    if (r.method === 'GET') delete r.method
    r.responses = (r.responses || []).map((x) => prune(x, ['name', 'status', 'contentType', 'delay', 'use', 'weight', 'headers', 'when', 'cookies', 'download', 'filename']))
    if (!r.responses.length) delete r.responses
    const doc = clone(d.doc)
    doc.routes = doc.routes || []
    if (isNew) doc.routes.push(r)
    else doc.routes[Number(idx)] = r
    if (await ctx.save(d.index, doc)) go(`#/routes/${d.index}/${isNew ? doc.routes.length - 1 : idx}`)
  }
  const remove = async () => {
    if (!confirm(`Delete ${route.method || 'GET'} ${route.path}?`)) return
    const doc = clone(d.doc)
    doc.routes.splice(Number(idx), 1)
    if (!doc.routes.length) delete doc.routes
    if (await ctx.save(d.index, doc)) go('#/routes')
  }
  const curl = `curl -i -X ${(route.method || 'GET') === '*' ? 'GET' : route.method || 'GET'} '${ctx.mockURL}${route.path.replace(/[:{]([A-Za-z0-9_]+)}?/g, '1').replace(/\*\*?/g, 'x')}'`

  return html`<section>
    <div class="bar">
      <a class="back" href="#/routes">← Routes</a>
      <h2>${isNew ? 'New route' : (route.id || `${route.method || 'GET'} ${route.path}`)}</h2>
      <span class="spacer"></span>
      <div class="tabs"><button class=${mode === 'form' ? 'on' : ''} onClick=${() => setMode('form')}>Form</button><button class=${mode === 'json' ? 'on' : ''} onClick=${() => setMode('json')}>JSON</button></div>
    </div>
    ${isNew && ctx.docs.length > 1 && html`<${Field} label="Add to file"><${Select} value=${String(d.index)} options=${ctx.docs.map((x) => String(x.index))} onChange=${(v) => go(`#/routes/${v}/new`)} /><//>`}
    ${mode === 'json'
      ? html`<${JsonField} value=${route} rows=${30} allowEmpty=${false} onValid=${validity('json')} onChange=${setRoute} />`
      : html`
        <div class="grid route-grid">
          <${Field} label="Method"><${Select} value=${(route.method || 'GET').toUpperCase()} options=${METHODS} onChange=${(v) => set('method', v)} /><//>
          <${Field} label="Path" hint=":id, {id}, *, **"><${Text} value=${route.path} onInput=${(v) => set('path', v)} mono /><//>
          <${Field} label="ID"><${Text} value=${route.id} onInput=${(v) => set('id', v)} mono /><//>
          <${Field} label="Strategy"><${Select} value=${route.strategy || 'first'} options=${['first', 'sequence', 'random']} onChange=${(v) => set('strategy', v === 'first' ? undefined : v)} /><//>
          <${Field} label="Delay ms"><${Num} value=${route.delay} onInput=${(v) => set('delay', v)} /><//>
          <${Field} label="Jitter ms"><${Num} value=${route.jitter} onInput=${(v) => set('jitter', v)} /><//>
        </div>
        <div class="grid desc-grid">
          <${Field} label="Description"><${Text} value=${route.description} onInput=${(v) => set('description', v)} /><//>
          <label class="check"><input type="checkbox" checked=${!!route.disabled} onChange=${(e) => set('disabled', e.target.checked)} /> Disabled</label>
        </div>
        <h3>Responses <small class="muted">${route.strategy === 'sequence' ? 'served in turn' : route.strategy === 'random' ? 'picked at random by weight' : 'the first whose conditions pass'}</small></h3>
        ${responses.map((r, i) => html`<${ResponseEditor} key=${i} resp=${r} strategy=${route.strategy} templates=${templates}
          setValid=${validity('r' + i)} onChange=${(v) => setResp(i, v)} onRemove=${() => set('responses', responses.filter((_, j) => j !== i))} onMove=${(dir) => move(i, dir)} />`)}
        <button class="ghost" onClick=${() => set('responses', [...responses, { status: 200, json: {} }])}>+ Add response</button>
        <h3>Controls <small class="muted">route-level; override the server's</small></h3>
        ${ROUTE_EXTRAS.map((k) => html`<details open=${!!route[k]}>
          <summary>${k} <small class="muted">${{ match: '{"query": {"v": "2"}}', validate: '{"body": {"type": "object", "required": ["name"]}}', auth: '{"type": "bearer"} or {"type": "none"}', rateLimit: '{"limit": 10, "window": "1m"}', chaos: '{"errorRate": 0.2, "status": 503}' }[k]}</small></summary>
          <${JsonField} value=${route[k]} rows=${4} onValid=${validity(k)} onChange=${(v) => set(k, v)} />
        </details>`)}`}
    <div class="actions">
      <button onClick=${save} disabled=${bad || ctx.busy}>${ctx.busy ? 'Saving…' : 'Save'}</button>
      ${!isNew && html`<button class="ghost danger" onClick=${remove}>Delete</button>`}
      <code class="curl" title="Try it">${curl}</code>
    </div>
  </section>`
}

// ---------- templates & partials ----------

function TemplatesView({ ctx }) {
  return html`<section>
    <div class="bar"><h2>Templates & partials</h2></div>
    <p class="muted">Templates are named responses a route reuses with <code>"use"</code>. Partials are snippets used in any template as <code>{{ template "name" . }}</code>.</p>
    ${ctx.docs.map((d) => html`<${DocTemplates} key=${d.index + d.hash} ctx=${ctx} d=${d} />`)}
  </section>`
}

function DocTemplates({ ctx, d }) {
  const [templates, setTemplates] = useState(clone(d.doc.templates))
  const [partials, setPartials] = useState(clone(d.doc.partials) || {})
  const [ok, setOk] = useState(true)
  const save = () => {
    const doc = clone(d.doc)
    doc.templates = templates
    doc.partials = partials
    ctx.save(d.index, prune(doc, ['templates', 'partials']))
  }
  return html`<div class="card">
    ${ctx.docs.length > 1 && html`<div class="card-head"><strong>${d.name}</strong></div>`}
    <h3>Templates <small class="muted">{"notFound": {"status": 404, "json": {"error": "not_found"}}}</small></h3>
    <${JsonField} value=${templates} rows=${12} onValid=${setOk} onChange=${setTemplates} />
    <h3>Partials</h3>
    <${Pairs} value=${partials} onChange=${setPartials} keyLabel="name" valueLabel="template text" newKey="partial" multiline />
    <div class="actions"><button disabled=${!ok || ctx.busy} onClick=${save}>Save</button></div>
  </div>`
}

// ---------- resources ----------

function ResourcesView({ ctx }) {
  const items = []
  ctx.docs.forEach((d) => (d.doc.resources || []).forEach((r, i) => items.push({ d, r, i })))
  const add = () => {
    const d = ctx.docs[0]
    const doc = clone(d.doc)
    doc.resources = [...(doc.resources || []), { name: 'items' + ((doc.resources || []).length || ''), path: '/items' + ((doc.resources || []).length || ''), seed: [{ id: 1, name: 'First' }] }]
    ctx.save(d.index, doc)
  }
  const reset = async (name) => {
    const r = await ctx.call(`/resources/reset${name ? '?name=' + encodeURIComponent(name) : ''}`, { method: 'POST' })
    if (r) ctx.toast(`Reset ${r.reset} resource(s) to their seed`)
  }
  return html`<section>
    <div class="bar">
      <h2>Resources <small>${items.length}</small></h2>
      <span class="spacer"></span>
      <button class="ghost" onClick=${() => reset('')}>Reset all data</button>
      <button onClick=${add}>+ New resource</button>
    </div>
    <p class="muted">Seeded collections with full CRUD, kept in memory. Lists take <code>?field=value</code>, <code>_like</code>/<code>_gte</code>/<code>_ne</code> suffixes, <code>q</code>, <code>_sort=-field</code>, <code>_page</code> and <code>_limit</code>.</p>
    ${items.map(({ d, r, i }) => html`<${ResourceCard} key=${d.index + ':' + i + d.hash} ctx=${ctx} d=${d} r=${r} i=${i} onReset=${() => reset(r.name)} />`)}
  </section>`
}

function ResourceCard({ ctx, d, r, i, onReset }) {
  const [res, setRes] = useState(clone(r))
  const [ok, setOk] = useState(true)
  const set = (k, v) => setRes({ ...res, [k]: v })
  const save = () => {
    const doc = clone(d.doc)
    doc.resources[i] = prune(clone(res), ['idField', 'idType', 'seed', 'seedFile', 'envelope', 'disabled', 'delay', 'jitter', 'auth', 'rateLimit', 'chaos'])
    ctx.save(d.index, doc)
  }
  const remove = () => {
    if (!confirm(`Delete resource ${r.name}?`)) return
    const doc = clone(d.doc)
    doc.resources.splice(i, 1)
    ctx.save(d.index, prune(doc, ['resources']))
  }
  return html`<div class="card">
    <div class="grid">
      <${Field} label="Name"><${Text} value=${res.name} onInput=${(v) => set('name', v)} mono /><//>
      <${Field} label="Path"><${Text} value=${res.path} onInput=${(v) => set('path', v)} mono /><//>
      <${Field} label="ID field"><${Text} value=${res.idField} placeholder="id" onInput=${(v) => set('idField', v)} mono /><//>
      <${Field} label="ID type"><${Select} value=${res.idType || ''} options=${['', 'int', 'uuid']} onChange=${(v) => set('idType', v)} /><//>
      <${Field} label="Seed file" hint="JSON in the data folder"><${Text} value=${res.seedFile} onInput=${(v) => set('seedFile', v)} mono /><//>
      <label class="check"><input type="checkbox" checked=${!!res.envelope} onChange=${(e) => set('envelope', e.target.checked)} /> {data, meta} envelope</label>
    </div>
    ${!res.seedFile && html`<${Field} label="Seed" wide><${JsonField} value=${res.seed} rows=${8} onValid=${setOk} onChange=${(v) => set('seed', v)} /><//>`}
    <div class="actions">
      <button disabled=${!ok || ctx.busy} onClick=${save}>Save</button>
      <button class="ghost" onClick=${onReset}>Reset data</button>
      <a class="button ghost" href=${ctx.mockURL + res.path} target="_blank" rel="noopener">Open ↗</a>
      <button class="ghost danger" onClick=${remove}>Delete</button>
    </div>
  </div>`
}

// ---------- server ----------

const SERVER_JSON = {
  headers: 'added to every response', cors: '{"origins": ["http://localhost:3000"], "credentials": true}',
  auth: '{"type": "bearer", "tokens": ["dev-token"]}', rateLimit: '{"limit": 100, "window": "1m", "by": "ip"}',
  chaos: '{"errorRate": 0.05, "timeoutRate": 0.01, "dropRate": 0.01}', errors: '{"format": "problem"}',
  proxy: '{"target": "https://api.example.com"}', history: '{"keep": 5000, "maxBodyBytes": 65536}', console: '{"path": "/__console"}',
}

function ServerView({ ctx }) {
  const d = ctx.docs.find((x) => x.hasServer) || ctx.docs[0]
  const [srv, setSrv] = useState(clone(d.doc.server) || {})
  const [invalid, setInvalid] = useState({})
  const set = (k, v) => setSrv({ ...srv, [k]: v })
  const save = () => {
    const doc = clone(d.doc)
    doc.server = prune(clone(srv), ['port', 'host', 'basePath', 'dataDir', 'maxBodyBytes', 'delay', 'jitter', ...Object.keys(SERVER_JSON)])
    ctx.save(d.index, prune(doc, ['server']))
  }
  return html`<section>
    <div class="bar"><h2>Server</h2>${ctx.docs.length > 1 && html`<small class="muted">in ${d.name}</small>`}</div>
    <div class="grid">
      <${Field} label="Port" hint="restart to apply"><${Num} value=${srv.port} placeholder="4010" onInput=${(v) => set('port', v)} /><//>
      <${Field} label="Host" hint="restart to apply"><${Text} value=${srv.host} placeholder="127.0.0.1" onInput=${(v) => set('host', v)} /><//>
      <${Field} label="Base path"><${Text} value=${srv.basePath} placeholder="/api" onInput=${(v) => set('basePath', v)} mono /><//>
      <${Field} label="Data folder"><${Text} value=${srv.dataDir} placeholder=".mockpit/data" onInput=${(v) => set('dataDir', v)} mono /><//>
      <${Field} label="Delay ms"><${Num} value=${srv.delay} onInput=${(v) => set('delay', v)} /><//>
      <${Field} label="Jitter ms"><${Num} value=${srv.jitter} onInput=${(v) => set('jitter', v)} /><//>
    </div>
    ${Object.entries(SERVER_JSON).map(([k, hint]) => html`<details open=${!!srv[k]}>
      <summary>${k} <small class="muted">${hint}</small></summary>
      <${JsonField} value=${srv[k]} rows=${4} onValid=${(ok) => setInvalid((s) => ({ ...s, [k]: !ok }))} onChange=${(v) => set(k, v)} />
    </details>`)}
    <div class="actions"><button disabled=${Object.values(invalid).some(Boolean) || ctx.busy} onClick=${save}>Save</button></div>
  </section>`
}

// ---------- history ----------

function HistoryView({ ctx, id }) {
  const [filters, setFilters] = useState({ method: '', status: '', path: '', route: '' })
  const [rows, setRows] = useState([])
  const [live, setLive] = useState(true)
  const [more, setMore] = useState(false)
  const query = (before) => {
    const p = new URLSearchParams(Object.entries(filters).filter(([, v]) => v))
    if (before) p.set('before', before)
    return '/history?' + p
  }
  const load = useCallback(async () => {
    const list = await ctx.call(query())
    if (list) { setRows(list); setMore(list.length === 100) }
  }, [filters])
  useEffect(() => { load() }, [load])
  useEffect(() => {
    if (!live) return
    const t = setInterval(load, 2000)
    return () => clearInterval(t)
  }, [live, load])
  const older = async () => {
    const list = await ctx.call(query(rows[rows.length - 1].id))
    if (list) { setRows([...rows, ...list]); setMore(list.length === 100) }
  }
  const clear = async () => {
    if (!confirm('Delete all request history?')) return
    await ctx.call('/history', { method: 'DELETE' })
    load()
  }
  const f = (k) => (v) => setFilters({ ...filters, [k]: v })
  if (!ctx.info.history) return html`<section><h2>History</h2><p class="empty">History is off (server.history.enabled: false, or --no-history).</p></section>`
  return html`<section class=${id ? 'split' : ''}>
    <div>
      <div class="bar">
        <h2>History</h2>
        <span class="spacer"></span>
        <label class="check"><input type="checkbox" checked=${live} onChange=${(e) => setLive(e.target.checked)} /> Live</label>
        <button class="ghost danger" onClick=${clear}>Clear</button>
      </div>
      <div class="filters">
        <${Select} value=${filters.method} options=${['', ...METHODS.slice(0, -1)]} onChange=${f('method')} />
        <input placeholder="Status (404, 4xx)" value=${filters.status} onInput=${(e) => f('status')(e.target.value)} />
        <input placeholder="Path contains" value=${filters.path} onInput=${(e) => f('path')(e.target.value)} />
        <input placeholder="Route" value=${filters.route} onInput=${(e) => f('route')(e.target.value)} />
      </div>
      <table class="list">
        <thead><tr><th>Time</th><th>Method</th><th>Path</th><th>Status</th><th>Served by</th><th>ms</th></tr></thead>
        <tbody>${rows.map((r) => html`<tr class=${String(r.id) === id ? 'sel' : ''} onClick=${() => go('#/history/' + r.id)}>
          <td class="muted mono">${new Date(r.time).toLocaleTimeString()}</td>
          <td><span class=${'method m-' + r.method}>${r.method}</span></td>
          <td class="mono">${r.path}${r.query ? '?' + r.query : ''}</td>
          <td><span class=${'status s' + String(r.status)[0]}>${r.status}</span></td>
          <td class="nowrap">${r.route || r.kind}${r.response ? html` <small class="muted">› ${r.response}</small>` : ''}</td>
          <td class="muted mono">${r.durationMs.toFixed(1)}</td>
        </tr>`)}</tbody>
      </table>
      ${!rows.length && html`<p class="empty">No requests yet. Call the mock API at <code>${ctx.mockURL}</code>.</p>`}
      ${more && html`<button class="ghost" onClick=${older}>Older…</button>`}
    </div>
    ${id && html`<${HistoryDetail} ctx=${ctx} id=${id} />`}
  </section>`
}

function Headers({ headers }) {
  const rows = Object.entries(headers || {}).sort()
  return html`<table class="kv">${rows.map(([k, v]) => html`<tr><td>${k}</td><td class="mono">${v.join(', ')}</td></tr>`)}</table>`
}

function Body({ text, b64, size, truncated }) {
  if (b64) return html`<p class="muted">${size} bytes of binary data${truncated ? ' (cut)' : ''}</p>`
  if (!text) return html`<p class="muted">No body</p>`
  return html`<pre>${pretty(text)}</pre>${truncated && html`<p class="muted">Cut to the first ${text.length} of ${size} bytes</p>`}`
}

function HistoryDetail({ ctx, id }) {
  const [e, setE] = useState(null)
  useEffect(() => { setE(null); ctx.call('/history/' + id).then(setE) }, [id])
  if (!e) return html`<aside class="detail"><p class="muted">Loading…</p></aside>`
  return html`<aside class="detail">
    <div class="bar"><h3><span class=${'method m-' + e.method}>${e.method}</span> <span class="mono">${e.path}${e.query ? '?' + e.query : ''}</span></h3><span class="spacer"></span><a href="#/history">✕</a></div>
    <p class="muted">${new Date(e.time).toLocaleString()} · ${e.remoteIp} · ${e.durationMs.toFixed(1)} ms · ${e.route || e.kind}${e.response ? ' › ' + e.response : ''}</p>
    <h4>Request headers</h4><${Headers} headers=${e.requestHeaders} />
    <h4>Request body</h4><${Body} text=${e.requestBody} b64=${e.requestBodyBase64} size=${e.requestSize} truncated=${e.requestTruncated} />
    <h4>Response <span class=${'status s' + String(e.status)[0]}>${e.status}</span></h4><${Headers} headers=${e.responseHeaders} />
    <h4>Response body</h4><${Body} text=${e.responseBody} b64=${e.responseBodyBase64} size=${e.responseSize} truncated=${e.responseTruncated} />
  </aside>`
}

// ---------- app ----------

function TokenScreen({ onToken }) {
  const [t, setT] = useState('')
  const open = (e) => { e.preventDefault(); if (t.trim()) { setToken(t); onToken() } }
  return html`<div class="center"><div class="lock">
    <${Mark} />
    <h1>mockpit console</h1>
    <p>Open the console link that <code>mockpit run</code> printed in your terminal, or paste its token.</p>
    <form onSubmit=${open}>
      <input class="mono" placeholder="token" autofocus value=${t} onInput=${(e) => setT(e.target.value)} />
      <button type="submit">Open</button>
    </form>
  </div></div>`
}

function App() {
  const route = useHash()
  const [token, setTok] = useState(takeToken())
  const [info, setInfo] = useState(null)
  const [docs, setDocs] = useState([])
  const [error, setError] = useState('')
  const [toast, setToast] = useState('')
  const [busy, setBusy] = useState(false)

  const call = async (path, opts) => {
    try {
      return await api(path, opts)
    } catch (e) {
      if (e.status === 401) setTok(null)
      setError(e.message)
      return null
    }
  }
  const loadAll = async () => {
    const i = await call('/info')
    if (!i) return
    const ds = await Promise.all(i.files.map((f) => call('/files/' + f.index)))
    if (ds.some((x) => !x)) return
    setInfo(i)
    setDocs(ds.map((x, n) => ({ ...x, ...i.files[n], hash: x.hash })))
  }
  useEffect(() => { if (token) loadAll() }, [token])
  useEffect(() => { if (toast) { const t = setTimeout(() => setToast(''), 2500); return () => clearTimeout(t) } }, [toast])

  if (!token) return html`<${TokenScreen} onToken=${() => setTok(takeToken())} />`
  if (!info) return html`<div class="center"><div class="lock"><${Mark} />${error ? html`<p class="err">${error}</p>` : html`<p class="muted">Connecting…</p>`}</div></div>`

  const ctx = {
    info, docs, busy, call, toast: setToast,
    mockURL: `${location.protocol}//${location.host}${info.basePath}`,
    save: async (index, doc) => {
      const d = docs.find((x) => x.index === index)
      setBusy(true); setError('')
      try {
        await api('/files/' + index, { method: 'PUT', body: { hash: d.hash, doc } })
        await loadAll()
        setToast(`Saved ${d.name}: serving it now`)
        return true
      } catch (e) {
        setError(e.message)
        if (e.status === 409) await loadAll()
        return false
      } finally { setBusy(false) }
    },
  }
  const [view, a, b] = route
  const nav = [['routes', 'Routes'], ['templates', 'Templates'], ['resources', 'Resources'], ['server', 'Server'], ['history', 'History']]
  return html`<div class="app">
    <header>
      <a class="brand" href="#/routes"><${Mark} />mockpit</a>
      <nav>${nav.map(([k, label]) => html`<a class=${view === k ? 'on' : ''} href=${'#/' + k}>${label}</a>`)}</nav>
      <span class="spacer"></span>
      <div class="status-line">
        <span class="meta">${info.endpoints.length} endpoints · ${docs.map((d) => d.name).join(', ')} · v${info.version.replace(/^v/, '')}</span>
        <a class="live" href=${ctx.mockURL || '/'} target="_blank" rel="noopener" title="Serving the mock API here"><i class="dot"></i>${ctx.mockURL || '/'}</a>
        <button class="ghost icon" title="Reload files" aria-label="Reload files" onClick=${loadAll}>↻</button>
      </div>
    </header>
    ${error && html`<div class="banner err" onClick=${() => setError('')}><pre>${error}</pre><span>✕</span></div>`}
    ${toast && html`<div class="toast">${toast}</div>`}
    <main>
      ${view === 'routes' && !a && html`<${RoutesView} ctx=${ctx} />`}
      ${view === 'routes' && a && html`<${RouteEditor} key=${a + '/' + b + docs.map((d) => d.hash).join()} ctx=${ctx} fileIndex=${a} idx=${b} />`}
      ${view === 'templates' && html`<${TemplatesView} ctx=${ctx} />`}
      ${view === 'resources' && html`<${ResourcesView} ctx=${ctx} />`}
      ${view === 'server' && html`<${ServerView} key=${docs.map((d) => d.hash).join()} ctx=${ctx} />`}
      ${view === 'history' && html`<${HistoryView} ctx=${ctx} id=${a} />`}
    </main>
  </div>`
}

takeToken() // before the first render, so the router never sees #token=
render(html`<${App} />`, document.getElementById('app'))
