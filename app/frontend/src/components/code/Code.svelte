<script lang="ts">
  // Code shown, not edited: a body, a message, a schema or a snippet, coloured like the editor.
  // These were plain text before, so JSON read as one grey block.
  // A text above HIGHLIGHT_LIMIT is shown by CodeBlock, a read-only CodeMirror view that draws only the lines in view:
  // colouring it all here would be thousands of spans in one <pre>, built before the first paint.
  import CodeBlock from './CodeBlock.svelte'
  import { guessLang, highlight, HIGHLIGHT_LIMIT, type CodeLang } from '$lib/code/highlight'

  let { text, lang }: { text: string; lang?: CodeLang } = $props()

  const language = $derived(lang ?? guessLang(text))
  const big = $derived(text.length > HIGHLIGHT_LIMIT)
  const segments = $derived(big ? [] : highlight(text, language))
</script>

{#if big}
  <CodeBlock {text} lang={language} />
{:else}
  <pre class="code">{#each segments as s}{#if s.cls}<span class={s.cls}>{s.text}</span>{:else}{s.text}{/if}{/each}</pre>
{/if}

<style>
  .code {
    margin: 0; padding: var(--sp-2); background: var(--bg); border: 1px solid var(--line); border-radius: var(--r-md);
    font: var(--fs-sm)/1.45 var(--mono); white-space: pre-wrap; word-break: break-word; overflow: auto;
    -webkit-user-select: text; user-select: text;
  }
</style>
