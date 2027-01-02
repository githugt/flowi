<script lang="ts">
  // A coloured code box for a body or a message: AreaField's place and props, with the code editor
  // inside. Bodies were plain text areas, so JSON and its {{templates}} showed uncoloured.
  import type { ComponentProps } from 'svelte'
  import CodeEditor from './CodeEditor.svelte'
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import VariableCard from '../env/VariableCard.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import type { CodeLang } from '$lib/code/highlight'

  let {
    value,
    oninput,
    lang = 'json',
    label = '',
    name = '',
    minHeight = 140,
    empty,
    keep = '',
    wrap = false,
    suggest,
    completer,
    spans,
    marks,
    markFocus,
    onfixmark,
    cardNode = '',
  }: {
    value: string
    oninput: (text: string) => void
    lang?: CodeLang
    label?: string
    /** The spoken name when there is no visible label. */
    name?: string
    minHeight?: number
    /** Drawn inside the box while it is empty and not focused; a click goes through to the editor. */
    empty?: { icon: string; title: string; hint: string; tone?: string }
    /** Passed to the editor: where its undo history is kept across a tab switch, whether long lines wrap, and the template completion and marks. */
    keep?: string
    wrap?: boolean
    suggest?: ComponentProps<typeof CodeEditor>['suggest']
    completer?: ComponentProps<typeof CodeEditor>['completer']
    spans?: ComponentProps<typeof CodeEditor>['spans']
    /** Lines the server rejected, drawn on them (see CodeEditor), and the one to light up. */
    marks?: ComponentProps<typeof CodeEditor>['marks']
    markFocus?: number
    onfixmark?: (index: number) => void
    /** The request being edited. With it, Ctrl- or Cmd-clicking a {{variable}}, or Alt+Enter with the caret in one, opens its card (VariableCard), which can offer the requests that return a missing value. */
    cardNode?: string
  } = $props()
  let card = $state<{ expr: string; at: { x: number; y: number } } | null>(null)

  let focused = $state(false)
  let editor = $state<CodeEditor>()
</script>

<div class="f">
  {#if label}<span class="label">{label}</span>{/if}
  <div
    class="box"
    class:focus={focused}
    style:min-height={`${minHeight}px`}
    onfocusin={() => (focused = true)}
    onfocusout={() => (focused = false)}
    role="presentation"
  >
    <CodeEditor bind:this={editor} label={label || name} {value} {lang} {keep} {wrap} {suggest} {completer} {spans} {marks} {markFocus} {onfixmark} onvariable={cardNode ? (expr, at) => (card = { expr, at }) : undefined} hint={cardNode ? async (expr) => (await RequestService.VariableHint(expr)).text : undefined} holdWhileFocused onchange={oninput} />
    {#if empty && !value && !focused}
      <button class="inside" type="button" tabindex="-1" aria-label={empty.title} onclick={() => editor?.focus()}>
        <EmptyState icon={empty.icon} title={empty.title} hint={empty.hint} tone={empty.tone} compact />
      </button>
    {/if}
  </div>
</div>
{#if card}<VariableCard expr={card.expr} node={cardNode} at={card.at} onclose={() => (card = null)} />{/if}

<style>
  .f { display: flex; flex-direction: column; gap: var(--sp-1); flex: 1; min-height: 0; }
  .label { color: var(--muted); font-size: var(--fs-sm); }
  .box { position: relative; flex: 1; min-height: 0; display: flex; flex-direction: column; border: 1px solid var(--line); border-radius: var(--r-md); overflow: hidden; }
  .box.focus { border-color: var(--accent); }
  .inside { position: absolute; inset: 0; display: flex; background: var(--bg); border: 0; padding: 0; color: inherit; font: inherit; cursor: text; }
</style>
