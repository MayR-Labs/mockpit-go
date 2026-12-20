// The mockpit console: a sidebar (a drawer on small screens) and the pages.
import { render } from 'preact'
import { useState, useEffect } from 'preact/hooks'
import { api, upload, takeToken, setToken } from './api.js'
import { html, cx, useHash, Icon, Mark } from './lib.js'
import { RoutesView, RouteEditor } from './routes.js'
import { TemplatesView, ResourcesView, ResourceEditor, FilesView, ServerView, HistoryView } from './views.js'
import { AccessView } from './access.js'
import './style.css'

function TokenScreen({ onToken }) {
  const [t, setT] = useState('')
  const open = (e) => { e.preventDefault(); if (t.trim()) { setToken(t); onToken() } }
  return html`<div class="center"><div class="lock">
    <${Mark} size=${44} />
    <h1>mockpit console</h1>
    <p class="eyebrow">Made by MLabs</p>
    <p>Open the console link that <code>mockpit run</code> printed in your terminal, or paste its token here.</p>
    <form onSubmit=${open}>
      <input class="mono" placeholder="token" autoFocus value=${t} onInput=${(e) => setT(e.target.value)} />
      <button type="submit">Open</button>
    </form>
  </div></div>`
}

function Sidebar({ ctx, view, open, onClose }) {
  const count = (k) => ctx.docs.reduce((n, d) => n + (Array.isArray(d.doc[k]) ? d.doc[k].length : Object.keys(d.doc[k] || {}).length), 0)
  const nav = [
    ['routes', 'Routes', 'routes', count('routes')],
    ['resources', 'Resources', 'resources', count('resources')],
    ['templates', 'Templates', 'templates', count('templates') + count('partials')],
    ['files', 'Data files', 'files', ctx.data.files.length],
    ['history', 'History', 'history'],
    ['server', 'Server', 'server'],
    ['access', 'Access', 'shield'],
  ]
  const [copied, setCopied] = useState(false)
  const copy = () => { navigator.clipboard?.writeText(ctx.mockURL); setCopied(true); setTimeout(() => setCopied(false), 1500) }
  return html`<aside class=${cx('sidebar', open && 'open')} aria-label="Navigation">
    <div class="side-head">
      <a class="brand" href="#/routes" onClick=${onClose}><${Mark} size=${30} /><span class="brand-name"><span>mockpit</span><small>by MLabs</small></span></a>
      <button class="icon-btn only-mobile" aria-label="Close menu" onClick=${onClose}><${Icon} name="x" size=${20} /></button>
    </div>
    <nav>${nav.map(([k, label, icon, n]) => html`<a class=${cx('nav-item', view === k && 'on')} href=${'#/' + k} onClick=${onClose} aria-current=${view === k ? 'page' : undefined}>
      <${Icon} name=${icon} size=${18} /><span>${label}</span>${n !== undefined && html`<span class="nav-count">${n}</span>`}</a>`)}</nav>
    <div class="side-foot">
      <div class="server-card">
        <div class="server-status"><i class="dot"></i>Serving</div>
        <a class="server-url mono" href=${ctx.mockURL} target="_blank" rel="noopener">${ctx.mockURL.replace(/^https?:\/\//, '')}</a>
        <div class="server-actions">
          <button class="ghost small" onClick=${copy}><${Icon} name=${copied ? 'check' : 'copy'} size=${14} />${copied ? 'Copied' : 'Copy URL'}</button>
          <button class="ghost small" onClick=${ctx.reload} title="Read the files again"><${Icon} name="refresh" size=${14} />Reload</button>
        </div>
      </div>
      <p class="side-meta">${ctx.docs.map((d) => d.name).join(', ')} · ${ctx.info.endpoints.length} endpoints${ctx.info.readOnly ? ' · read-only' : ''}</p>
      ${ctx.info.user && html`<form method="post" action="./logout" class="side-meta">Signed in as <b>${ctx.info.user}</b> · <button class="ghost small" type="submit">Sign out</button></form>`}
      <a class="made-by" href="https://opensource.mlabs.ng" target="_blank" rel="noopener"><span>mockpit v${ctx.info.version.replace(/^v/, '')}</span><span>Made by <b>MLabs</b></span></a>
    </div>
  </aside>`
}

