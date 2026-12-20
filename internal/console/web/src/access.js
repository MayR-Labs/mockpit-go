// Access: how people sign in to the console, team accounts, and who may
// read the API docs.
import { useState, useEffect } from 'preact/hooks'
import { html } from './lib.js'
import { api } from './api.js'
import { Card, Field, Input, PageHeader, Select } from './ui.js'

export function AccessView({ ctx }) {
  const [a, setA] = useState(null)
  const [user, setUser] = useState({ username: '', password: '' })
  const [docsPw, setDocsPw] = useState('')
  const load = async () => { const r = await ctx.call('/access'); if (r) { setA(r); setDocsPw(r.docs.password || '') } }
  useEffect(() => { load() }, [])
  if (!a) return html`<div class="page"><p class="muted">Loading…</p></div>`
  const ro = a.readOnly

  const setMode = async (mode) => {
    const msg = mode === 'password'
      ? 'Switch to team accounts? The console will ask you to create the first account, then everyone signs in with a username and password, from any machine.'
      : 'Switch back to the token link? The console will only answer this machine again, and signed-in teammates lose access.'
    if (!confirm(msg)) return
    const r = await ctx.call('/access/mode', { method: 'PUT', body: { mode } })
    if (r) location.href = r.next
  }
  const addUser = async (e) => {
    e.preventDefault()
    try {
      await api('/users', { method: 'POST', body: user })
      setUser({ username: '', password: '' }); ctx.toast(`Added ${user.username}`); load()
    } catch (err) { alert(err.message) }
  }
  const resetPw = async (name) => {
    const password = prompt(`New password for ${name} (8+ characters)`)
    if (!password) return
    await ctx.call(`/users/${encodeURIComponent(name)}/password`, { method: 'PUT', body: { password } })
    ctx.toast(`Changed the password of ${name}`)
  }
  const removeUser = async (name) => {
    if (!confirm(`Remove ${name}? They are signed out at once.`)) return
    await ctx.call(`/users/${encodeURIComponent(name)}`, { method: 'DELETE' })
    load()
  }
  const setDocs = async (body) => {
    await ctx.call('/access/docs', { method: 'PUT', body })
    ctx.toast(body.docsPassword !== undefined ? 'Docs password saved: readers with the old one are signed out' : 'Docs access saved')
    load()
  }

  return html`<div class="page">
    <${PageHeader} title="Access" description="Who can open this console and read the API docs." />
    ${ro && html`<p class="muted">mockpit runs with <code>--read-only</code>: the sign-in mode and docs access come from the config file. Accounts and the docs password can still change.</p>`}
    <${Card} title="Console sign-in" icon="shield" description=${a.mode === 'password'
      ? 'Team accounts: everyone signs in with a username and password, from any machine.'
      : 'Token link: only this machine, with the link mockpit run prints. Switch to team accounts to deploy mockpit for a team.'}>
      ${!ro && (a.mode === 'password'
        ? html`<button class="ghost" onClick=${() => setMode('token')}>Switch back to the token link</button>`
        : html`<button onClick=${() => setMode('password')} disabled=${!a.database}>Use team accounts</button>
          ${!a.database && html`<p class="muted">Needs the database: run without --no-history, or with --db.</p>`}`)}
    <//>
    ${a.mode === 'password' && html`<${Card} title="Team accounts" icon="shield" description=${`Signed in as ${a.user}.`}>
      <table class="table"><tbody>${(a.users || []).map((u) => html`<tr>
        <td class="mono">${u.username}</td><td class="muted">since ${new Date(u.created).toLocaleDateString()}</td>
        <td style="text-align:right"><button class="ghost small" onClick=${() => resetPw(u.username)}>Set password</button>
        <button class="ghost small" onClick=${() => removeUser(u.username)} disabled=${u.username === a.user}>Remove</button></td></tr>`)}</tbody></table>
      <form class="row" onSubmit=${addUser}>
        <${Field} label="Username"><${Input} value=${user.username} onInput=${(v) => setUser({ ...user, username: v })} placeholder="ada" mono /><//>
        <${Field} label="Password" help="8 characters or more."><${Input} type="password" value=${user.password} onInput=${(v) => setUser({ ...user, password: v })} /><//>
        <${Field} label=" "><button type="submit" disabled=${!user.username || user.password.length < 8}>Add account</button><//>
      </form>
    <//>`}
    <${Card} title="API docs" icon="globe" description=${html`OpenAPI docs of this mock at <a href=${a.docs.path} target="_blank" rel="noopener"><code>${a.docs.path}</code></a>.`}>
      <div class="row">
        <${Field} label="Who can read them">
          ${ro ? html`<code>${a.docs.access}</code>` : html`<${Select} value=${a.docs.access} onChange=${(v) => setDocs({ access: v })} options=${[
            ['public', 'Anyone'], ['team', 'Console users only'], ['password', 'Anyone with the docs password'], ['off', 'Nobody (turned off)']]} />`}
        <//>
      </div>
      ${a.docs.access === 'password' && html`<form class="row" onSubmit=${(e) => { e.preventDefault(); setDocs({ docsPassword: docsPw }) }}>
        <${Field} label="Docs password" help="One shared password, stored as plain text so you can share it. Changing it signs every reader out."><${Input} value=${docsPw} onInput=${setDocsPw} mono /><//>
        <${Field} label=" "><button type="submit" disabled=${docsPw === (a.docs.password || '')}>Save password</button><//>
      </form>`}
    <//>
  </div>`
}
