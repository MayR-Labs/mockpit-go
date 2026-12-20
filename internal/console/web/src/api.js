// API client for the mockpit console. The per-run token arrives in the URL
// fragment (#token=…), which browsers never send to servers or log.
const KEY = 'mockpit-token'

export function takeToken() {
  const m = location.hash.match(/token=([^&]+)/)
  if (m) {
    sessionStorage.setItem(KEY, decodeURIComponent(m[1]))
    const rest = location.hash.replace(/[#&]?token=[^&]*/, '').replace(/^#?&?/, '')
    history.replaceState(null, '', location.pathname + '#' + (rest.startsWith('/') ? rest : '/routes'))
  }
  return sessionStorage.getItem(KEY)
}

export function setToken(t) {
  sessionStorage.setItem(KEY, t.trim())
}

export class ApiError extends Error {
  constructor(status, body) {
    super(body?.message || `HTTP ${status}`)
    this.status = status
    this.code = body?.error
  }
}

// The console is served at <consolePath>/; the API lives under it. Under
// `npm run dev` the page is at / and Vite proxies /__console/api.
const base = import.meta.env.DEV ? '/__console/api' : location.pathname.replace(/\/[^/]*$/, '') + '/api'

export async function api(path, opts = {}) {
  const res = await fetch(base + path, {
    method: opts.method || 'GET',
    headers: {
      'X-Mockpit-Token': sessionStorage.getItem(KEY) || '',
      ...(opts.body !== undefined ? { 'Content-Type': 'application/json' } : {}),
    },
    body: opts.body !== undefined ? JSON.stringify(opts.body) : undefined,
  })
  if (res.status === 204) return null
  const body = await res.json().catch(() => null)
  if (!res.ok) throw new ApiError(res.status, body)
  return body
}

// upload sends a file's bytes to the data folder at path
export async function upload(path, file, overwrite) {
  const q = new URLSearchParams({ path })
  if (overwrite) q.set('overwrite', '1')
  const res = await fetch(base + '/data?' + q, {
    method: 'PUT',
    headers: { 'X-Mockpit-Token': sessionStorage.getItem(KEY) || '', 'Content-Type': 'application/octet-stream' },
    body: file,
  })
  const body = await res.json().catch(() => null)
  if (!res.ok) throw new ApiError(res.status, body)
  return body
}
