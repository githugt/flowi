<script lang="ts">
  // A big text shown, not edited: a read-only CodeMirror view. CodeMirror draws and colours only the lines in view, as
  // you scroll, so a 256 KB body costs what a screenful costs. Code.svelte uses it above HIGHLIGHT_LIMIT, where colouring
  // the whole text into one <pre> would put tens of thousands of spans in the page (and, before, left the text uncoloured).
  import { EditorView } from 'codemirror'
  import { EditorState, StateEffect, StateField } from '@codemirror/state'
  import { Decoration, MatchDecorator, ViewPlugin, type DecorationSet, type ViewUpdate } from '@codemirror/view'
  import { syntaxHighlighting } from '@codemirror/language'
  import { classHighlighter } from '@lezer/highlight'
  import { yaml } from '@codemirror/lang-yaml'
  import { json } from '@codemirror/lang-json'
  import { onMount } from 'svelte'
  import { xmlLanguage } from '$lib/code/xmllang'
  import { sqlLanguage } from '$lib/code/sqllang'
  import { graphqlLanguage } from '$lib/code/graphqllang'
  import { javascriptLanguage, pythonLanguage } from '$lib/code/scriptlang'
  import { templatePattern, type CodeLang } from '$lib/code/highlight'
  import type { Found } from '$lib/response/textsearch'

  // `found` are the places of a search in the text and `at` the one it is at: drawn apart, and the one at scrolled to.
  let { text, lang, found = [], at = -1 }: { text: string; lang: CodeLang; found?: readonly Found[]; at?: number } = $props()

  let host: HTMLDivElement
  let view: EditorView | undefined

  const languageFor = (l: CodeLang) => (l === 'yaml' ? yaml() : l === 'json' ? json() : l === 'xml' ? xmlLanguage : l === 'sql' ? sqlLanguage : l === 'graphql' ? graphqlLanguage : l === 'javascript' ? javascriptLanguage : l === 'python' ? pythonLanguage : [])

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

  // The places of a search, as marks on the text.
  const setFound = StateEffect.define<{ found: readonly Found[]; at: number }>()
  const foundMarks = StateField.define<DecorationSet>({
    create: () => Decoration.none,
    update(deco, tr) {
      deco = deco.map(tr.changes)
      for (const e of tr.effects) {
        if (e.is(setFound)) {
          const doc = tr.state.doc.length
          deco = Decoration.set(
            e.value.found.filter((f) => f.to <= doc).map((f, i) => Decoration.mark({ class: i === e.value.at ? 'find-hit find-current' : 'find-hit' }).range(f.from, f.to)),
          )
        }
      }
      return deco
    },
    provide: (f) => EditorView.decorations.from(f),
  })

  // The colours come from the theme's tokens, like the editor's. The view grows with its text, so the page around it
  // scrolls, as it does around a <pre>; CodeMirror still draws only what is in view.
  const theme = EditorView.theme({
    '&': { backgroundColor: 'var(--bg)', color: 'var(--text)' },
    '&.cm-focused': { outline: 'none' },
    '.cm-scroller': { fontFamily: 'var(--mono)', fontSize: 'var(--fs-sm)', lineHeight: '1.45', overflow: 'visible' },
    '.cm-content': { padding: '0' },
    '.find-hit': { backgroundColor: 'color-mix(in srgb, var(--warn) 30%, transparent)' },
    '.find-current': { backgroundColor: 'color-mix(in srgb, var(--accent) 50%, transparent)' },
    '&.cm-focused > .cm-scroller > .cm-selectionLayer .cm-selectionBackground, .cm-selectionBackground, .cm-content ::selection': {
      backgroundColor: 'color-mix(in srgb, var(--accent) 30%, transparent)',
    },
  })

  onMount(() => {
    view = new EditorView({
      parent: host,
      state: EditorState.create({
        doc: text,
        extensions: [
          EditorState.readOnly.of(true),
          EditorView.editable.of(false),
          EditorView.lineWrapping,
          EditorView.contentAttributes.of({ 'aria-label': 'Text', 'aria-readonly': 'true', 'aria-multiline': 'true' }),
          languageFor(lang),
          syntaxHighlighting(classHighlighter),
          templateMarks,
          foundMarks,
          theme,
        ],
      }),
    })
    return () => view?.destroy()
  })

  // A new text replaces the old one.
  $effect(() => {
    const next = text
    if (view && view.state.doc.toString() !== next) view.dispatch({ changes: { from: 0, to: view.state.doc.length, insert: next } })
  })

  // The search: its places are marked and the one at is brought into view.
  $effect(() => {
    const marks = { found, at }
    if (!view) return
    const e: StateEffect<unknown>[] = [setFound.of(marks)]
    if (at >= 0 && found[at] && found[at].to <= view.state.doc.length) e.push(EditorView.scrollIntoView(found[at].from, { y: 'nearest' }))
    view.dispatch({ effects: e })
  })
</script>

<div class="block" bind:this={host}></div>

<style>
  .block {
    padding: var(--sp-2); background: var(--bg); border: 1px solid var(--line); border-radius: var(--r-md);
    -webkit-user-select: text; user-select: text;
  }
</style>
