// Shared helpers: the htm binding, icons, routing and small utilities.
import { h } from 'preact'
import { useState, useEffect } from 'preact/hooks'
import htm from 'htm'

export const html = htm.bind(h)

export const clone = (v) => (v === undefined ? undefined : JSON.parse(JSON.stringify(v)))
export const same = (a, b) => JSON.stringify(a) === JSON.stringify(b)
export const go = (path) => (location.hash = path)
export const cx = (...names) => names.filter(Boolean).join(' ')

export function useHash() {
  const [hash, setHash] = useState(location.hash || '#/routes')
  useEffect(() => {
    const on = () => setHash(location.hash || '#/routes')
    addEventListener('hashchange', on)
    return () => removeEventListener('hashchange', on)
  }, [])
  return hash.slice(1).split('/').filter(Boolean).map(decodeURIComponent)
}

// isEmpty reports values the forms treat as "not set"
export const isEmpty = (v) => v === undefined || v === null || v === '' || v === false ||
  (Array.isArray(v) && !v.length) || (typeof v === 'object' && !Array.isArray(v) && !Object.keys(v).length)

// prune drops empty fields, so saved files stay tidy
export function prune(obj, keys = Object.keys(obj || {})) {
  if (!obj) return obj
  for (const k of keys) if (isEmpty(obj[k])) delete obj[k]
  return obj
}

export const methodOf = (r) => (r.method || 'GET').toUpperCase().replace('ANY', '*')
export const methodClass = (m) => 'method m-' + (m === '*' ? 'ANY' : m)

// pathParams lists the parameters in a route path: :id, {id}, * and **
export function pathParams(path = '') {
  const out = []
  for (const m of path.matchAll(/:([A-Za-z0-9_]+)|\{([^}]+)\}|(\*\*?)/g)) out.push(m[1] || m[2] || m[3])
  return out
}

export function bytes(n) {
  if (n < 1024) return n + ' B'
  if (n < 1024 * 1024) return (n / 1024).toFixed(1) + ' KB'
  return (n / 1024 / 1024).toFixed(1) + ' MB'
}

export function pretty(text) {
  if (!text) return ''
  try { return JSON.stringify(JSON.parse(text), null, 2) } catch { return text }
}

// ---------- icons (24px, stroke) ----------

