// The routes list and the route editor.
import { useState, useEffect } from 'preact/hooks'
import { html, cx, clone, same, go, prune, isEmpty, methodOf, methodClass, pathParams, Icon, PathText } from './lib.js'
import { Field, Input, NumberInput, Select, Segmented, Toggle, Combo, ControlCard, Card, Empty, PageHeader } from './ui.js'
import { Code, JsonValue } from './editor.js'
import { TryModal } from './try.js'
import { STATUS, statusText, CONTENT_TYPES } from './hints.js'
import {
  METHODS, ConditionsEditor, describeMatch, AuthEditor, describeAuth, RateLimitEditor, describeRate, ChaosEditor, describeChaos,
  DelayEditor, describeDelay, ValidateEditor, describeValidate, HeadersEditor, CookiesEditor, WebhooksEditor, FilePicker,
} from './controls.js'

export function controlTags(r) {
  const t = []
  if (r.auth) t.push(r.auth.type === 'none' ? 'public' : r.auth.type === 'apiKey' ? 'API key' : r.auth.type)
  if (r.validate) t.push('validates')
  if (r.match) t.push('conditions')
  if (r.delay || r.jitter) t.push(`${r.delay || 0}ms`)
  if (r.rateLimit) t.push(`${r.rateLimit.limit}/${r.rateLimit.window || '1m'}`)
  if (r.chaos) t.push('chaos')
  return t
}

// ---------- list ----------

