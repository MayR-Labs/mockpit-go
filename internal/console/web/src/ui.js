// Form building blocks: fields, inputs with suggestions, chips, key/value
// rows, switches, sliders and the cards that hold controls.
import { useState, useEffect, useRef, useId } from 'preact/hooks'
import { html, cx, same, Icon } from './lib.js'

export function Field({ label, hint, help, children, wide, class: cls }) {
  return html`<div class=${cx('field', wide && 'wide', cls)}>
    ${label && html`<label class="field-label"><span>${label}</span>${hint && html`<small>${hint}</small>`}</label>`}
    ${children}
    ${help && html`<p class="field-help">${help}</p>`}
  </div>`
}

export function Input({ value, onInput, placeholder, mono, type = 'text', suffix, autoFocus, class: cls }) {
  const input = html`<input type=${type} class=${cx(mono && 'mono', cls)} value=${value ?? ''} placeholder=${placeholder} autoFocus=${autoFocus}
    spellcheck=${mono ? 'false' : undefined} onInput=${(e) => onInput(e.target.value)} />`
  return suffix ? html`<div class="affix">${input}<span>${suffix}</span></div>` : input
}

export function NumberInput({ value, onChange, placeholder, min, max, step, suffix }) {
  const input = html`<input type="number" inputmode="numeric" value=${value ?? ''} placeholder=${placeholder} min=${min} max=${max} step=${step}
    onInput=${(e) => onChange(e.target.value === '' ? undefined : Number(e.target.value))} />`
  return suffix ? html`<div class="affix">${input}<span>${suffix}</span></div>` : input
}

const norm = (o) => (Array.isArray(o) ? { value: String(o[0]), label: o[1] ?? String(o[0]), detail: o[2] } : { value: String(o), label: String(o) })

export function Select({ value, options, onChange, class: cls }) {
  return html`<div class=${cx('select', cls)}><select value=${value ?? ''} onChange=${(e) => onChange(e.target.value)}>
    ${options.map(norm).map((o) => html`<option value=${o.value}>${o.label}</option>`)}
  </select><${Icon} name="down" size=${16} /></div>`
}

// Segmented is a row of mutually exclusive buttons
export function Segmented({ value, options, onChange, size }) {
  return html`<div class=${cx('segmented', size)} role="radiogroup">
    ${options.map((o) => {
      const [v, label, icon] = Array.isArray(o) ? o : [o, o]
      return html`<button type="button" role="radio" aria-checked=${value === v} class=${value === v ? 'on' : ''} onClick=${() => onChange(v)}>
        ${icon && html`<${Icon} name=${icon} size=${15} />`}${label}</button>`
    })}
  </div>`
}

export function Toggle({ checked, onChange, label, help }) {
  const id = useId()
  return html`<div class="toggle-row">
    <button type="button" id=${id} role="switch" aria-checked=${!!checked} class=${cx('switch', checked && 'on')} onClick=${() => onChange(!checked)}><i></i></button>
    ${label && html`<label for=${id}>${label}${help && html`<small>${help}</small>`}</label>`}
  </div>`
}

