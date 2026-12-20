// Templates & partials, resources, data files, server settings and history.
import { useState, useEffect, useCallback } from 'preact/hooks'
import { html, cx, clone, same, go, prune, isEmpty, methodClass, bytes, pretty, Icon, PathText } from './lib.js'
import { Field, Input, NumberInput, Select, Segmented, Toggle, Combo, Chips, ControlCard, Card, Empty, PageHeader } from './ui.js'
import { Code, JsonValue } from './editor.js'
import {
  METHODS, AuthEditor, describeAuth, RateLimitEditor, describeRate, ChaosEditor, describeChaos, DelayEditor, describeDelay,
  HeadersEditor, FilePicker, CorsEditor, ErrorsEditor, ProxyEditor,
} from './controls.js'
import { ResponseEditor, SaveBar, useValidity } from './routes.js'

// ---------- templates & partials ----------

export function TemplatesView({ ctx }) {
  return html`<div class="page has-save-bar">
    <${PageHeader} title="Templates & partials"
      description=${html`Templates are named responses a route can start from. Partials are snippets you drop into any body with <code>{{ template "name" . }}</code>.`} />
    ${ctx.docs.map((d) => html`<${DocTemplates} key=${d.index + d.hash} ctx=${ctx} d=${d} />`)}
  </div>`
}

