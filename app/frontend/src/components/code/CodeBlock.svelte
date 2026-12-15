<script lang="ts">
  // A big text shown, not edited: a read-only CodeMirror view. CodeMirror draws and colours only the lines in view, as
  // you scroll, so a 256 KB body costs what a screenful costs. Code.svelte uses it above HIGHLIGHT_LIMIT, where colouring
  // the whole text into one <pre> would put tens of thousands of spans in the page (and, before, left the text uncoloured).
  import { EditorView } from 'codemirror'
  import { EditorState } from '@codemirror/state'
  import { Decoration, MatchDecorator, ViewPlugin, type DecorationSet, type ViewUpdate } from '@codemirror/view'
  import { syntaxHighlighting } from '@codemirror/language'
  import { classHighlighter } from '@lezer/highlight'
  import { yaml } from '@codemirror/lang-yaml'
  import { json } from '@codemirror/lang-json'
  import { onMount } from 'svelte'
  import { xmlLanguage } from '$lib/code/xmllang'
  import { sqlLanguage } from '$lib/code/sqllang'
  import { graphqlLanguage } from '$lib/code/graphqllang'
  import { templatePattern, type CodeLang } from '$lib/code/highlight'

  let { text, lang }: { text: string; lang: CodeLang } = $props()

  let host: HTMLDivElement
  let view: EditorView | undefined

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

  // The colours come from the theme's tokens, like the editor's. The view grows with its text, so the page around it
  // scrolls, as it does around a <pre>; CodeMirror still draws only what is in view.
  const theme = EditorView.theme({
    '&': { backgroundColor: 'var(--bg)', color: 'var(--text)' },
    '&.cm-focused': { outline: 'none' },
    '.cm-scroller': { fontFamily: 'var(--mono)', fontSize: 'var(--fs-sm)', lineHeight: '1.45', overflow: 'visible' },
    '.cm-content': { padding: '0' },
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
</script>

<div class="block" bind:this={host}></div>

<style>
  .block {
    padding: var(--sp-2); background: var(--bg); border: 1px solid var(--line); border-radius: var(--r-md);
    -webkit-user-select: text; user-select: text;
  }
</style>