// Combo is a text input with a list of suggestions; any text is allowed
export function Combo({ value, onInput, options = [], placeholder, mono, onPick, onEnter, onKeyDown, autoFocus, class: cls }) {
  const [open, setOpen] = useState(false)
  const [typed, setTyped] = useState(false)
  const [hi, setHi] = useState(0)
  const items = options.map(norm)
  const text = value === undefined || value === null ? '' : String(value)
  const q = text.toLowerCase()
  let shown = typed && q ? items.filter((o) => o.value.toLowerCase().includes(q) || (o.detail || '').toLowerCase().includes(q)) : items
  if (shown.length === 1 && shown[0].value === text) shown = []
  shown = shown.slice(0, 60)
  const pick = (o) => { onInput(o.value); onPick?.(o.value); setOpen(false); setTyped(false) }
  const key = (e) => {
    onKeyDown?.(e)
    if (e.defaultPrevented) return
    if (e.key === 'ArrowDown' && !open) { setOpen(true); return }
    if (open && shown.length) {
      if (e.key === 'ArrowDown') { e.preventDefault(); setHi((hi + 1) % shown.length); return }
      if (e.key === 'ArrowUp') { e.preventDefault(); setHi((hi - 1 + shown.length) % shown.length); return }
      if (e.key === 'Enter') { e.preventDefault(); pick(shown[Math.min(hi, shown.length - 1)]); return }
    }
    if (e.key === 'Escape') setOpen(false)
    if (e.key === 'Enter' && onEnter) { e.preventDefault(); onEnter(text) }
  }
  return html`<div class=${cx('combo', cls)}>
    <input class=${cx(mono && 'mono')} value=${text} placeholder=${placeholder} autocomplete="off" spellcheck="false" autoFocus=${autoFocus}
      role="combobox" aria-expanded=${open && shown.length > 0}
      onInput=${(e) => { onInput(e.target.value); setTyped(true); setOpen(true); setHi(0) }}
      onFocus=${() => { setOpen(true); setTyped(false); setHi(0) }} onBlur=${() => setOpen(false)} onKeyDown=${key} />
    ${open && shown.length > 0 && html`<ul class="combo-list" role="listbox">
      ${shown.map((o, i) => html`<li role="option" aria-selected=${i === hi} class=${i === hi ? 'on' : ''}
        onMouseDown=${(e) => { e.preventDefault(); pick(o) }} onMouseEnter=${() => setHi(i)}>
        <span class="mono">${o.label}</span>${o.detail && html`<small>${o.detail}</small>`}</li>`)}
    </ul>`}
  </div>`
}

// Chips edits a list of short strings
export function Chips({ value, onChange, placeholder, suggestions = [], mono = true }) {
  const list = value || []
  const [text, setText] = useState('')
  const add = (v) => {
    const next = [...list]
    for (const part of String(v).split(',')) {
      const s = part.trim()
      if (s && !next.includes(s)) next.push(s)
    }
    onChange(next)
    setText('')
  }
  const key = (e) => {
    if (e.key === ',' || (e.key === 'Tab' && text.trim())) { e.preventDefault(); add(text) }
    else if (e.key === 'Backspace' && !text && list.length) onChange(list.slice(0, -1))
  }
  return html`<div class="chips" onClick=${(e) => e.currentTarget.querySelector('input')?.focus()}>
    ${list.map((v, i) => html`<span class="chip"><span class=${mono ? 'mono' : ''}>${v}</span>
      <button type="button" aria-label=${'Remove ' + v} onClick=${() => onChange(list.filter((_, j) => j !== i))}><${Icon} name="x" size=${12} /></button></span>`)}
    <${Combo} value=${text} onInput=${setText} onPick=${add} onEnter=${add} onKeyDown=${key} mono=${mono}
      options=${suggestions.filter((s) => !list.includes(Array.isArray(s) ? String(s[0]) : s))}
      placeholder=${list.length ? 'Add…' : placeholder} />
  </div>`
}

// useRows keeps editable rows locally (so half-filled rows survive) and
// re-reads them when the value changes from outside
export function useRows(value, toRows, fromRows, onChange) {
  const [rows, setRows] = useState(() => toRows(value))
  const last = useRef(value)
  useEffect(() => {
    if (!same(value, last.current)) { last.current = value; setRows(toRows(value)) }
  }, [value])
  const update = (next) => {
    setRows(next)
    const out = fromRows(next)
    last.current = out
    onChange(out)
  }
  return [rows, update]
}