const ICONS = {
  routes: 'M9 6h11M9 12h11M9 18h11M4.5 6h.01M4.5 12h.01M4.5 18h.01',
  templates: 'M12 3l9 5-9 5-9-5 9-5zM3 13l9 5 9-5',
  resources: 'M4 6c0-1.7 3.6-3 8-3s8 1.3 8 3-3.6 3-8 3-8-1.3-8-3zM4 6v12c0 1.7 3.6 3 8 3s8-1.3 8-3V6M4 12c0 1.7 3.6 3 8 3s8-1.3 8-3',
  files: 'M3 7a2 2 0 0 1 2-2h4l2 2h8a2 2 0 0 1 2 2v8a2 2 0 0 1-2 2H5a2 2 0 0 1-2-2z',
  server: 'M4 6h9M17 6h3M15 4v4M4 12h3M11 12h9M9 10v4M4 18h11M19 18h1M17 16v4',
  history: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 7v5l3 2',
  menu: 'M4 6h16M4 12h16M4 18h16',
  plus: 'M12 5v14M5 12h14',
  x: 'M6 6l12 12M18 6L6 18',
  trash: 'M4 7h16M10 11v6M14 11v6M6 7l1 13h10l1-13M9 7V4h6v3',
  up: 'M6 15l6-6 6 6',
  down: 'M6 9l6 6 6-6',
  right: 'M9 6l6 6-6 6',
  back: 'M15 6l-6 6 6 6',
  external: 'M14 4h6v6M20 4l-9 9M18 14v5a1 1 0 0 1-1 1H5a1 1 0 0 1-1-1V7a1 1 0 0 1 1-1h5',
  upload: 'M12 16V4M7 9l5-5 5 5M4 16v3a1 1 0 0 0 1 1h14a1 1 0 0 0 1-1v-3',
  refresh: 'M20 11a8 8 0 1 0-2.3 5.7M20 4v7h-7',
  copy: 'M9 9h10v11H9zM5 15V4h10',
  search: 'M11 4a7 7 0 1 0 0 14 7 7 0 0 0 0-14zM20 20l-4-4',
  check: 'M5 12l5 5 9-10',
  shield: 'M12 3l8 3v6c0 5-3.5 8-8 9-4.5-1-8-4-8-9V6z',
  filter: 'M4 5h16l-6 8v6l-4-2v-4z',
  gauge: 'M12 14l4-4M4 18a9 9 0 1 1 16 0',
  zap: 'M13 3L5 14h6l-1 7 8-11h-6z',
  timer: 'M7 3h10M7 21h10M8 3c0 5 8 5 8 9s-8 4-8 9M16 3c0 5-8 5-8 9s8 4 8 9',
  validate: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM8 12l3 3 5-6',
  cookie: 'M12 3a9 9 0 1 0 9 9 4 4 0 0 1-5-5 4 4 0 0 1-4-4zM8.5 10.5h.01M15.5 15.5h.01M10 16h.01',
  file: 'M6 3h8l4 4v14H6zM14 3v4h4',
  globe: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM3 12h18M12 3c3 3 3 15 0 18M12 3c-3 3-3 15 0 18',
  code: 'M8 8l-4 4 4 4M16 8l4 4-4 4',
  wand: 'M4 20L16 8M14 6l4 4M19 3v3M20.5 4.5h-3',
  play: 'M7 4l12 8-12 8z',
  alert: 'M12 4l9 16H3zM12 10v4M12 17h.01',
  headers: 'M4 6h16M4 10h10M4 14h16M4 18h8',
  info: 'M12 3a9 9 0 1 0 0 18 9 9 0 0 0 0-18zM12 11v5M12 8h.01',
  power: 'M12 3v8M6.3 6.3a8 8 0 1 0 11.4 0',
  star: 'M12 3.5l2.6 5.3 5.9.9-4.3 4.1 1 5.8-5.2-2.7-5.2 2.7 1-5.8-4.3-4.1 5.9-.9z',
  download: 'M12 4v12M7 11l5 5 5-5M4 20h16',
  user: 'M12 12a4 4 0 1 0 0-8 4 4 0 0 0 0 8zM4 21c0-4 3.6-6 8-6s8 2 8 6',
  pin: 'M12 21s7-6.2 7-12a7 7 0 1 0-14 0c0 5.8 7 12 7 12zM12 11.5a2.5 2.5 0 1 0 0-5 2.5 2.5 0 0 0 0 5z',
  cart: 'M3 4h2l2.4 11h10.2L20 8H6.2M9 20h.01M17 20h.01',
  card: 'M3 6h18v12H3zM3 10h18M7 15h4',
  text: 'M5 6h14M5 10h14M5 14h10M5 18h7',
  hash: 'M5 9h14M5 15h14M10 4L8 20M16 4l-2 16',
  calendar: 'M4 6h16v14H4zM4 10h16M8 3v4M16 3v4',
  sparkle: 'M12 3l1.8 5.2L19 10l-5.2 1.8L12 17l-1.8-5.2L5 10l5.2-1.8zM19 16l.8 2.2L22 19l-2.2.8L19 22l-.8-2.2L16 19l2.2-.8z',
  message: 'M4 5h16v11H9l-5 4z',
  rules: 'M9 6h11M9 12h11M9 18h11M4 6l1 1 2-2M4 12l1 1 2-2M4 18l1 1 2-2',
}

export const Icon = ({ name, size = 18 }) => html`<svg class="icon" width=${size} height=${size} viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round" aria-hidden="true"><path d=${ICONS[name]} /></svg>`

// The brand mark: a JSON object with placeholder dots, a stand-in API
// response. Same as docs/assets/logo.svg.
export const Mark = ({ size = 28 }) => html`<svg class="mark" width=${size} height=${size} viewBox="0 0 32 32" aria-hidden="true">
  <rect width="32" height="32" rx="8" fill="#FF5B1F" />
  <path d="M11.2 8C9 8 8.6 9.1 8.6 11V13.3C8.6 15 7.9 16 6.4 16 7.9 16 8.6 17 8.6 18.7V21C8.6 22.9 9 24 11.2 24M20.8 8C23 8 23.4 9.1 23.4 11V13.3C23.4 15 24.1 16 25.6 16 24.1 16 23.4 17 23.4 18.7V21C23.4 22.9 23 24 20.8 24" fill="none" stroke="#17120E" stroke-width="2.4" stroke-linecap="round" stroke-linejoin="round" />
  <circle cx="13.1" cy="16" r="1.45" fill="#17120E" />
  <circle cx="16" cy="16" r="1.45" fill="#17120E" />
  <circle cx="18.9" cy="16" r="1.45" fill="#17120E" />
</svg>`

// A route path with its parameters (:id, {id}, *, **) picked out
export const PathText = ({ p = '' }) => p.split(/(:[A-Za-z0-9_]+|\{[^}]+\}|\*\*?)/).map((part, i) => (i % 2 ? html`<span class="param">${part}</span>` : part))