function App() {
  const route = useHash()
  // with team accounts a session cookie stands in for the token
  const [token, setTok] = useState(takeToken() || 'session')
  const [info, setInfo] = useState(null)
  const [docs, setDocs] = useState([])
  const [data, setData] = useState({ dir: '', files: [] })
  const [error, setError] = useState('')
  const [toast, setToast] = useState('')
  const [busy, setBusy] = useState(false)
  const [drawer, setDrawer] = useState(false)

  const call = async (path, opts) => {
    try {
      return await api(path, opts)
    } catch (e) {
      if (e.status === 401 && /sign in/i.test(e.message)) { location.href = './login'; return null }
      if (e.status === 401) setTok(null)
      setError(e.message)
      return null
    }
  }
  const loadData = async () => { const d = await call('/data'); if (d) setData(d) }
  const loadAll = async () => {
    const i = await call('/info')
    if (!i) return
    const ds = await Promise.all(i.files.map((f) => call('/files/' + f.index)))
    if (ds.some((x) => !x)) return
    setInfo(i)
    setDocs(ds.map((x, n) => ({ ...x, ...i.files[n], hash: x.hash })))
    loadData()
  }
  useEffect(() => { if (token) loadAll() }, [token])
  useEffect(() => { if (toast) { const t = setTimeout(() => setToast(''), 2600); return () => clearTimeout(t) } }, [toast])
  useEffect(() => { setDrawer(false); window.scrollTo(0, 0) }, [route[0], route[1], route[2]])

  if (!token) return html`<${TokenScreen} onToken=${() => setTok(takeToken())} />`
  if (!info) return html`<div class="center"><div class="lock"><${Mark} size=${44} />${error ? html`<p class="field-error">${error}</p>` : html`<p class="muted">Connecting…</p>`}</div></div>`

  const ctx = {
    info, docs, busy, call, data, toast: setToast,
    server: (docs.find((d) => d.doc.server) || { doc: {} }).doc.server || {},
    mockURL: `${location.protocol}//${location.host}${info.basePath}`,
    reload: async () => { await call('/reload', { method: 'POST' }); await loadAll(); setToast('Read the files again') },
    upload: async (path, file, overwrite) => {
      try {
        const r = await upload(path, file, overwrite)
        await loadData()
        setToast(`Uploaded ${r.path}`)
        return r
      } catch (e) {
        setError(e.message)
        return null
      }
    },
    save: async (index, doc) => {
      const d = docs.find((x) => x.index === index)
      setBusy(true); setError('')
      try {
        await api('/files/' + index, { method: 'PUT', body: { hash: d.hash, doc } })
        await loadAll()
        setToast(`Saved to ${d.name}. Serving it now.`)
        return true
      } catch (e) {
        setError(e.message)
        if (e.status === 409) await loadAll()
        return false
      } finally { setBusy(false) }
    },
  }
  const [view = 'routes', a, b] = route
  const key = docs.map((d) => d.hash).join()
  return html`<div class=${cx('app', drawer && 'drawer-open')}>
    <header class="topbar only-mobile">
      <button class="icon-btn" aria-label="Open menu" onClick=${() => setDrawer(true)}><${Icon} name="menu" size=${22} /></button>
      <a class="brand" href="#/routes"><${Mark} size=${28} /><span class="brand-name"><span>mockpit</span><small>by MLabs</small></span></a>
      <a class="topbar-live" href=${ctx.mockURL} target="_blank" rel="noopener" aria-label="Open the mock API"><i class="dot"></i></a>
    </header>
    <${Sidebar} ctx=${ctx} view=${view} open=${drawer} onClose=${() => setDrawer(false)} />
    <div class="scrim" onClick=${() => setDrawer(false)}></div>
    <main class="main">
      ${error && html`<div class="banner" role="alert"><${Icon} name="alert" size=${18} /><pre>${error}</pre><button class="icon-btn" aria-label="Dismiss" onClick=${() => setError('')}><${Icon} name="x" size=${16} /></button></div>`}
      ${view === 'routes' && !a && html`<${RoutesView} ctx=${ctx} />`}
      ${view === 'routes' && a && html`<${RouteEditor} key=${a + '/' + b + key} ctx=${ctx} fileIndex=${a} idx=${b} />`}
      ${view === 'resources' && !a && html`<${ResourcesView} ctx=${ctx} />`}
      ${view === 'resources' && a && html`<${ResourceEditor} key=${a + '/' + b + key} ctx=${ctx} fileIndex=${a} idx=${b} />`}
      ${view === 'templates' && html`<${TemplatesView} key=${key} ctx=${ctx} />`}
      ${view === 'files' && html`<${FilesView} ctx=${ctx} />`}
      ${view === 'server' && html`<${ServerView} key=${key} ctx=${ctx} />`}
      ${view === 'history' && html`<${HistoryView} ctx=${ctx} id=${a} />`}
      ${view === 'access' && html`<${AccessView} ctx=${ctx} />`}
    </main>
    ${toast && html`<div class="toast" role="status"><${Icon} name="check" size=${16} />${toast}</div>`}
  </div>`
}

takeToken() // before the first render, so the router never sees #token=
render(html`<${App} />`, document.getElementById('app'))