// KeyValue edits a string map with suggestions for names and values
export function KeyValue({ value, onChange, keyPlaceholder = 'Name', valuePlaceholder = 'Value', keySuggestions = [], valueSuggestions, addLabel = 'Add', monoValue = true, multiline }) {
  const [rows, update] = useRows(value,
    (v) => Object.entries(v || {}),
    (rs) => { const o = {}; for (const [k, v] of rs) if (k.trim()) o[k.trim()] = v; return Object.keys(o).length ? o : undefined },
    onChange)
  const set = (i, k, v) => update(rows.map((r, j) => (j === i ? [k, v] : r)))
  return html`<div class="kv">
    ${rows.map(([k, v], i) => html`<div class=${cx('kv-row', multiline && 'multi')}>
      <${Combo} value=${k} onInput=${(x) => set(i, x, v)} options=${keySuggestions.filter((s) => s === k || !rows.some(([rk]) => rk === s))} placeholder=${keyPlaceholder} mono />
      ${multiline
        ? html`<textarea class="mono" rows="3" value=${v} placeholder=${valuePlaceholder} spellcheck="false" onInput=${(e) => set(i, k, e.target.value)} />`
        : html`<${Combo} value=${v} onInput=${(x) => set(i, k, x)} options=${(valueSuggestions && valueSuggestions(k)) || []} placeholder=${valuePlaceholder} mono=${monoValue} />`}
      <button type="button" class="icon-btn" aria-label="Remove" onClick=${() => update(rows.filter((_, j) => j !== i))}><${Icon} name="trash" size=${16} /></button>
    </div>`)}
    <button type="button" class="add-btn" onClick=${() => update([...rows, ['', '']])}><${Icon} name="plus" size=${16} />${addLabel}</button>
  </div>`
}

// Rate edits a probability from 0 to 1 as a percentage
export function Rate({ value, onChange, label, help }) {
  const pct = Math.round((value || 0) * 1000) / 10
  return html`<div class="rate">
    <div class="rate-head"><span>${label}</span><strong>${pct}%</strong></div>
    <input type="range" min="0" max="100" step="1" value=${pct} style=${`--p:${pct}%`} onInput=${(e) => onChange(Number(e.target.value) / 100 || undefined)} />
    ${help && html`<p class="field-help">${help}</p>`}
  </div>`
}

// ControlCard is a control with an on/off switch; its form shows when on
export function ControlCard({ icon, title, summary, on, onToggle, children, offLabel }) {
  return html`<section class=${cx('control', on && 'on')}>
    <div class="control-head">
      <span class="control-icon"><${Icon} name=${icon} size=${18} /></span>
      <div class="control-title"><strong>${title}</strong><span>${on ? summary : offLabel || 'Off'}</span></div>
      <button type="button" role="switch" aria-checked=${!!on} aria-label=${title} class=${cx('switch', on && 'on')} onClick=${() => onToggle(!on)}><i></i></button>
    </div>
    ${on && html`<div class="control-body">${children}</div>`}
  </section>`
}

export function Card({ title, icon, description, actions, children, class: cls }) {
  return html`<section class=${cx('card', cls)}>
    ${(title || actions) && html`<header class="card-header">
      ${icon && html`<span class="card-icon"><${Icon} name=${icon} size=${18} /></span>`}
      <div class="card-title">${title && html`<h3>${title}</h3>`}${description && html`<p>${description}</p>`}</div>
      ${actions && html`<div class="card-actions">${actions}</div>`}
    </header>`}
    ${children}
  </section>`
}

export function Empty({ icon, title, children }) {
  return html`<div class="empty"><span class="empty-icon"><${Icon} name=${icon} size=${22} /></span><strong>${title}</strong><div>${children}</div></div>`
}

export function PageHeader({ title, count, description, actions, back }) {
  return html`<header class="page-header">
    ${back && html`<a class="back" href=${back[0]}><${Icon} name="back" size=${16} />${back[1]}</a>`}
    <div class="page-title">
      <h1>${title}${count !== undefined && html` <span class="count">${count}</span>`}</h1>
      ${actions && html`<div class="page-actions">${actions}</div>`}
    </div>
    ${description && html`<p class="page-desc">${description}</p>`}
  </header>`
}