function DocTemplates({ ctx, d }) {
  const initial = () => ({ templates: Object.entries(clone(d.doc.templates) || {}), partials: Object.entries(d.doc.partials || {}) })
  const [state, setState] = useState(initial)
  const [tab, setTab] = useState(0)
  const [bad, validity] = useValidity()
  const toDoc = (s) => prune({ templates: Object.fromEntries(s.templates.filter(([n]) => n.trim())), partials: Object.fromEntries(s.partials.filter(([n]) => n.trim())) })
  const dirty = !same(toDoc(state), toDoc(initial()))
  const cur = Math.min(tab, Math.max(state.templates.length - 1, 0))
  const setT = (i, name, resp) => setState({ ...state, templates: state.templates.map((x, j) => (j === i ? [name, resp] : x)) })
  const setP = (i, name, text) => setState({ ...state, partials: state.partials.map((x, j) => (j === i ? [name, text] : x)) })
  const partialNames = state.partials.map(([n]) => n)
  const context = { params: ['id'], partials: partialNames }
  const save = () => {
    const doc = clone(d.doc)
    const out = toDoc(state)
    doc.templates = out.templates
    doc.partials = out.partials
    ctx.save(d.index, prune(doc, ['templates', 'partials']))
  }
  return html`
    ${ctx.docs.length > 1 && html`<h2 class="section-title">${d.name}</h2>`}
    <${Card} title="Response templates" icon="templates" description="A route's response picks one under “Start from template” and changes only what differs.">
      ${state.templates.length ? html`
        <div class="resp-tabs">
          ${state.templates.map(([name, r], i) => html`<button class=${cx('resp-tab', i === cur && 'on')} onClick=${() => setTab(i)}>
            <span class=${'status-chip s' + String(r.status || 200)[0]}>${r.status || 200}</span><span class="mono">${name || 'unnamed'}</span></button>`)}
          <button class="resp-tab add" onClick=${() => { setState({ ...state, templates: [...state.templates, ['template' + (state.templates.length + 1), { status: 200, json: {} }]] }); setTab(state.templates.length) }}><${Icon} name="plus" size=${15} />Add</button>
        </div>
        <div class="row">
          <${Field} label="Template name" class="grow"><${Input} value=${state.templates[cur][0]} onInput=${(v) => setT(cur, v, state.templates[cur][1])} mono /><//>
          <div class="field end"><button class="ghost danger" onClick=${() => { setState({ ...state, templates: state.templates.filter((_, j) => j !== cur) }); setTab(Math.max(cur - 1, 0)) }}><${Icon} name="trash" size=${16} />Remove</button></div>
        </div>
        <${ResponseEditor} key=${cur} resp=${state.templates[cur][1]} onChange=${(r) => setT(cur, state.templates[cur][0], r)} ctx=${ctx}
          templates=${state.templates.map(([n]) => n).filter((n, i) => i !== cur)} context=${context} setValid=${validity('t' + cur)} conditions=${false} />`
      : html`<${Empty} icon="templates" title="No templates yet">
          <p>Make one for answers you repeat, like a 404 or a validation error.</p>
          <button class="ghost" onClick=${() => setState({ ...state, templates: [['notFound', { status: 404, json: { error: 'not_found', message: 'No {{ .params.id }}' } }]] })}><${Icon} name="plus" size=${16} />Add a notFound template</button><//>`}
    <//>
    <${Card} title="Partials" icon="code" description=${html`Reusable pieces of text. Use one in any body as <code>{{ template "name" . }}</code>.`}>
      <div class="stack">
        ${state.partials.map(([name, text], i) => html`<div class="sub-card">
          <div class="row">
            <${Field} label="Name" class="grow"><${Input} value=${name} onInput=${(v) => setP(i, v, text)} mono /><//>
            <div class="field end"><button class="ghost danger" onClick=${() => setState({ ...state, partials: state.partials.filter((_, j) => j !== i) })}><${Icon} name="trash" size=${16} />Remove</button></div>
          </div>
          <${Code} value=${text} onChange=${(v) => setP(i, name, v)} lang=${/^\s*[[{]/.test(text) ? 'json' : /^\s*</.test(text) ? 'html' : 'text'} minLines=${3} context=${context} />
        </div>`)}
        <button class="add-btn" onClick=${() => setState({ ...state, partials: [...state.partials, ['partial' + (state.partials.length + 1), '{"id": "{{ uuid }}", "name": "{{ name }}"}']] })}><${Icon} name="plus" size=${16} />Add partial</button>
      </div>
    <//>
    <${SaveBar} dirty=${dirty} bad=${bad} busy=${ctx.busy} onSave=${save} onDiscard=${() => setState(initial())} />`
}

// ---------- resources ----------

export function ResourcesView({ ctx }) {
  const items = []
  ctx.docs.forEach((d) => (d.doc.resources || []).forEach((r, i) => items.push({ d, r, i })))
  const reset = async () => {
    const r = await ctx.call('/resources/reset', { method: 'POST' })
    if (r) ctx.toast(`Reset ${r.reset} resource${r.reset === 1 ? '' : 's'} to the seed data`)
  }
  const add = () => go(`#/resources/${ctx.docs[0].index}/new`)
  return html`<div class="page">
    <${PageHeader} title="Resources" count=${items.length}
      description="Collections with create, read, update and delete, kept in memory and seeded from data you choose."
      actions=${html`${items.length > 0 && html`<button class="ghost" onClick=${reset}><${Icon} name="refresh" size=${16} />Reset all data</button>`}
        <button onClick=${add}><${Icon} name="plus" size=${16} />New resource</button>`} />
    ${!items.length ? html`<${Empty} icon="resources" title="No resources yet">
        <p>A resource gives you a working REST collection, like <code>/todos</code>, in one step.</p>
        <button onClick=${add}><${Icon} name="plus" size=${16} />Create a resource</button><//>`
      : html`<ul class="route-list">${items.map(({ d, r, i }) => html`<li>
        <a class=${cx('route-item', r.disabled && 'off')} href=${`#/resources/${d.index}/${i}`}>
          <span class="res-icon"><${Icon} name="resources" size=${18} /></span>
          <span class="route-main">
            <span class="route-path mono">${ctx.info.basePath !== '/' && html`<span class="faint">${ctx.info.basePath}</span>`}${r.path}</span>
            <span class="route-sub">${r.name} · ${r.seedFile ? 'seeded from ' + r.seedFile : Array.isArray(r.seed) ? r.seed.length + ' seed item' + (r.seed.length === 1 ? '' : 's') : 'starts empty'}</span>
          </span>
          <span class="route-meta">${['GET', 'POST', 'PUT', 'PATCH', 'DELETE'].map((m) => html`<span class=${methodClass(m) + ' tiny'}>${m}</span>`)}</span>
          <${Icon} name="right" size=${16} />
        </a></li>`)}</ul>`}
  </div>`
}

function tidyResource(r) {
  return prune(clone(r), ['idField', 'idType', 'seed', 'seedFile', 'envelope', 'disabled', 'delay', 'jitter', 'auth', 'rateLimit', 'chaos'])
}

export function ResourceEditor({ ctx, fileIndex, idx }) {
  const d = ctx.docs.find((x) => x.index === Number(fileIndex))
  const isNew = idx === 'new'
  const original = d && (isNew ? { name: 'items', path: '/items', seed: [{ id: 1, name: 'First item' }] } : (d.doc.resources || [])[Number(idx)])
  const [res, setRes] = useState(() => clone(original))
  const [seedMode, setSeedMode] = useState(original?.seedFile !== undefined ? 'file' : 'inline')
  const [bad, validity] = useValidity()
  if (!d || !original) return html`<div class="page"><${Empty} icon="alert" title="This resource no longer exists"><a href="#/resources">Back to resources</a><//></div>`
  const set = (k, v) => setRes({ ...res, [k]: isEmpty(v) && !['name', 'path'].includes(k) ? undefined : v })
  const tidy = tidyResource(res)
  const dirty = isNew || !same(tidy, tidyResource(original))
  const base = ctx.mockURL + res.path
  const save = async () => {
    const doc = clone(d.doc)
    doc.resources = doc.resources || []
    if (isNew) doc.resources.push(tidy)
    else doc.resources[Number(idx)] = tidy
    if (await ctx.save(d.index, doc)) go(`#/resources/${d.index}/${isNew ? doc.resources.length - 1 : idx}`)
  }
  const remove = async () => {
    if (!confirm(`Delete the ${res.name} resource from ${d.name}?`)) return
    const doc = clone(d.doc)
    doc.resources.splice(Number(idx), 1)
    if (await ctx.save(d.index, prune(doc, ['resources']))) go('#/resources')
  }
  const reset = async () => {
    const r = await ctx.call('/resources/reset?name=' + encodeURIComponent(original.name), { method: 'POST' })
    if (r) ctx.toast(`${original.name} is back to its seed data`)
  }
  const idf = res.idField || 'id'
  const endpoints = [['GET', '', 'list, with filters, sorting and paging'], ['POST', '', 'create; the id is set for you'], ['GET', `/:${idf}`, 'read one'],
    ['PUT', `/:${idf}`, 'replace one'], ['PATCH', `/:${idf}`, 'change some fields'], ['DELETE', `/:${idf}`, 'delete one']]
  return html`<div class="page has-save-bar">
    <${PageHeader} back=${['#/resources', 'Resources']} title=${html`<span class="mono">${res.path || '/'}</span>`}
      actions=${!isNew && html`<button class="ghost" onClick=${reset}><${Icon} name="refresh" size=${16} />Reset data</button>
        <a class="button ghost" href=${base} target="_blank" rel="noopener"><${Icon} name="external" size=${16} />Open</a>
        <button class="ghost danger" onClick=${remove}><${Icon} name="trash" size=${16} />Delete</button>`} />
    <${Card} title="Collection" icon="resources">
      <div class="row">
        <${Field} label="Name"><${Input} value=${res.name} onInput=${(v) => set('name', v)} placeholder="todos" mono /><//>
        <${Field} label="Path" class="grow"><div class="affix prefix">${ctx.info.basePath !== '/' && html`<span>${ctx.info.basePath}</span>`}<input class="mono" value=${res.path} placeholder="/todos" onInput=${(e) => set('path', e.target.value)} /></div><//>
      </div>
      <div class="row">
        <${Field} label="ID field"><${Input} value=${res.idField} onInput=${(v) => set('idField', v)} placeholder="id" mono /><//>
        <${Field} label="New IDs are"><${Segmented} value=${res.idType || ''} options=${[['', 'Like the seed'], ['int', 'Numbers'], ['uuid', 'UUIDs']]} onChange=${(v) => set('idType', v)} /><//>
      </div>
      <${Toggle} checked=${res.envelope} onChange=${(v) => set('envelope', v)} label="Wrap lists as { data, meta }" help="meta holds the total and paging" />
      <${Toggle} checked=${!res.disabled} onChange=${(v) => set('disabled', !v)} label="Enabled" />
    <//>
    <${Card} title="Seed data" icon="file" description="What the collection holds at start and after a reset."
      actions=${html`<${Segmented} size="small" value=${seedMode} options=${[['inline', 'In the config'], ['file', 'From a file']]}
        onChange=${(m) => { setSeedMode(m); setRes(m === 'file' ? { ...res, seed: undefined, seedFile: res.seedFile || '' } : { ...res, seedFile: undefined, seed: res.seed || [] }) }} />`}>
      ${seedMode === 'inline' ? html`<${JsonValue} value=${res.seed} onChange=${(v) => set('seed', v)} onValid=${validity('seed')} minLines=${8} label="JSON ARRAY" />`
        : html`<${FilePicker} value=${res.seedFile} onChange=${(v) => set('seedFile', v)} ctx=${ctx} filter=${(p) => p.endsWith('.json')} placeholder="todos.json" />`}
    <//>
    <${Card} title="Endpoints" icon="routes" description=${html`Lists take <code>?field=value</code>, <code>_like</code> / <code>_gte</code> / <code>_ne</code> suffixes, <code>q</code>, <code>_sort=-field</code>, <code>_page</code> and <code>_limit</code>.`}>
      <ul class="endpoint-list">${endpoints.map(([m, p, what]) => html`<li><span class=${methodClass(m)}>${m}</span><span class="mono"><${PathText} p=${res.path + p} /></span><span class="muted">${what}</span></li>`)}</ul>
    <//>
    <h2 class="section-title">Controls</h2>
    <div class="controls">
      <${ControlCard} icon="shield" title="Authentication" summary=${describeAuth(res.auth)} on=${!!res.auth} onToggle=${(on) => set('auth', on ? { type: 'bearer' } : undefined)}
        offLabel=${ctx.server.auth ? 'Uses the server’s: ' + describeAuth(ctx.server.auth) : 'Anyone can call it'}>
        <${AuthEditor} value=${res.auth} onChange=${(v) => setRes({ ...res, auth: v })} allowPublic /><//>
      <${ControlCard} icon="timer" title="Delay" summary=${describeDelay(res.delay, res.jitter)} on=${res.delay !== undefined || res.jitter !== undefined}
        onToggle=${(on) => setRes({ ...res, delay: on ? 300 : undefined, jitter: undefined })} offLabel="Answers right away">
        <${DelayEditor} delay=${res.delay} jitter=${res.jitter} onChange=${(delay, jitter) => setRes({ ...res, delay: delay ?? 0, jitter })} /><//>
      <${ControlCard} icon="gauge" title="Rate limit" summary=${describeRate(res.rateLimit)} on=${!!res.rateLimit} onToggle=${(on) => set('rateLimit', on ? { limit: 10, window: '1m' } : undefined)}>
        <${RateLimitEditor} value=${res.rateLimit} onChange=${(v) => setRes({ ...res, rateLimit: v })} /><//>
      <${ControlCard} icon="zap" title="Chaos" summary=${describeChaos(res.chaos)} on=${!!res.chaos} onToggle=${(on) => set('chaos', on ? { errorRate: 0.2 } : undefined)}>
        <${ChaosEditor} value=${res.chaos} onChange=${(v) => setRes({ ...res, chaos: v })} /><//>
    </div>
    <${SaveBar} dirty=${dirty} bad=${bad} busy=${ctx.busy} onSave=${save} onDiscard=${isNew ? null : () => setRes(clone(original))} />
  </div>`
}

