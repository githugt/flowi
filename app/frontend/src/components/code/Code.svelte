<script lang="ts">
  // Code shown, not edited: a body, a message, a schema or a snippet, coloured like the editor.
  // These were plain text before, so JSON read as one grey block.
  // A text above HIGHLIGHT_LIMIT is shown by CodeBlock, a read-only CodeMirror view that draws only the lines in view:
  // colouring it all here would be thousands of spans in one <pre>, built before the first paint.
  import CodeBlock from './CodeBlock.svelte'
  import { guessLang, highlight, HIGHLIGHT_LIMIT, type CodeLang } from '$lib/code/highlight'
  import type { Found } from '$lib/response/textsearch'
  import { tick } from 'svelte'

  // `found` are the places of a search in the text and `at` the one it is at: drawn apart, and the one at scrolled to.
  let { text, lang, found = [], at = -1 }: { text: string; lang?: CodeLang; found?: readonly Found[]; at?: number } = $props()

  const language = $derived(lang ?? guessLang(text))
  const big = $derived(text.length > HIGHLIGHT_LIMIT)
  const segments = $derived(big ? [] : highlight(text, language))

  // The colouring cut again at the matches: a piece keeps its colour and says whether it is a match.
  interface Piece { text: string; cls: string; hit: boolean; current: boolean }
  const pieces = $derived.by<Piece[]>(() => {
    if (!found.length) return segments.map((s) => ({ ...s, hit: false, current: false }))
    const out: Piece[] = []
    let from = 0
    let f = 0
    for (const seg of segments) {
      const end = from + seg.text.length
      let pos = from
      while (pos < end) {
        while (f < found.length && found[f].to <= pos) f++
        const m = found[f]
        if (!m || m.from >= end) {
          out.push({ text: text.slice(pos, end), cls: seg.cls, hit: false, current: false })
          pos = end
        } else if (m.from > pos) {
          out.push({ text: text.slice(pos, m.from), cls: seg.cls, hit: false, current: false })
          pos = m.from
        } else {
          const to = Math.min(m.to, end)
          out.push({ text: text.slice(pos, to), cls: seg.cls, hit: true, current: f === at })
          pos = to
        }
      }
      from = end
    }
    return out
  })
  let pre = $state<HTMLElement>()
  $effect(() => {
    if (at < 0 || !pre) return
    void tick().then(() => pre?.querySelector('.find-current')?.scrollIntoView({ block: 'nearest' }))
  })
</script>

{#if big}
  <CodeBlock {text} lang={language} {found} {at} />
{:else}
  <pre class="code" bind:this={pre}>{#each pieces as s}{#if s.hit}<mark class="find-hit" class:find-current={s.current}><span class={s.cls}>{s.text}</span></mark>{:else if s.cls}<span class={s.cls}>{s.text}</span>{:else}{s.text}{/if}{/each}</pre>
{/if}

<style>
  .code {
    margin: 0; padding: var(--sp-2); background: var(--bg); border: 1px solid var(--line); border-radius: var(--r-md);
    font: var(--fs-sm)/1.45 var(--mono); white-space: pre-wrap; word-break: break-word; overflow: auto;
    -webkit-user-select: text; user-select: text;
  }
  .find-hit { background: color-mix(in srgb, var(--warn) 30%, transparent); color: inherit; border-radius: var(--r-sm); }
  .find-hit.find-current { background: color-mix(in srgb, var(--accent) 50%, transparent); }
</style>
