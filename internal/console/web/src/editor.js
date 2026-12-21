// Code editors (CodeMirror 6): highlighting for JSON, XML and HTML, mockpit
// template tags picked out in any language, template autocomplete and an
// Insert template dialog for fake data, dates and request values.
import { useEffect, useRef, useState } from 'preact/hooks'
import { EditorState, Compartment } from '@codemirror/state'
import { EditorView, keymap, lineNumbers, highlightActiveLine, highlightActiveLineGutter, drawSelection, placeholder as placeholderExt, ViewPlugin, Decoration, MatchDecorator } from '@codemirror/view'
import { defaultKeymap, history, historyKeymap, indentWithTab } from '@codemirror/commands'
import { syntaxHighlighting, HighlightStyle, bracketMatching, indentOnInput, foldGutter, foldKeymap } from '@codemirror/language'
import { json, jsonParseLinter } from '@codemirror/lang-json'
import { xml } from '@codemirror/lang-xml'
import { html as htmlLang } from '@codemirror/lang-html'
import { autocompletion, closeBrackets, closeBracketsKeymap, completionKeymap } from '@codemirror/autocomplete'
import { linter, lintGutter } from '@codemirror/lint'
import { searchKeymap } from '@codemirror/search'
import { tags as t } from '@lezer/highlight'
import { html, cx, Icon, same } from './lib.js'
import { TEMPLATE_FUNCS, TEMPLATE_KEYWORDS, TEMPLATE_DATA } from './hints.js'
import { catalogNow, loadCatalog } from './catalog.js'
import { InsertModal } from './insert.js'

const highlight = HighlightStyle.define([
  { tag: t.propertyName, color: 'var(--syn-key)' },
  { tag: [t.string, t.special(t.string)], color: 'var(--syn-string)' },
  { tag: [t.number, t.bool, t.null], color: 'var(--syn-number)' },
  { tag: [t.keyword, t.operator], color: 'var(--syn-keyword)' },
  { tag: [t.tagName, t.angleBracket], color: 'var(--syn-tag)' },
  { tag: t.attributeName, color: 'var(--syn-key)' },
  { tag: t.attributeValue, color: 'var(--syn-string)' },
  { tag: [t.comment, t.meta, t.processingInstruction], color: 'var(--faint)', fontStyle: 'italic' },
  { tag: [t.punctuation, t.separator, t.bracket], color: 'var(--muted)' },
])

const theme = EditorView.theme({
  '&': { fontSize: '13px', backgroundColor: 'var(--code-bg)', color: 'var(--text)' },
  '&.cm-focused': { outline: 'none' },
  '.cm-scroller': { fontFamily: 'var(--mono)', lineHeight: '1.6' },
  '.cm-content': { padding: '10px 0', caretColor: 'var(--accent)' },
  '.cm-gutters': { backgroundColor: 'var(--code-bg)', color: 'var(--faint)', border: 'none', paddingLeft: '4px' },
  '.cm-activeLine, .cm-activeLineGutter': { backgroundColor: 'var(--code-active)' },
  '.cm-cursor': { borderLeftColor: 'var(--accent)', borderLeftWidth: '2px' },
  '&.cm-focused .cm-selectionBackground, .cm-selectionBackground, ::selection': { backgroundColor: 'var(--code-selection) !important' },
  '.cm-matchingBracket': { backgroundColor: 'var(--accent-soft)', outline: 'none' },
  '.cm-tooltip': { background: 'var(--panel)', border: '1px solid var(--line-strong)', borderRadius: '8px', boxShadow: 'var(--shadow)', overflow: 'hidden' },
  '.cm-tooltip-autocomplete > ul': { fontFamily: 'var(--mono)', fontSize: '12.5px', maxHeight: '260px' },
  '.cm-tooltip-autocomplete > ul > li': { padding: '4px 10px !important' },
  '.cm-tooltip-autocomplete > ul > li[aria-selected]': { background: 'var(--accent-soft)', color: 'var(--text)' },
  '.cm-completionDetail': { color: 'var(--muted)', fontStyle: 'normal', marginLeft: '8px' },
  '.cm-completionInfo': { padding: '8px 10px', fontFamily: 'var(--sans)', fontSize: '12.5px', maxWidth: '280px' },
  '.cm-placeholder': { color: 'var(--faint)' },
  '.cm-lintRange-error': { backgroundImage: 'none', textDecoration: 'underline wavy var(--danger)' },
  '.cm-diagnostic': { fontFamily: 'var(--sans)', fontSize: '12.5px' },
  '.cm-foldGutter span': { color: 'var(--faint)' },
})