// ---------- data files ----------

export function FilesView({ ctx }) {
  const [drag, setDrag] = useState(false)
  const [busy, setBusy] = useState(false)
  const text = JSON.stringify(ctx.docs.map((d) => d.doc))
  const upload = async (list) => {
    setBusy(true)
    for (const f of list) {
      const exists = ctx.data.files.some((x) => x.path === f.name)
      if (exists && !confirm(`Replace ${f.name}?`)) continue
      await ctx.upload(f.name, f, exists)
    }
    setBusy(false)
  }
  return html`<div class=${cx('page', drag && 'drag')} onDragOver=${(e) => { e.preventDefault(); setDrag(true) }} onDragLeave=${() => setDrag(false)}
      onDrop=${(e) => { e.preventDefault(); setDrag(false); upload([...e.dataTransfer.files]) }}>
    <${PageHeader} title="Data files" count=${ctx.data.files.length}
      description=${html`Files your responses serve, resource seeds and JSON Schemas, in <code>${ctx.data.dir}/</code>. Commit them with the config.`}
      actions=${html`<label class=${cx('button', busy && 'busy')}><${Icon} name="upload" size=${16} />${busy ? 'Uploading…' : 'Upload files'}
        <input type="file" multiple hidden onChange=${(e) => { upload([...e.target.files]); e.target.value = '' }} /></label>`} />
    <div class=${cx('dropzone', drag && 'on')}><${Icon} name="upload" size=${20} />Drop files anywhere on this page to upload them</div>
    ${!ctx.data.files.length ? html`<${Empty} icon="files" title="No files yet">Upload a CSV to serve as a download, a JSON seed for a resource, or a JSON Schema.<//>`
      : html`<ul class="file-list">${ctx.data.files.map((f) => html`<li>
        <${Icon} name="file" size=${18} />
        <span class="route-main"><span class="mono">${f.path}</span><span class="route-sub">${bytes(f.size)} · ${new Date(f.modified).toLocaleString()}${text.includes(JSON.stringify(f.path).slice(1, -1)) ? ' · used in the config' : ''}</span></span>
        <button class="icon-btn" title="Copy the path" onClick=${() => { navigator.clipboard?.writeText(f.path); ctx.toast('Copied ' + f.path) }}><${Icon} name="copy" size=${16} /></button>
      </li>`)}</ul>`}
  </div>`
}

// ---------- server ----------

function tidyServer(s) {
  return prune(clone(s) || {})
}

export function ServerView({ ctx }) {
  const d = ctx.docs.find((x) => x.hasServer) || ctx.docs[0]
  const original = d.doc.server || {}
  const [srv, setSrv] = useState(() => clone(original))
  const [bad, validity] = useValidity()
  const set = (k, v) => setSrv({ ...srv, [k]: isEmpty(v) ? undefined : v })
  const dirty = !same(tidyServer(srv), tidyServer(original))
  const save = () => {
    const doc = clone(d.doc)
    doc.server = tidyServer(srv)
    ctx.save(d.index, prune(doc, ['server']))
  }
  const cors = srv.cors || {}
  const hist = srv.history || {}
  return html`<div class="page has-save-bar">
    <${PageHeader} title="Server" description=${html`Settings for the whole mock API${ctx.docs.length > 1 ? html`, kept in <code>${d.name}</code>` : ''}. Routes and resources can override the behaviour ones.`} />
    <${Card} title="Address" icon="globe" description="Port and host changes need a restart of mockpit run.">
      <div class="row">
        <${Field} label="Port"><${NumberInput} value=${srv.port} onChange=${(v) => set('port', v)} placeholder="4010" /><//>
        <${Field} label="Host"><${Combo} value=${srv.host} onInput=${(v) => set('host', v)} options=${[['127.0.0.1', '127.0.0.1', 'this machine only'], ['0.0.0.0', '0.0.0.0', 'your network too']]} placeholder="127.0.0.1" mono /><//>
        <${Field} label="Base path" help="Put before every route path."><${Input} value=${srv.basePath} onInput=${(v) => set('basePath', v)} placeholder="/api" mono /><//>
      </div>
      <div class="row">
        <${Field} label="Data folder"><${Input} value=${srv.dataDir} onInput=${(v) => set('dataDir', v)} placeholder=".mockpit/data" mono /><//>
        <${Field} label="Largest request body"><${NumberInput} value=${srv.maxBodyBytes} onChange=${(v) => set('maxBodyBytes', v)} placeholder="10485760" suffix="bytes" /><//>
      </div>
    <//>

    <h2 class="section-title">Every route and resource <small>unless they set their own</small></h2>
    <div class="controls">
      <${ControlCard} icon="shield" title="Authentication" summary=${describeAuth(srv.auth)} on=${!!srv.auth} onToggle=${(on) => set('auth', on ? { type: 'bearer', tokens: ['dev-token'] } : undefined)} offLabel="Anyone can call the API">
        <${AuthEditor} value=${srv.auth} onChange=${(v) => setSrv({ ...srv, auth: v })} /><//>
      <${ControlCard} icon="timer" title="Delay" summary=${describeDelay(srv.delay, srv.jitter)} on=${srv.delay !== undefined || srv.jitter !== undefined}
        onToggle=${(on) => setSrv({ ...srv, delay: on ? 200 : undefined, jitter: undefined })} offLabel="Answers right away">
        <${DelayEditor} delay=${srv.delay} jitter=${srv.jitter} onChange=${(delay, jitter) => setSrv({ ...srv, delay: delay ?? 0, jitter })} /><//>
      <${ControlCard} icon="gauge" title="Rate limit" summary=${describeRate(srv.rateLimit)} on=${!!srv.rateLimit} onToggle=${(on) => set('rateLimit', on ? { limit: 100, window: '1m' } : undefined)} offLabel="No limit">
        <${RateLimitEditor} value=${srv.rateLimit} onChange=${(v) => setSrv({ ...srv, rateLimit: v })} /><//>
      <${ControlCard} icon="zap" title="Chaos" summary=${describeChaos(srv.chaos)} on=${!!srv.chaos} onToggle=${(on) => set('chaos', on ? { errorRate: 0.05 } : undefined)} offLabel="Never fails on purpose">
        <${ChaosEditor} value=${srv.chaos} onChange=${(v) => setSrv({ ...srv, chaos: v })} /><//>
      <${ControlCard} icon="globe" title="CORS" summary=${cors.origins?.length ? 'Origins: ' + cors.origins.join(', ') : 'Any origin may call the API'} on=${cors.enabled !== false}
        onToggle=${(on) => set('cors', on ? prune({ ...cors, enabled: undefined }) : { enabled: false })} offLabel="Browsers on other origins are blocked">
        <${CorsEditor} value=${srv.cors} onChange=${(v) => set('cors', v)} /><//>
      <${ControlCard} icon="external" title="Proxy to a real API" summary=${srv.proxy?.target ? 'Unmatched requests go to ' + srv.proxy.target : 'Set the real API’s address'} on=${!!srv.proxy}
        onToggle=${(on) => set('proxy', on ? { target: '' } : undefined)} offLabel="Unmatched requests get 404">
        <${ProxyEditor} value=${srv.proxy} onChange=${(v) => setSrv({ ...srv, proxy: v || { target: '' } })} /><//>
    </div>

    <${Card} title="Headers on every response" icon="headers">
      <${HeadersEditor} value=${srv.headers} onChange=${(v) => set('headers', v)} />
    <//>
    <${Card} title="Error bodies" icon="alert" description="The shape of the errors mockpit writes itself: no match, auth, validation, rate limits, chaos.">
      <${ErrorsEditor} value=${srv.errors} onChange=${(v) => set('errors', v)} context=${{ params: [], partials: [] }} />
    <//>
    <${Card} title="History" icon="history" description="Requests and responses saved in .mockpit/db.sqlite, kept out of git.">
      <${Toggle} checked=${hist.enabled !== false} onChange=${(on) => set('history', prune({ ...hist, enabled: on ? undefined : false }))} label="Save requests" />
      ${hist.enabled !== false && html`<div class="row">
        <${Field} label="Keep the newest"><${NumberInput} value=${hist.keep} onChange=${(v) => set('history', prune({ ...hist, keep: v }))} placeholder="5000" suffix="requests" /><//>
        <${Field} label="Body size kept"><${NumberInput} value=${hist.maxBodyBytes} onChange=${(v) => set('history', prune({ ...hist, maxBodyBytes: v }))} placeholder="65536" suffix="bytes" /><//>
        <${Field} label="Delete after" help="Hourly. run --auto-prune overrides it."><${NumberInput} value=${hist.pruneDays} onChange=${(v) => set('history', prune({ ...hist, pruneDays: v }))} min="1" placeholder="never" suffix="days" /><//>
      </div>`}
    <//>
    <${Card} title="API docs" icon="globe" description=${html`OpenAPI docs at <code>${ctx.info.docs?.path || '/__docs'}</code>. Choose who can read them on the Access page.`}>
      <div class="row">
        <${Field} label="Title"><${Input} value=${srv.docs?.title} onInput=${(v) => set('docs', prune({ ...srv.docs, title: v || undefined }))} placeholder="mockpit API" /><//>
        <${Field} label="Description"><${Input} value=${srv.docs?.description} onInput=${(v) => set('docs', prune({ ...srv.docs, description: v || undefined }))} placeholder="Mock API served by mockpit." /><//>
      </div>
    <//>
    <${Card} title="HTTPS" icon="shield" description="For a server with a domain: mockpit gets free Let's Encrypt certificates and renews them (ports 443 and 80). Needs a restart.">
      <div class="row">
        <${Field} label="Domains"><${Chips} value=${srv.tls?.domains} onChange=${(v) => set('tls', prune({ ...srv.tls, domains: isEmpty(v) ? undefined : v }))} placeholder="mock.example.com" /><//>
        <${Field} label="Email" hint="optional" help="For expiry notices."><${Input} value=${srv.tls?.email} onInput=${(v) => set('tls', prune({ ...srv.tls, email: v || undefined }))} placeholder="you@example.com" /><//>
      </div>
      <div class="row">
        <${Field} label="Or your certificate file" hint="PEM"><${Input} value=${srv.tls?.cert} onInput=${(v) => set('tls', prune({ ...srv.tls, cert: v || undefined }))} placeholder="/etc/ssl/mock.crt" mono /><//>
        <${Field} label="and its key file"><${Input} value=${srv.tls?.key} onInput=${(v) => set('tls', prune({ ...srv.tls, key: v || undefined }))} placeholder="/etc/ssl/mock.key" mono /><//>
      </div>
    <//>
    <${Card} title="Monitoring" icon="history" description=${html`<code>/__health</code> is always on for load balancers. <code>/__metrics</code> serves Prometheus metrics.`}>
      <${Toggle} checked=${srv.metrics?.enabled !== false} onChange=${(on) => set('metrics', prune({ ...srv.metrics, enabled: on ? undefined : false }))} label="Serve /__metrics" />
      ${srv.metrics?.enabled !== false && html`<div class="row"><${Field} label="Scraper token" hint="optional" help="When set, Prometheus sends Authorization: Bearer <token>.">
        <${Input} value=${srv.metrics?.token} onInput=${(v) => set('metrics', prune({ ...srv.metrics, token: v || undefined }))} placeholder="none" mono /><//></div>`}
    <//>
    <${Card} title="Fake data" icon="refresh" description="With a seed, fake values come out the same on every run, which helps tests and screenshots.">
      <div class="row"><${Field} label="Seed"><${NumberInput} value=${srv.fakeSeed} onChange=${(v) => set('fakeSeed', v)} min="0" placeholder="random" /><//></div>
    <//>
    <${SaveBar} dirty=${dirty} bad=${bad} busy=${ctx.busy} onSave=${save} onDiscard=${() => setSrv(clone(original))} />
  </div>`
}

// ---------- history ----------

const STATUS_FILTERS = [['2xx', '2xx', 'success'], ['3xx', '3xx', 'redirects'], ['4xx', '4xx', 'client errors'], ['5xx', '5xx', 'server errors'], ['404', '404', 'no match']]

export function HistoryView({ ctx, id }) {
  const [filters, setFilters] = useState({ method: '', status: '', path: '', route: '' })
  const [rows, setRows] = useState(null)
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
    if (!confirm('Delete all saved requests?')) return
    await ctx.call('/history', { method: 'DELETE' })
    load()
  }
  const f = (k) => (v) => setFilters({ ...filters, [k]: v })
  if (!ctx.info.history) return html`<div class="page"><${PageHeader} title="History" /><${Empty} icon="history" title="History is off">Turn it on under Server › History, or run without <code>--no-history</code>.<//></div>`
  const routeIds = ctx.docs.flatMap((d) => (d.doc.routes || []).map((r) => r.id).filter(Boolean))
  return html`<div class=${cx('page', 'history', id && 'with-detail')}>
    <div class="history-list">
      <${PageHeader} title="History" description="Every request the mock API answered, newest first."
        actions=${html`<${Toggle} checked=${live} onChange=${setLive} label="Live" />
          <button class="ghost danger" onClick=${clear}><${Icon} name="trash" size=${16} />Clear</button>`} />
      <div class="filters">
        <${Select} value=${filters.method} options=${[['', 'Any method'], ...METHODS.slice(0, -1)]} onChange=${f('method')} />
        <${Combo} value=${filters.status} onInput=${f('status')} options=${STATUS_FILTERS} placeholder="Status" mono />
        <div class="search"><${Icon} name="search" size=${16} /><input placeholder="Path contains" value=${filters.path} onInput=${(e) => f('path')(e.target.value)} /></div>
        <${Combo} value=${filters.route} onInput=${f('route')} options=${routeIds} placeholder="Route" mono />
      </div>
      ${rows === null ? html`<p class="muted">Loading…</p>`
        : !rows.length ? html`<${Empty} icon="history" title="No requests yet">Call the mock API at <code>${ctx.mockURL}</code> and they show up here.<//>`
        : html`<ul class="hist-list">${rows.map((r) => html`<li>
          <a class=${cx('hist-item', String(r.id) === id && 'on')} href=${'#/history/' + r.id}>
            <span class=${'status-chip s' + String(r.status)[0]}>${r.status}</span>
            <span class=${methodClass(r.method)}>${r.method}</span>
            <span class="route-main"><span class="mono hist-path">${r.path}${r.query ? html`<span class="faint">?${r.query}</span>` : ''}</span>
              <span class="route-sub">${r.route || kindLabel(r.kind)}${r.response ? ' › ' + r.response : ''}</span></span>
            <span class="hist-meta"><span>${new Date(r.time).toLocaleTimeString()}</span><span>${r.durationMs.toFixed(1)} ms</span></span>
          </a></li>`)}</ul>`}
      ${more && html`<button class="ghost wide" onClick=${older}>Load older</button>`}
    </div>
    ${id && html`<${HistoryDetail} key=${id} ctx=${ctx} id=${id} />`}
  </div>`
}

const kindLabel = (k) => ({ none: 'no match', proxy: 'proxied', cors: 'CORS preflight' }[k] || k)

function Headers({ headers }) {
  const rows = Object.entries(headers || {}).sort()
  if (!rows.length) return html`<p class="muted">None</p>`
  return html`<table class="kv">${rows.map(([k, v]) => html`<tr><td>${k}</td><td class="mono">${v.join(', ')}</td></tr>`)}</table>`
}

function Body({ text, b64, size, truncated, headers }) {
  if (b64) return html`<p class="muted">${bytes(size)} of binary data${truncated ? ' (cut)' : ''}</p>`
  if (!text) return html`<p class="muted">No body</p>`
  const ct = (headers?.['Content-Type'] || headers?.['content-type'] || [''])[0]
  const p = pretty(text)
  const lang = p !== text || /json/.test(ct) ? 'json' : /xml/.test(ct) ? 'xml' : /html/.test(ct) ? 'html' : 'text'
  return html`<${Code} value=${p} lang=${lang} readOnly toolbar=${false} minLines=${2} maxLines=${30} />
    ${truncated && html`<p class="field-help">Cut to the first ${bytes(text.length)} of ${bytes(size)}.</p>`}`
}

function HistoryDetail({ ctx, id }) {
  const [e, setE] = useState(null)
  const [tab, setTab] = useState('response')
  useEffect(() => { ctx.call('/history/' + id).then(setE) }, [id])
  if (!e) return html`<aside class="detail"><p class="muted">Loading…</p></aside>`
  const curl = ['curl -i', e.method !== 'GET' ? '-X ' + e.method : '',
    ...Object.entries(e.requestHeaders || {}).filter(([k]) => !['Host', 'Content-Length', 'Accept-Encoding', 'Connection'].includes(k)).map(([k, v]) => `-H '${k}: ${v.join(', ')}'`),
    e.requestBody && !e.requestBodyBase64 ? `--data '${e.requestBody.replace(/'/g, "'\\''")}'` : '',
    `'${location.protocol}//${location.host}${e.path}${e.query ? '?' + e.query : ''}'`].filter(Boolean).join(' ')
  return html`<aside class="detail">
    <div class="detail-head">
      <a class="back" href="#/history"><${Icon} name="back" size=${16} />History</a>
      <h2><span class=${methodClass(e.method)}>${e.method}</span><span class="mono">${e.path}${e.query ? '?' + e.query : ''}</span></h2>
      <a class="icon-btn" href="#/history" aria-label="Close"><${Icon} name="x" size=${18} /></a>
    </div>
    <div class="meta-chips">
      <span class=${'status-chip s' + String(e.status)[0]}>${e.status}</span>
      <span>${e.route || kindLabel(e.kind)}${e.response ? ' › ' + e.response : ''}</span>
      <span>${e.durationMs.toFixed(1)} ms</span><span>${new Date(e.time).toLocaleString()}</span><span>${e.remoteIp}</span>
    </div>
    <div class="detail-actions">
      <${Segmented} size="small" value=${tab} options=${[['request', 'Request'], ['response', 'Response']]} onChange=${setTab} />
      <button class="ghost small" onClick=${() => { navigator.clipboard?.writeText(curl); ctx.toast('Copied as curl') }}><${Icon} name="copy" size=${15} />Copy as curl</button>
      ${e.route && html`<a class="button ghost small" href=${routeLink(ctx, e.route)}><${Icon} name="routes" size=${15} />Open route</a>`}
    </div>
    ${tab === 'request' ? html`<h4>Headers</h4><${Headers} headers=${e.requestHeaders} />
        <h4>Body</h4><${Body} text=${e.requestBody} b64=${e.requestBodyBase64} size=${e.requestSize} truncated=${e.requestTruncated} headers=${e.requestHeaders} />`
      : html`<h4>Headers</h4><${Headers} headers=${e.responseHeaders} />
        <h4>Body</h4><${Body} text=${e.responseBody} b64=${e.responseBodyBase64} size=${e.responseSize} truncated=${e.responseTruncated} headers=${e.responseHeaders} />`}
  </aside>`
}

function routeLink(ctx, id) {
  for (const d of ctx.docs) {
    const i = (d.doc.routes || []).findIndex((r) => r.id === id)
    if (i >= 0) return `#/routes/${d.index}/${i}`
    const j = (d.doc.resources || []).findIndex((r) => r.name === id)
    if (j >= 0) return `#/resources/${d.index}/${j}`
  }
  return '#/routes'
}
