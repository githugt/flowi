<script lang="ts">
  // A CodeMirror 6 editor for YAML, JSON or plain text. It owns its text while the user types;
  // outside changes to value replace it. It is coloured from the app's theme tokens (tok-* classes,
  // see lib/code/highlight.ts), not One Dark, so it follows the chosen theme like the rest of the window.
  import { alreadyShown } from '$lib/code/codeecho'
  import { keptEditors } from '$lib/request/keptEditors'
  import { historyField } from '@codemirror/commands'
  import { clamp } from '$lib/format/clamp'
  import { EditorView, basicSetup } from 'codemirror'
  import { Compartment, EditorState, Prec, StateEffect, StateField } from '@codemirror/state'
  import { Decoration, MatchDecorator, ViewPlugin, WidgetType, hoverTooltip, keymap, type DecorationSet, type ViewUpdate } from '@codemirror/view'
  import { syntaxHighlighting } from '@codemirror/language'
  import { classHighlighter } from '@lezer/highlight'
  import { yaml } from '@codemirror/lang-yaml'
  import { json } from '@codemirror/lang-json'
  import { xmlLanguage } from '$lib/code/xmllang'
  import { sqlLanguage } from '$lib/code/sqllang'
  import { graphqlLanguage } from '$lib/code/graphqllang'
  import { onMount } from 'svelte'
  import { type CompletionContext, type CompletionResult } from '@codemirror/autocomplete'
  import { inTemplate, pickOf } from '$lib/code/exprcomplete'
  import { templatePattern, type CodeLang } from '$lib/code/highlight'
  import type { StepNote } from '$lib/flow/stepnotes'
  import { NO_VARIABLE_HERE, variableAt } from '$lib/request/variableat'
  import { ui } from '$lib/app/ui.svelte'

  let {
    value,
    readonly = false,
    lang = 'yaml',
    holdWhileFocused = false,
    onchange,
    oncursor,
    notes = [],
    marks = [],
    markFocus = -1,
    onfixmark,
    keep = '',
    wrap = false,
    suggest,
    completer,
    spans,
    onvariable,
    hint,
    label = '',
  }: {
    value: string
    readonly?: boolean
    lang?: CodeLang
    /** Ignore outside changes while the editor has focus: the window echoes each edit back late. */
    holdWhileFocused?: boolean
    onchange?: (text: string) => void
    /** Called with the 1-based line the caret is on, when the user moves it. */
    oncursor?: (line: number) => void
    /** Lines of text drawn above some lines, read-only and not part of the text (the code view's comment on each step). */
    notes?: StepNote[]
    /** Lines the server's answer names as wrong (the "Why it failed" card), each with its message drawn after the line. They follow the text as it is edited. */
    marks?: { line: number; text: string; index: number; fix?: string }[]
    /** The `index` of the mark to light up and scroll into view (the card's row under the pointer); -1 for none. */
    markFocus?: number
    /** The person pressed the fix on a mark (its `index`): make the edit it names and send again. */
    onfixmark?: (index: number) => void
    /** A key under which the undo history, caret and scroll are kept when the editor goes away and found when it comes back. */
    keep?: string
    /** Long lines wrap instead of scrolling sideways. */
    wrap?: boolean
    /** What a {{template}} open before the caret can be completed with (RequestService.Suggest). */
    suggest?: (text: string, caret: number) => Promise<{ from: number; to: number; items: { insert: string; detail: string; apply?: string }[] }>
    /** What the language itself can complete at the caret (a GraphQL query from its schema); the template completion goes first. */
    completer?: (text: string, caret: number) => { from: number; to: number; items: { insert: string; detail: string; info?: string }[] } | null
    /** Colours the template names (RequestService.TemplateSpans); the ones that name nothing known are underlined. */
    spans?: (text: string) => Promise<{ text: string; part: string; source?: string }[]>
    /** Called when a {{variable}} is Ctrl- or Cmd-clicked, or Alt+Enter is pressed with the caret in one, with the expression between its braces and where it is on the screen. A plain click only places the caret. */
    onvariable?: (expr: string, at: { x: number; y: number }) => void
    /** What is said about a {{variable}} while the pointer rests on it: its value and where that comes from, never a secret's value. */
    hint?: (expr: string) => Promise<string>
    /** What a screen reader calls the editor: "Query", "Flow code". It was announced as "edit text" with no name. */
    label?: string
  } = $props()

  let host: HTMLDivElement
  let view: EditorView | undefined
  const language = new Compartment()
  // Read-only can change while the editor is open (a flow's code view follows Edit).
  const access = new Compartment()
  const wrapping = new Compartment()
  const naming = new Compartment()
  const nameFor = (l: string) => EditorView.contentAttributes.of(l ? { 'aria-label': l, 'aria-multiline': 'true' } : { 'aria-multiline': 'true' })
  // Read-only text stays focusable, so its caret can be placed (the flow's code view selects the step under it) and its text copied.
  const accessFor = (ro: boolean) => [EditorState.readOnly.of(ro)]
  const languageFor = (l: CodeLang) => (l === 'yaml' ? yaml() : l === 'json' ? json() : l === 'xml' ? xmlLanguage : l === 'sql' ? sqlLanguage : l === 'graphql' ? graphqlLanguage : [])

  // {{templates}} are Flowi's own, so they are marked in every language.
  const templates = new MatchDecorator({ regexp: new RegExp(templatePattern.source, 'g'), decoration: Decoration.mark({ class: 'tok-template' }) })
  const templateMarks = ViewPlugin.fromClass(
    class {
      decorations: DecorationSet
      constructor(v: EditorView) {
        this.decorations = templates.createDeco(v)
      }
      update(u: ViewUpdate) {
        this.decorations = templates.updateDeco(u, this.decorations)
      }
    },
    { decorations: (p) => p.decorations },
  )

  // Template names that name nothing known (a variable that is not defined, a typo) are underlined. Go colours the
  // names, so the text is sent to it a moment after the last edit and the marks are put where its answer says.
  const setUnknown = StateEffect.define<{ from: number; to: number }[]>()
  const unknownMark = Decoration.mark({ class: 'tok-unknown', attributes: { title: 'Not defined: set it in the environment or a variable' } })
  const unknownField = StateField.define<DecorationSet>({
    create: () => Decoration.none,
    update(deco, tr) {
      deco = deco.map(tr.changes)
      for (const e of tr.effects) if (e.is(setUnknown)) deco = Decoration.set(e.value.map((r) => unknownMark.range(r.from, r.to)), true)
      return deco
    },
    provide: (f) => EditorView.decorations.from(f),
  })
  // Each variable is tinted by where its value comes from (environment, secret, generator, nothing), from what Go says
  // of it. These are marks over the text, never widgets: the caret, a selection and a paste see the same plain text.
  const setSources = StateEffect.define<{ from: number; to: number; source: string; expr: string }[]>()
  const sourceField = StateField.define<DecorationSet>({
    create: () => Decoration.none,
    update(deco, tr) {
      deco = deco.map(tr.changes)
      for (const e of tr.effects) {
        if (e.is(setSources)) deco = Decoration.set(e.value.map((r) => Decoration.mark({ class: `tok-var-${r.source}`, attributes: { 'data-var': r.expr } }).range(r.from, r.to)), true)
      }
      return deco
    },
    provide: (f) => EditorView.decorations.from(f),
  })
  const SOURCES = ['env', 'secret', 'generator', 'value', 'missing']
  const exprOf = (text: string) => text.replace(/^\{\{/, '').replace(/\}\}$/, '').trim()
  let unknownTimer: ReturnType<typeof setTimeout> | undefined
  function refreshUnknown() {
    clearTimeout(unknownTimer)
    if (!spans) return
    unknownTimer = setTimeout(async () => {
      if (!view || !spans) return
      const text = view.state.doc.toString()
      const parts = await spans(text).catch(() => [])
      if (!view || view.state.doc.toString() !== text) return // the text moved on: a later answer will mark it
      const marks: { from: number; to: number }[] = []
      const sources: { from: number; to: number; source: string; expr: string }[] = []
      let at = 0
      for (const sp of parts) {
        if (sp.part === 'unknown-variable') marks.push({ from: at, to: at + sp.text.length })
        if (sp.source && SOURCES.includes(sp.source)) sources.push({ from: at, to: at + sp.text.length, source: sp.source, expr: exprOf(sp.text) })
        at += sp.text.length
      }
      view.dispatch({ effects: [setUnknown.of(marks), setSources.of(sources)] })
    }, 250)
  }

  // Inside an unclosed {{ the template completion answers (Go knows the variables, secrets and extracted names).
  async function complete(ctx: CompletionContext): Promise<CompletionResult | null> {
    const text = ctx.state.doc.toString()
    if (!inTemplate(text, ctx.pos) || !suggest) {
      // Not in a template: the language's own names. An empty word completes only when asked for (Ctrl+Space).
      const own = completer?.(text, ctx.pos)
      if (!own || (own.from === ctx.pos && !ctx.explicit)) return null
      return { from: own.from, to: own.to, filter: false, options: own.items.map((i) => ({ label: i.insert, detail: i.detail, info: i.info })) }
    }
    const found = await suggest(text, ctx.pos)
    if (!found?.items?.length) return null
    // Picking one closes the {{ and, for a function with arguments, selects them (see pickOf).
    return {
      from: found.from,
      to: found.to,
      filter: false,
      options: found.items.map((i) => ({
        label: i.insert,
        detail: i.detail,
        apply: (view: EditorView, _completion: unknown, from: number, to: number) => {
          const pick = pickOf(i, view.state.doc.sliceString(to), false)
          view.dispatch({ changes: { from, to, insert: pick.text }, selection: { anchor: from + pick.select[0], head: from + pick.select[1] }, userEvent: 'input.complete' })
        },
      })),
    }
  }

  // Notes sit between lines as widgets: they are not in the document, so they are not saved, copied or edited.
  class NoteWidget extends WidgetType {
    text: string
    indent: number
    constructor(text: string, indent: number) {
      super()
      this.text = text
      this.indent = indent
    }
    eq(other: NoteWidget) {
      return other.text === this.text && other.indent === this.indent
    }
    toDOM() {
      const el = document.createElement('div')
      el.className = 'cm-stepnote'
      el.style.paddingLeft = `${this.indent}ch`
      el.textContent = '# ' + this.text
      el.title = 'Made from the request each time this is shown. It is not part of the flow.'
      return el
    }
    ignoreEvent() {
      return true
    }
  }
  const setNotes = StateEffect.define<StepNote[]>()
  const noteField = StateField.define<DecorationSet>({
    create: () => Decoration.none,
    update(deco, tr) {
      deco = deco.map(tr.changes)
      for (const e of tr.effects) {
        if (!e.is(setNotes)) continue
        const doc = tr.state.doc
        deco = Decoration.set(
          e.value
            .filter((n) => n.line >= 1 && n.line <= doc.lines)
            .map((n) => Decoration.widget({ widget: new NoteWidget(n.text, n.indent), block: true, side: -1 }).range(doc.line(n.line).from)),
          true,
        )
      }
      return deco
    },
    provide: (f) => EditorView.decorations.from(f),
  })

  // Lines the server rejected: a tint on the line and, under it, what the server says and the fix when there is one. Not in
  // the document, so not saved or copied; they ride along as the text is edited, and the next send's answer replaces them.
  // Before: the message was a small pill after the text, cut off on a long line, with the fix only in the card beside the editor.
  let fixMark: ((index: number) => void) | undefined
  class MarkNote extends WidgetType {
    text: string
    fix: string | undefined
    index: number
    constructor(text: string, fix: string | undefined, index: number) {
      super()
      this.text = text
      this.fix = fix
      this.index = index
    }
    eq(other: MarkNote) {
      return other.text === this.text && other.fix === this.fix && other.index === this.index
    }
    toDOM() {
      const el = document.createElement('div')
      el.className = 'cm-fieldnote'
      const say = document.createElement('span')
      say.className = 'cm-fieldsays'
      say.textContent = `Server says: ${this.text}`
      el.append(say)
      if (this.fix) {
        const b = document.createElement('button')
        b.type = 'button'
        b.className = 'cm-fieldfix'
        b.textContent = this.fix
        // The editor keeps its focus and caret; the press is the button's.
        b.addEventListener('mousedown', (e) => e.preventDefault())
        b.addEventListener('click', () => fixMark?.(this.index))
        el.append(b)
      }
      return el
    }
    ignoreEvent() {
      return true
    }
  }
  const setMarks = StateEffect.define<{ list: { line: number; text: string; index: number; fix?: string }[]; focus: number }>()
  const markField = StateField.define<DecorationSet>({
    create: () => Decoration.none,
    update(deco, tr) {
      deco = deco.map(tr.changes)
      for (const e of tr.effects) {
        if (!e.is(setMarks)) continue
        const doc = tr.state.doc
        const ranges = e.value.list
          .filter((m) => m.line >= 1 && m.line <= doc.lines)
          .flatMap((m) => {
            const line = doc.line(m.line)
            const cls = m.index === e.value.focus ? 'cm-fielderr cm-fielderr-focus' : 'cm-fielderr'
            return [Decoration.line({ class: cls }).range(line.from), Decoration.widget({ widget: new MarkNote(m.text, m.fix, m.index), block: true, side: 1 }).range(line.to)]
          })
        deco = Decoration.set(ranges, true)
      }
      return deco
    },
    provide: (f) => EditorView.decorations.from(f),
  })

  const theme = EditorView.theme({
    '.cm-fielderr': { position: 'relative', backgroundColor: 'var(--fail-t)', transition: 'background-color var(--t-base) var(--ease-out)' },
    '.cm-fielderr-focus': { backgroundColor: 'color-mix(in srgb, var(--fail) 24%, transparent)' },
    // The bar at the line's edge grows from the top when the line is picked (the mockup's "Why it failed" pin).
    '.cm-fielderr-focus::before': { content: '""', position: 'absolute', left: '0', top: '0', bottom: '0', width: '3px', background: 'var(--fail)', animation: 'fielderr-bar var(--t-slow) var(--ease-out)' },
    '.cm-fieldnote': { display: 'flex', flexWrap: 'wrap', alignItems: 'center', gap: '4px 10px', padding: '3px 10px 4px', backgroundColor: 'var(--fail-t)', borderLeft: '3px solid var(--fail)', color: 'var(--fail-text)', font: '500 var(--fs-sm)/1.5 var(--font, system-ui)', cursor: 'default', animation: 'fielderr-note var(--t-base) var(--ease-out)' },
    '.cm-fieldfix': { font: 'inherit', fontWeight: '600', padding: '0 10px', border: '1px solid var(--accent)', borderRadius: 'var(--r-md)', backgroundColor: 'var(--accent)', color: 'var(--on-accent)', cursor: 'pointer' },
    '.cm-fieldfix:hover': { filter: 'brightness(1.1)' },
    '.tok-unknown': { textDecoration: 'underline wavy var(--warn)' },
    // A {{variable}} is the mockup's chip: the text colour on a tint of what it is (an environment value, a secret, a
    // generator), a radius of 5 px, and an accent edge under the pointer; one with no value is red, dashed.
    '.tok-var-env, .tok-var-env *, .tok-var-value, .tok-var-value *, .tok-var-secret, .tok-var-secret *, .tok-var-generator, .tok-var-generator *': { color: 'var(--text)' },
    '.tok-var-env, .tok-var-value, .tok-var-secret, .tok-var-generator, .tok-var-missing': { borderRadius: '5px', boxShadow: 'inset 0 0 0 1px transparent', transition: 'box-shadow var(--t-fast) var(--ease-out)' },
    '.tok-var-env:hover, .tok-var-value:hover, .tok-var-secret:hover, .tok-var-generator:hover': { boxShadow: 'inset 0 0 0 1px var(--accent)' },
    '.tok-var-env, .tok-var-value': { backgroundColor: 'var(--tint-accent)' },
    '.tok-var-secret': { backgroundColor: 'var(--data-t)' },
    '.tok-var-generator': { backgroundColor: 'color-mix(in srgb, var(--literal) 16%, transparent)' },
    '.tok-var-missing, .tok-var-missing *': { color: 'var(--fail-text)' },
    // A bracket the cursor matches stands on an accent tint, too strong for the quiet punctuation colour.
    '.cm-matchingBracket *': { color: 'var(--text)' },
    '.tok-var-missing': { backgroundColor: 'var(--fail-t)', outline: '1px dashed color-mix(in srgb, var(--fail) 70%, transparent)', outlineOffset: '-1px' },
    '.cm-stepnote': { color: 'var(--muted)', fontStyle: 'italic', padding: '1px 0', userSelect: 'none', cursor: 'default' },
    '&': { height: '100%', backgroundColor: 'var(--bg)', color: 'var(--text)' },
    '&.cm-focused': { outline: 'none' },
    '.cm-scroller': { fontFamily: 'var(--mono)', fontSize: '12.5px' },
    '.cm-content': { caretColor: 'var(--text)' },
    '.cm-cursor, .cm-dropCursor': { borderLeftColor: 'var(--text)' },
    '.cm-gutters': { backgroundColor: 'var(--panel)', color: 'var(--muted)', border: 'none', borderRight: '1px solid var(--line)' },
    '.cm-activeLine': { backgroundColor: 'color-mix(in srgb, var(--accent) 6%, transparent)' },
    '.cm-activeLineGutter': { backgroundColor: 'color-mix(in srgb, var(--accent) 10%, transparent)', color: 'var(--text)' },
    '&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, .cm-selectionBackground, .cm-content ::selection': {
      backgroundColor: 'color-mix(in srgb, var(--accent) 30%, transparent)',
    },
    '.cm-matchingBracket': { backgroundColor: 'color-mix(in srgb, var(--accent) 22%, transparent)', outline: 'none' },
    '.cm-foldPlaceholder': { backgroundColor: 'var(--panel)', border: '1px solid var(--line)', color: 'var(--muted)' },
    '.cm-tooltip': { backgroundColor: 'var(--panel)', border: '1px solid var(--line)', color: 'var(--text)' },
    '.cm-vartip': { padding: 'var(--sp-1) var(--sp-2)', font: 'var(--fs-sm)/1.4 var(--mono)', maxWidth: '52ch', overflowWrap: 'anywhere' },
  })

  // Alt+Enter with the caret in a {{variable}} opens its card: the keyboard's way to what Ctrl- or Cmd-click does.
  // Without an `onvariable` the key is left alone; outside a variable it says so rather than doing nothing.
  function showVariable(v: EditorView): boolean {
    if (!onvariable) return false
    const head = v.state.selection.main.head
    const found = variableAt(v.state.doc.toString(), head)
    if (!found) {
      ui.toast(NO_VARIABLE_HERE)
      return true
    }
    const at = v.coordsAtPos(found.from) ?? v.coordsAtPos(head) ?? v.dom.getBoundingClientRect()
    onvariable(found.expr, { x: at.left, y: at.bottom })
    return true
  }

  // Resting on a {{variable}} says what it will send. Before: only Ctrl-click told, so the body's names said nothing.
  const variableTip = hoverTooltip(async (v, pos) => {
    const found = hint && variableAt(v.state.doc.toString(), pos)
    if (!found) return null
    const text = await hint!(found.expr).catch(() => '')
    if (!text) return null
    return {
      pos: found.from,
      end: found.to,
      above: true,
      create: () => {
        const dom = document.createElement('div')
        dom.className = 'cm-vartip'
        dom.textContent = onvariable ? `${text} · Ctrl-click for more` : text
        return { dom }
      },
    }
  })

  onMount(() => {
    const config = {
      extensions: [
        basicSetup,
        // Mod-Enter sends the request (the page handles it). The stock keymap would insert a blank line with it.
        Prec.highest(keymap.of([{ key: 'Mod-Enter', run: () => true }])),
        Prec.highest(keymap.of([{ key: 'Alt-Enter', run: showVariable }])),
        // The stock keymap folds on Ctrl-Shift-[ and ] and selects syntax on Mod-I: the window's own shortcuts. Taking them
        // here (and doing nothing) leaves the page its say. Before: they folded code or moved the selection instead.
        Prec.highest(keymap.of(['Ctrl-Shift-[', 'Ctrl-Shift-]', 'Mod-i'].map((key) => ({ key, run: () => true })))),
        language.of(languageFor(lang)),
        syntaxHighlighting(classHighlighter),
        templateMarks,
        variableTip,
        unknownField,
        sourceField,
        // Ctrl or Cmd and a click on a variable opens its card. Nothing else is taken: a plain click, a drag and a paste are the editor's own.
        EditorView.domEventHandlers({
          click(e) {
            const el = (e.target as HTMLElement | null)?.closest?.('[data-var]')
            if (!el || !(e.ctrlKey || e.metaKey) || !onvariable) return false
            const r = el.getBoundingClientRect()
            onvariable(el.getAttribute('data-var') ?? '', { x: r.left, y: r.bottom })
            return true
          },
        }),
        EditorState.languageData.of(() => [{ autocomplete: complete }]),
        noteField,
        markField,
        theme,
        wrapping.of(wrap ? EditorView.lineWrapping : []),
        naming.of(nameFor(label)),
        access.of(accessFor(readonly)),
        EditorView.updateListener.of((u) => {
          if (u.docChanged) {
            lastSeen = u.state.doc.toString()
            onchange?.(lastSeen)
            refreshUnknown()
          }
          if (u.selectionSet && u.transactions.some((tr) => tr.isUserEvent('select') || tr.isUserEvent('input'))) oncursor?.(u.state.doc.lineAt(u.state.selection.main.head).number)
        }),
      ],
    }
    const left = keep ? keptEditors.get(keep) : undefined
    let state: EditorState | undefined
    if (left && left.doc === value) {
      try {
        state = EditorState.fromJSON({ doc: value, selection: left.selection, history: left.history }, config, { history: historyField })
      } catch {
        state = undefined
      }
    }
    view = new EditorView({ parent: host, state: state ?? EditorState.create({ doc: value, ...config }) })
    if (state && left) requestAnimationFrame(() => view && (view.scrollDOM.scrollTop = left.scroll))
    refreshUnknown()
    return () => {
      clearTimeout(unknownTimer)
      if (keep && view) {
        keptEditors.set(keep, {
          doc: view.state.doc.toString(),
          history: view.state.toJSON({ history: historyField }).history,
          selection: view.state.selection.toJSON(),
          scroll: view.scrollDOM.scrollTop,
        })
      }
      view?.destroy()
    }
  })

  // The text the editor last reported or was set to: the echo of it from the parent is skipped without a comparison.
  let lastSeen: string | null = null
  $effect(() => {
    view?.dispatch({ effects: language.reconfigure(languageFor(lang)) })
  })
  $effect(() => {
    view?.dispatch({ effects: access.reconfigure(accessFor(readonly)) })
  })
  $effect(() => {
    view?.dispatch({ effects: wrapping.reconfigure(wrap ? EditorView.lineWrapping : []) })
  })
  $effect(() => {
    view?.dispatch({ effects: naming.reconfigure(nameFor(label)) })
  })
  // Set after the text, in the same tick, so the lines the notes name are the ones in the editor.
  $effect(() => {
    const list = notes
    queueMicrotask(() => view?.dispatch({ effects: setNotes.of(list) }))
  })

  $effect(() => {
    fixMark = onfixmark
  })
  // The marks go on after the text, in the same tick, like the notes; the focused one is scrolled into view once.
  let focusedBefore = -1
  $effect(() => {
    const list = marks
    const focus = markFocus
    queueMicrotask(() => {
      if (!view) return
      view.dispatch({ effects: setMarks.of({ list, focus }) })
      const at = focus !== focusedBefore ? list.find((m) => m.index === focus) : undefined
      focusedBefore = focus
      if (at && at.line >= 1 && at.line <= view.state.doc.lines) view.dispatch({ effects: EditorView.scrollIntoView(view.state.doc.line(at.line).from, { y: 'nearest' }) })
    })
  })

  // Outside changes replace the text; the editor's own changes already match.
  $effect(() => {
    const next = value
    if (!view || alreadyShown(lastSeen, next, () => view!.state.doc.toString())) return
    if (holdWhileFocused && view.hasFocus) return
    view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: next } })
  })

  /** Moves the cursor to a 1-based line and shows it. */
  export function goToLine(line: number) {
    if (!view) return
    const l = view.state.doc.line(clamp(line, 1, view.state.doc.lines))
    view.dispatch({ selection: { anchor: l.from }, effects: EditorView.scrollIntoView(l.from, { y: 'center' }) })
    view.focus()
  }

  /** Puts the caret in the editor. */
  export function focus() {
    view?.focus()
  }

  /** Writes text at the caret, in place of what is selected, and keeps the focus in the editor. */
  export function insert(text: string) {
    if (!view) return
    view.dispatch(view.state.replaceSelection(text))
    view.focus()
  }
</script>

<div class="host" bind:this={host}></div>

<style>
  .host { height: 100%; min-height: 0; overflow: hidden; -webkit-user-select: text; user-select: text; }
  .host :global(.cm-editor) { height: 100%; }
</style>