export function RoutesView({ ctx }) {
  const [q, setQ] = useState('')
  const [method, setMethod] = useState('')
  const rows = []
  ctx.docs.forEach((d) => (d.doc.routes || []).forEach((r, i) => rows.push({ d, r, i })))
  const needle = q.toLowerCase()
  const shown = rows.filter(({ r }) => (!method || methodOf(r) === method) &&
    (!needle || [r.method, r.path, r.id, r.description].join(' ').toLowerCase().includes(needle)))
  const methods = [...new Set(rows.map(({ r }) => methodOf(r)))]
  const tplMap = Object.assign({}, ...ctx.docs.map((x) => x.doc.templates || {}))
  const statusOf = (x) => x.status || tplMap[x.use]?.status || (x.redirect ? 302 : 200)
  const newRoute = () => go(`#/routes/${ctx.docs[0].index}/new`)
  return html`<div class="page">
    <${PageHeader} title="Routes" count=${rows.length}
      description=${html`The first route whose method, path and conditions fit answers. Then resources, then ${ctx.info.proxy ? 'the proxy' : 'a 404'}.`}
      actions=${html`<button onClick=${newRoute}><${Icon} name="plus" size=${16} />New route</button>`} />
    ${rows.length > 0 && html`<div class="toolbar">
      <div class="search"><${Icon} name="search" size=${16} /><input placeholder="Search routes" value=${q} onInput=${(e) => setQ(e.target.value)} /></div>
      ${methods.length > 1 && html`<div class="filter-chips">
        ${['', ...methods].map((m) => html`<button class=${cx('chip-btn', method === m && 'on')} onClick=${() => setMethod(m)}>${m || 'All'}</button>`)}
      </div>`}
    </div>`}
    ${!rows.length ? html`<${Empty} icon="routes" title="No routes yet">
        <p>A route answers a method and path with one or more responses.</p>
        <button onClick=${newRoute}><${Icon} name="plus" size=${16} />Create your first route</button><//>`
      : !shown.length ? html`<${Empty} icon="search" title="Nothing matches">Try another search.<//>`
      : html`<ul class="route-list">${shown.map(({ d, r, i }) => html`<li>
        <a class=${cx('route-item', r.disabled && 'off')} href=${`#/routes/${d.index}/${i}`}>
          <span class=${methodClass(methodOf(r))}>${methodOf(r) === '*' ? 'ANY' : methodOf(r)}</span>
          <span class="route-main">
            <span class="route-path mono">${ctx.info.basePath && ctx.info.basePath !== '/' && html`<span class="faint">${ctx.info.basePath}</span>`}<${PathText} p=${r.path} /></span>
            <span class="route-sub">${r.id || 'unnamed'}${r.description && html` · ${r.description}`}${r.disabled && ' · disabled'}${ctx.docs.length > 1 ? ' · ' + d.name : ''}</span>
          </span>
          <span class="route-meta">
            ${controlTags(r).map((t) => html`<span class="tag">${t}</span>`)}
            <span class="statuses">${(r.responses || []).slice(0, 4).map((x) => html`<span class=${'status-chip s' + String(statusOf(x))[0]}>${statusOf(x)}</span>`)}</span>
          </span>
          <${Icon} name="right" size=${16} />
        </a></li>`)}</ul>`}
  </div>`
}

// ---------- one response ----------

const BODY_TYPES = [['json', 'JSON'], ['text', 'Text'], ['html', 'HTML'], ['xml', 'XML'], ['file', 'File'], ['redirect', 'Redirect'], ['base64', 'Binary'], ['body', 'Other'], ['none', 'Empty']]
const BODY_KEYS = ['json', 'text', 'html', 'xml', 'body', 'base64', 'file', 'redirect']

export function bodyType(r) {
  for (const t of ['redirect', 'file', 'json', 'text', 'html', 'xml', 'body', 'base64']) if (r[t] !== undefined) return t
  return 'none'
}

const STARTERS = { json: { message: 'Hello {{ name }}' }, text: 'Hello {{ name }}', html: '<h1>Hello {{ name }}</h1>\n', xml: '<?xml version="1.0"?>\n<hello name="{{ name }}"/>\n', body: '', base64: '', file: '', redirect: 'https://example.com' }

function Section({ title, count, open, children }) {
  return html`<details class="section" open=${open}>
    <summary><${Icon} name="right" size=${14} /><span>${title}</span>${count ? html`<span class="count">${count}</span>` : ''}</summary>
    <div class="section-body">${children}</div>
  </details>`
}

function readBase64(file) {
  return new Promise((resolve) => {
    const r = new FileReader()
    r.onload = () => resolve(String(r.result).replace(/^data:[^,]*,/, ''))
    r.readAsDataURL(file)
  })
}

export function ResponseEditor({ resp, onChange, ctx, strategy, templates, context, setValid, conditions = true, base }) {
  const type = bodyType(resp)
  const baseType = base ? bodyType(base) : 'none'
  const set = (k, v) => onChange({ ...resp, [k]: isEmpty(v) && k !== 'json' ? undefined : v })
  const setType = (t) => {
    const next = { ...resp }
    for (const k of BODY_KEYS) delete next[k]
    delete next.download; delete next.filename
    if (t !== 'none') next[t] = clone(STARTERS[t])
    setValid(true)
    onChange(next)
  }
  const status = resp.status ?? (type === 'redirect' ? 302 : '')
  const shownStatus = status || base?.status || (baseType === 'redirect' ? 302 : 200)
  return html`<div class="response">
    <div class="row">
      <${Field} label="Status" hint=${statusText(shownStatus)}>
        <${Combo} value=${status} onInput=${(v) => set('status', v === '' ? undefined : Number(v) || v)} options=${STATUS.map(([c, t]) => [c, String(c), t])} placeholder=${String(base?.status || (type === 'redirect' ? 302 : 200))} mono /><//>
      <${Field} label="Name" hint="optional"><${Input} value=${resp.name} onInput=${(v) => set('name', v)} placeholder="found" /><//>
      ${strategy === 'random' && html`<${Field} label="Weight"><${NumberInput} value=${resp.weight} onChange=${(v) => set('weight', v)} min="1" placeholder="1" /><//>`}
      ${templates.length > 0 && html`<${Field} label="Start from template"><${Select} value=${resp.use || ''} options=${[['', 'None'], ...templates]} onChange=${(v) => set('use', v)} /><//>`}
    </div>

    ${conditions && strategy !== 'sequence' && strategy !== 'random' && html`<div class="block">
      <div class="block-title"><${Icon} name="filter" size=${15} />Answer with this response</div>
      <${ConditionsEditor} value=${resp.when} onChange=${(v) => set('when', v)} params=${context.params} empty="Always: no conditions. The first response without conditions is the fallback." />
    </div>`}

    <div class="block">
      <div class="block-title"><${Icon} name="code" size=${15} />Body</div>
      <${Segmented} value=${type} options=${base ? BODY_TYPES.map(([k, l]) => [k, k === 'none' ? 'From template' : l]) : BODY_TYPES} onChange=${setType} />
      <div class="body-editor">
        ${type === 'json' && html`<${JsonValue} value=${resp.json} onChange=${(v) => set('json', v)} onValid=${setValid} allowEmpty=${false} context=${context} minLines=${8} />
          <p class="field-help">Strings can hold templates. <code>"{{= .params.id }}"</code> inserts a raw JSON value instead of text.</p>`}
        ${['text', 'html', 'xml', 'body'].includes(type) && html`<${Code} value=${resp[type]} onChange=${(v) => onChange({ ...resp, [type]: v })} lang=${type === 'body' ? 'text' : type} context=${context} minLines=${8} label=${type === 'body' ? 'RAW' : undefined} />`}
        ${type === 'base64' && html`<${Code} value=${resp.base64} onChange=${(v) => onChange({ ...resp, base64: v.replace(/\s+/g, '') })} lang="text" toolbar=${true} label="BASE64" minLines=${4}
            extraActions=${html`<label class="chip-btn"><${Icon} name="upload" size=${14} />Load a file<input type="file" hidden onChange=${async (e) => { const f = e.target.files[0]; if (f) onChange({ ...resp, base64: await readBase64(f), contentType: resp.contentType || f.type || undefined }); e.target.value = '' }} /></label>`} />`}
        ${type === 'file' && html`<${FilePicker} value=${resp.file} onChange=${(v) => set('file', v)} ctx=${ctx} />
          <div class="row">
            <${Field} label="Download as" hint="optional"><${Input} value=${resp.filename} onInput=${(v) => set('filename', v)} placeholder="report.csv" /><//>
          </div>
          <${Toggle} checked=${resp.download} onChange=${(v) => set('download', v)} label="Send as a download" help="Content-Disposition: attachment" />`}
        ${type === 'redirect' && html`<${Field} label="Send the client to" help="Templates work: /users/{{ .params.id }}"><${Input} value=${resp.redirect} onInput=${(v) => set('redirect', v)} placeholder="https://example.com" mono /><//>`}
        ${type === 'none' && (baseType !== 'none' ? html`<p class="hint-text">Uses the body of the <code>${resp.use}</code> template (${BODY_TYPES.find(([k]) => k === baseType)[1]}). Pick a type to write a different one.</p>`
          : html`<p class="hint-text">No body. Handy with 204 No Content.</p>`)}
      </div>
      ${!['none', 'redirect'].includes(type) && html`<div class="row">
        <${Field} label="Content-Type" hint=${type === 'file' ? 'from the extension if empty' : 'optional'}>
          <${Combo} value=${resp.contentType} onInput=${(v) => set('contentType', v)} options=${CONTENT_TYPES} placeholder=${{ json: 'application/json', text: 'text/plain; charset=utf-8', html: 'text/html; charset=utf-8', xml: 'application/xml' }[type] || 'application/octet-stream'} mono /><//>
        <${Field} label="Delay" hint="this response only"><${NumberInput} value=${resp.delay} onChange=${(v) => set('delay', v)} min="0" placeholder="route's" suffix="ms" /><//>
      </div>`}
      ${['json', 'text', 'html', 'xml', 'body'].includes(type) && html`<${Toggle} checked=${resp.noTemplate} onChange=${(v) => set('noTemplate', v)} label="Send the body exactly as written" help="no templating, for text that contains {{ }}" />`}
    </div>

    <${Section} title="Headers" count=${Object.keys(resp.headers || {}).length} open=${!isEmpty(resp.headers)}>
      <${HeadersEditor} value=${resp.headers} onChange=${(v) => set('headers', v)} /><//>
    <${Section} title="Cookies" count=${(resp.cookies || []).length} open=${!isEmpty(resp.cookies)}>
      <${CookiesEditor} value=${resp.cookies} onChange=${(v) => set('cookies', v)} /><//>
    <${Section} title="Webhooks" count=${(resp.webhooks || []).length} open=${!isEmpty(resp.webhooks)}>
      <${WebhooksEditor} value=${resp.webhooks} onChange=${(v) => set('webhooks', v)} context=${context} /><//>
  </div>`
}

// ---------- route editor ----------

const STRATEGIES = [['first', 'First that fits'], ['sequence', 'In turn'], ['random', 'At random']]
const STRATEGY_HELP = {
  first: 'Each request gets the first response whose conditions pass.',
  sequence: 'Each request gets the next response, then it starts over: good for flaky endpoints.',
  random: 'Each request gets a response picked at random, by weight.',
}

function tidyRoute(route) {
  const r = prune(clone(route), ['id', 'description', 'strategy', 'disabled', 'delay', 'jitter', 'match', 'validate', 'auth', 'rateLimit', 'chaos'])
  if (r.method === 'GET') delete r.method
  if (r.strategy === 'first') delete r.strategy
  r.responses = (r.responses || []).map((x) => prune(x, ['name', 'status', 'contentType', 'delay', 'use', 'weight', 'headers', 'when', 'cookies', 'download', 'filename', 'noTemplate']))
  if (!r.responses.length) delete r.responses
  return r
}

export function useValidity() {
  const [invalid, setInvalid] = useState({})
  return [Object.values(invalid).some(Boolean), (key) => (ok) => setInvalid((s) => (s[key] === !ok ? s : { ...s, [key]: !ok }))]
}

export function SaveBar({ dirty, bad, busy, onSave, onDiscard, extra }) {
  return html`<div class=${cx('save-bar', dirty && 'dirty')}>
    <span class="save-state">${bad ? html`<${Icon} name="alert" size=${16} />Fix the errors above to save` : dirty ? html`<i class="dot warn"></i>Unsaved changes` : html`<${Icon} name="check" size=${16} />Saved`}</span>
    ${extra}
    <span class="spacer"></span>
    ${dirty && onDiscard && html`<button class="ghost" onClick=${onDiscard}>Discard</button>`}
    <button onClick=${onSave} disabled=${bad || busy || !dirty}>${busy ? 'Saving…' : 'Save'}</button>
  </div>`
}

export function RouteEditor({ ctx, fileIndex, idx }) {
  const d = ctx.docs.find((x) => x.index === Number(fileIndex))
  const isNew = idx === 'new'
  const original = d && (isNew ? { method: 'GET', path: '/hello', responses: [{ status: 200, json: { message: 'Hello {{ name }}' } }] } : (d.doc.routes || [])[Number(idx)])
  const [route, setRoute] = useState(() => clone(original))
  const [mode, setMode] = useState('form')
  const [tab, setTab] = useState(0)
  const [bad, validity] = useValidity()
  const [copied, setCopied] = useState(false)
  const [trying, setTrying] = useState(false)
  useEffect(() => { if (copied) { const t = setTimeout(() => setCopied(false), 1500); return () => clearTimeout(t) } }, [copied])
  if (!d || !original) return html`<div class="page"><${Empty} icon="alert" title="This route no longer exists"><a href="#/routes">Back to routes</a><//></div>`

  const set = (k, v) => setRoute({ ...route, [k]: isEmpty(v) && !['path', 'responses'].includes(k) ? undefined : v })
  const responses = route.responses || []
  const cur = Math.min(tab, Math.max(responses.length - 1, 0))
  const setResp = (i, r) => set('responses', responses.map((x, j) => (j === i ? r : x)))
  const move = (i, dir) => {
    const j = i + dir
    if (j < 0 || j >= responses.length) return
    const next = responses.slice()
    ;[next[i], next[j]] = [next[j], next[i]]
    set('responses', next)
    setTab(j)
  }
  const tplMap = Object.assign({}, ...ctx.docs.map((x) => x.doc.templates || {}))
  const templates = Object.keys(tplMap)
  const context = { params: pathParams(route.path), partials: ctx.docs.flatMap((x) => Object.keys(x.doc.partials || {})) }
  const tidy = tidyRoute(route)
  const dirty = isNew || !same(tidy, tidyRoute(original))
  const method = methodOf(route)

  const save = async () => {
    const doc = clone(d.doc)
    doc.routes = doc.routes || []
    if (isNew) doc.routes.push(tidy)
    else doc.routes[Number(idx)] = tidy
    if (await ctx.save(d.index, doc)) go(`#/routes/${d.index}/${isNew ? doc.routes.length - 1 : idx}`)
  }
  const remove = async () => {
    if (!confirm(`Delete ${method} ${route.path}? This removes it from ${d.name}.`)) return
    const doc = clone(d.doc)
    doc.routes.splice(Number(idx), 1)
    if (!doc.routes.length) delete doc.routes
    if (await ctx.save(d.index, doc)) go('#/routes')
  }
  const example = route.path.replace(/:([A-Za-z0-9_]+)|\{([^}]+)\}/g, '1').replace(/\*\*?/g, 'x')
  const curl = `curl -i ${method === 'GET' || method === '*' ? '' : '-X ' + method + ' '}'${ctx.mockURL}${example}'`

  return html`<div class="page has-save-bar">
    <${PageHeader} back=${['#/routes', 'Routes']}
      title=${html`<span class=${methodClass(method)}>${method === '*' ? 'ANY' : method}</span> <span class="mono"><${PathText} p=${route.path} /></span>`}
      actions=${html`<${Segmented} size="small" value=${mode} options=${[['form', 'Form'], ['json', 'JSON']]} onChange=${setMode} />
        ${!isNew && html`<button class="try-btn" onClick=${() => setTrying(true)} title="Send a request to this route"><${Icon} name="play" size=${16} />Try it</button>`}
        ${!isNew && html`<button class="ghost danger" onClick=${remove}><${Icon} name="trash" size=${16} />Delete</button>`}`} />
    ${trying && html`<${TryModal} route=${original} ctx=${ctx} dirty=${dirty} onClose=${() => setTrying(false)} />`}

    ${mode === 'json' ? html`<${Card} title="Route as JSON" description="Exactly what goes in the file. Changes here show in the form too.">
        <${JsonValue} value=${route} onChange=${(v) => v && setRoute(v)} onValid=${validity('json')} allowEmpty=${false} minLines=${20} maxLines=${60} context=${context} /><//>`
    : html`
      <${Card} title="Request" icon="routes" description="Which requests this route answers.">
        <div class="field">
          <span class="field-label"><span>Method</span></span>
          <${Segmented} value=${method} options=${METHODS.map((m) => [m, m === '*' ? 'Any' : m])} onChange=${(v) => set('method', v)} />
        </div>
        <div class="row">
          <${Field} label="Path" class="grow" help=${context.params.length ? html`Parameters: ${context.params.map((p) => html`<code>${p}</code> `)}` : 'Use :id or {id} for parameters, * for one segment, ** for the rest.'}>
            <div class="affix prefix">${ctx.info.basePath && ctx.info.basePath !== '/' && html`<span>${ctx.info.basePath}</span>`}<input class="mono" value=${route.path} placeholder="/users/:id" spellcheck="false" onInput=${(e) => set('path', e.target.value)} /></div><//>
          <${Field} label="Name" hint="optional"><${Input} value=${route.id} onInput=${(v) => set('id', v)} placeholder="get-user" mono /><//>
        </div>
        <${Field} label="Description" hint="optional"><${Input} value=${route.description} onInput=${(v) => set('description', v)} placeholder="What this route is for" /><//>
        <${Toggle} checked=${!route.disabled} onChange=${(v) => set('disabled', !v)} label="Enabled" help="disabled routes are skipped" />
      <//>

      <${Card} title="Responses" icon="code" description=${STRATEGY_HELP[route.strategy || 'first']}
        actions=${html`<${Segmented} size="small" value=${route.strategy || 'first'} options=${STRATEGIES} onChange=${(v) => set('strategy', v)} />`}>
        <div class="resp-tabs" role="tablist">
          ${responses.map((r, i) => {
            const st = r.status || tplMap[r.use]?.status || (r.redirect !== undefined ? 302 : 200)
            return html`<button role="tab" aria-selected=${i === cur} class=${cx('resp-tab', i === cur && 'on')} onClick=${() => setTab(i)}>
              <span class=${'status-chip s' + String(st)[0]}>${st}</span><span>${r.name || r.use || (r.when ? 'when …' : i === responses.length - 1 && responses.length > 1 ? 'fallback' : 'response')}</span></button>`
          })}
          <button class="resp-tab add" onClick=${() => { set('responses', [...responses, { status: 200, json: {} }]); setTab(responses.length) }}><${Icon} name="plus" size=${15} />Add</button>
        </div>
        ${responses.length ? html`
          <div class="resp-tools">
            <span class="muted">Response ${cur + 1} of ${responses.length}</span>
            <span class="spacer"></span>
            <button class="icon-btn" title="Move earlier" disabled=${cur === 0} onClick=${() => move(cur, -1)}><${Icon} name="up" size=${16} /></button>
            <button class="icon-btn" title="Move later" disabled=${cur === responses.length - 1} onClick=${() => move(cur, 1)}><${Icon} name="down" size=${16} /></button>
            <button class="icon-btn" title="Duplicate" onClick=${() => { set('responses', [...responses.slice(0, cur + 1), clone(responses[cur]), ...responses.slice(cur + 1)]); setTab(cur + 1) }}><${Icon} name="copy" size=${16} /></button>
            <button class="icon-btn danger" title="Remove" onClick=${() => { validity('r' + cur)(true); set('responses', responses.filter((_, j) => j !== cur)); setTab(Math.max(cur - 1, 0)) }}><${Icon} name="trash" size=${16} /></button>
          </div>
          <${ResponseEditor} key=${cur + ':' + responses.length} resp=${responses[cur]} onChange=${(r) => setResp(cur, r)} ctx=${ctx}
            strategy=${route.strategy} templates=${templates} context=${context} setValid=${validity('r' + cur)} base=${tplMap[responses[cur].use]} />`
        : html`<${Empty} icon="code" title="No responses">Requests that reach this route get an empty 200. Add a response to answer them.<//>`}
      <//>

      <h2 class="section-title">Controls <small>Turn on what this route needs. Server-wide settings apply unless you change them here.</small></h2>
      <div class="controls">
        <${ControlCard} icon="filter" title="Match only when" summary=${describeMatch(route.match)} on=${!!route.match} onToggle=${(on) => set('match', on ? { query: {} } : undefined)} offLabel="Any request to this path">
          <${ConditionsEditor} value=${route.match} onChange=${(v) => setRoute({ ...route, match: v || {} })} params=${context.params}
            empty="Add conditions so this route answers only some requests; the others fall through to the next route." /><//>
        <${ControlCard} icon="validate" title="Validate requests" summary=${describeValidate(route.validate)} on=${!!route.validate} onToggle=${(on) => set('validate', on ? { rules: { name: 'required|string|min:3|max:60' } } : undefined)} offLabel="Accepts any request">
          <${ValidateEditor} value=${route.validate} onChange=${(v) => setRoute({ ...route, validate: v })} ctx=${ctx} setValid=${validity('validate')} params=${context.params} /><//>
        <${ControlCard} icon="shield" title="Authentication" summary=${describeAuth(route.auth)} on=${!!route.auth} onToggle=${(on) => set('auth', on ? { type: 'bearer' } : undefined)}
          offLabel=${ctx.server.auth ? 'Uses the server’s: ' + describeAuth(ctx.server.auth) : 'Anyone can call it'}>
          <${AuthEditor} value=${route.auth} onChange=${(v) => setRoute({ ...route, auth: v })} allowPublic /><//>
        <${ControlCard} icon="timer" title="Delay" summary=${describeDelay(route.delay, route.jitter)} on=${route.delay !== undefined || route.jitter !== undefined}
          onToggle=${(on) => setRoute({ ...route, delay: on ? 300 : undefined, jitter: undefined })} offLabel=${ctx.server.delay || ctx.server.jitter ? 'Uses the server’s: ' + describeDelay(ctx.server.delay, ctx.server.jitter) : 'Answers right away'}>
          <${DelayEditor} delay=${route.delay} jitter=${route.jitter} onChange=${(delay, jitter) => setRoute({ ...route, delay: delay ?? 0, jitter })} /><//>
        <${ControlCard} icon="gauge" title="Rate limit" summary=${describeRate(route.rateLimit)} on=${!!route.rateLimit} onToggle=${(on) => set('rateLimit', on ? { limit: 10, window: '1m' } : undefined)}
          offLabel=${ctx.server.rateLimit ? 'Uses the server’s: ' + describeRate(ctx.server.rateLimit) : 'No limit'}>
          <${RateLimitEditor} value=${route.rateLimit} onChange=${(v) => setRoute({ ...route, rateLimit: v })} /><//>
        <${ControlCard} icon="zap" title="Chaos" summary=${describeChaos(route.chaos)} on=${!!route.chaos} onToggle=${(on) => set('chaos', on ? { errorRate: 0.2 } : undefined)}
          offLabel=${ctx.server.chaos ? 'Uses the server’s: ' + describeChaos(ctx.server.chaos) : 'Never fails on purpose'}>
          <${ChaosEditor} value=${route.chaos} onChange=${(v) => setRoute({ ...route, chaos: v })} /><//>
      </div>`}

    <${SaveBar} dirty=${dirty} bad=${bad} busy=${ctx.busy} onSave=${save} onDiscard=${isNew ? null : () => setRoute(clone(original))}
      extra=${html`<button class="ghost try" title=${curl} onClick=${() => { navigator.clipboard?.writeText(curl); setCopied(true) }}><${Icon} name=${copied ? 'check' : 'copy'} size=${16} />${copied ? 'Copied' : 'Copy curl'}</button>`} />
  </div>`
}
