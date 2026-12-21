// The catalog of validation rules and fake data kinds, read once from the
// server (it is the same list the server checks against).
import { useState, useEffect } from 'preact/hooks'
import { api } from './api.js'

let cache = null
let pending = null

export function loadCatalog() {
  if (!pending) {
    pending = api('/catalog').then((c) => {
      c.ruleByName = Object.fromEntries(c.rules.map((r) => [r.name, r]))
      cache = c
      return c
    }).catch((e) => { pending = null; throw e })
  }
  return pending
}

// catalogNow is the catalog if it has loaded, for code that can't wait
export const catalogNow = () => cache

export function useCatalog() {
  const [c, setC] = useState(cache)
  const [err, setErr] = useState('')
  useEffect(() => { if (!cache) loadCatalog().then(setC, (e) => setErr(e.message)) }, [])
  return [c, err]
}

// preview renders a template against a sample request on the server
export const preview = (template) => api('/preview', { method: 'POST', body: { template } })