// {{ … }} tags are highlighted in every language
const tplMarks = new MatchDecorator({ regexp: /\{\{-?[^]*?-?\}\}/g, decoration: Decoration.mark({ class: 'cm-tpl' }) })
const templateTags = ViewPlugin.fromClass(class {
  constructor(view) { this.decorations = tplMarks.createDeco(view) }
  update(u) { this.decorations = tplMarks.updateDeco(u, this.decorations) }
}, { decorations: (v) => v.decorations })

const FUNC_OPTIONS = [
  ...TEMPLATE_FUNCS.map(([name, args, info]) => ({ label: name, type: 'function', detail: args, info, apply: name + (args ? ' ' : '') })),
  ...TEMPLATE_KEYWORDS.map(([name, rest, info]) => ({ label: name, type: 'keyword', detail: rest.trim(), info })),
  ...TEMPLATE_DATA.map(([name, info]) => ({ label: name, type: 'variable', info })),
]

// templateCompletions suggests helpers, request data, path parameters and
// partial names inside {{ … }}
function templateCompletions(getContext) {
  return (ctx) => {
    const line = ctx.state.doc.lineAt(ctx.pos)
    const before = line.text.slice(0, ctx.pos - line.from)
    const open = before.lastIndexOf('{{')
    if (open < 0 || before.lastIndexOf('}}') > open) return null
    const { params = [], partials = [] } = getContext() || {}
    const fm = /fake\s+"([A-Za-z]*)$/.exec(before)
    if (fm) {
      const kinds = (catalogNow()?.fake || []).map((k) => ({ label: k.name, type: 'constant', detail: k.label }))
      if (!kinds.length) loadCatalog().catch(() => {})
      return { from: ctx.pos - fm[1].length, options: kinds }
    }
    const tm = /template\s+"([^"]*)$/.exec(before)
    if (tm) return { from: ctx.pos - tm[1].length, options: partials.map((p) => ({ label: p, type: 'variable', detail: 'partial' })) }
    const pm = /\.params\.([A-Za-z0-9_]*)$/.exec(before)
    if (pm) return { from: ctx.pos - pm[1].length, options: params.map((p) => ({ label: p, type: 'property', detail: 'path parameter' })) }
    const word = ctx.matchBefore(/[.$]?[A-Za-z0-9_]*$/)
    if (!word) return null
    if (word.from === word.to && !ctx.explicit && !/(\{\{-?|\s|\(|\|)$/.test(before)) return null
    return { from: word.from, options: FUNC_OPTIONS, validFor: /^[.$]?[A-Za-z0-9_]*$/ }
  }
}

function language(lang) {
  if (lang === 'json') return [json(), linter(jsonParseLinter(), { delay: 300 }), lintGutter()]
  if (lang === 'xml') return [xml()]
  if (lang === 'html') return [htmlLang({ autoCloseTags: true })]
  return []
}

export function Code({ value, onChange, lang = 'text', minLines = 5, maxLines = 24, readOnly, placeholder, context, toolbar = true, label, extraActions }) {
  const host = useRef(null)
  const view = useRef(null)
  const ctxRef = useRef(context)
  const onChangeRef = useRef(onChange)
  const langConf = useRef(new Compartment())
  const [inserting, setInserting] = useState(false)
  ctxRef.current = context
  onChangeRef.current = onChange

  useEffect(() => {
    const state = EditorState.create({
      doc: value || '',
      extensions: [
        lineNumbers(), highlightActiveLineGutter(), foldGutter(), history(), drawSelection(), indentOnInput(),
        bracketMatching(), closeBrackets(), highlightActiveLine(), syntaxHighlighting(highlight), templateTags,
        autocompletion({ override: [templateCompletions(() => ctxRef.current)], icons: false }),
        keymap.of([...closeBracketsKeymap, ...defaultKeymap, ...searchKeymap, ...historyKeymap, ...foldKeymap, ...completionKeymap, indentWithTab]),
        theme, EditorView.lineWrapping,
        EditorView.editable.of(!readOnly), EditorState.readOnly.of(!!readOnly),
        placeholder ? placeholderExt(placeholder) : [],
        langConf.current.of(language(lang)),
        EditorView.updateListener.of((u) => { if (u.docChanged) onChangeRef.current?.(u.state.doc.toString()) }),
        EditorView.theme({ '.cm-content, .cm-gutter': { minHeight: `${minLines * 1.6 * 13 + 20}px` }, '.cm-scroller': { maxHeight: `${maxLines * 1.6 * 13 + 20}px` } }),
      ],
    })
    view.current = new EditorView({ state, parent: host.current })
    return () => view.current.destroy()
  }, [])

  useEffect(() => { view.current?.dispatch({ effects: langConf.current.reconfigure(language(lang)) }) }, [lang])

  // follow outside changes (format, reset) without losing the cursor on our own edits
  useEffect(() => {
    const v = view.current
    if (v && (value || '') !== v.state.doc.toString()) v.dispatch({ changes: { from: 0, to: v.state.doc.length, insert: value || '' } })
  }, [value])

  // insert puts a snippet at the cursor. In JSON outside a string it is
  // quoted, and values that are numbers, booleans or JSON use {{= }} so
  // they land as raw JSON rather than text.
  const insert = (item, snippet) => {
    const v = view.current
    let text = snippet
    if (lang === 'json') {
      // JSON strings never span lines, so an odd count of unescaped quotes
      // before the cursor on its line means it sits inside one (closed or not)
      const head = v.state.selection.main.head
      const line = v.state.doc.lineAt(head)
      const quotes = line.text.slice(0, head - line.from).replace(/\\./g, '').split('"').length - 1
      const inString = quotes % 2 === 1
      if (!inString && item.raw) text = text.replace(/^\{\{-? ?/, '{{= ')
      text = text.replace(/\\/g, '\\\\').replace(/"/g, '\\"')
      if (!inString) text = '"' + text + '"'
    }
    v.dispatch(v.state.replaceSelection(text))
    setInserting(false)
    requestAnimationFrame(() => v.focus())
  }
  const format = () => {
    try { onChange(JSON.stringify(JSON.parse(view.current.state.doc.toString()), null, 2)) } catch { /* the lint marks it */ }
  }

  return html`<div class=${cx('code', readOnly && 'readonly')}>
    ${toolbar && !readOnly && html`<div class="code-bar">
      <span class="code-lang">${label || lang.toUpperCase()}</span>
      <span class="spacer"></span>
      ${extraActions}
      <button type="button" class="chip-btn" onClick=${() => setInserting(true)} title="Fake data, dates and request values"><${Icon} name="plus" size=${14} />Insert template</button>
      ${lang === 'json' && html`<button type="button" class="chip-btn" onClick=${format} title="Pretty-print"><${Icon} name="wand" size=${14} />Format</button>`}
    </div>`}
    <div class="code-host" ref=${host}></div>
    ${inserting && html`<${InsertModal} context=${context} lang=${lang} onInsert=${insert} onClose=${() => { setInserting(false); view.current?.focus() }} />`}
  </div>`
}

// JsonValue edits any JSON value; it reports the value only when it parses
export function JsonValue({ value, onChange, onValid, allowEmpty = true, ...rest }) {
  const toText = (v) => (v === undefined ? '' : JSON.stringify(v, null, 2))
  const [text, setText] = useState(() => toText(value))
  const [err, setErr] = useState('')
  const last = useRef(value)
  useEffect(() => {
    if (!same(value, last.current)) { last.current = value; setText(toText(value)); setErr(''); onValid?.(true) }
  }, [value])
  const input = (t) => {
    setText(t)
    if (!t.trim() && allowEmpty) { last.current = undefined; setErr(''); onValid?.(true); onChange(undefined); return }
    try {
      const v = JSON.parse(t)
      last.current = v
      setErr(''); onValid?.(true); onChange(v)
    } catch (e) {
      setErr(e.message.replace(/^JSON\.parse: /, '')); onValid?.(false)
    }
  }
  return html`<div class="json-value">
    <${Code} value=${text} onChange=${input} lang="json" ...${rest} />
    ${err && html`<p class="field-error"><${Icon} name="alert" size=${14} />Not valid JSON yet: ${err}</p>`}
  </div>`
}
