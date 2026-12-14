<script lang="ts">
  // What the response check (validate_responses) found: a status, content type or body the API description does not
  // document. Shown apart from the other notes on a response or a step, each marked as a failure (the step failed),
  // a warning (it was only noted) or a notice (nothing to check against), with its FLW-CONF code.
  import Mark from '../display/Mark.svelte'
  import type { ConformanceFinding } from '$lib/app/types'

  let { findings }: { findings: ConformanceFinding[] | null | undefined } = $props()
  // Go sends failure, warning or notice; anything else reads as a notice.
  const mark: Record<string, string> = { failure: '✗', warning: '⚠', notice: '·' }
  const word: Record<string, string> = { failure: 'Does not conform', warning: 'Conformance warning', notice: 'Conformance' }
</script>

{#if findings?.length}
  <div class="conf" role="group" aria-label="Conformance with the API description">
    {#each findings as f (f.code + f.text)}
      <p class="item {f.severity}" role={f.severity === 'failure' ? 'alert' : 'note'}>
        <span class="tag" title={word[f.severity] ?? word.notice}><Mark g={mark[f.severity] ?? mark.notice} /> {f.label}</span>
        <span class="text">{f.text}</span>
        <code class="code">{f.code}</code>
      </p>
    {/each}
  </div>
{/if}

<style>
  .conf { display: flex; flex-direction: column; gap: var(--sp-1); }
  .item { margin: 0; display: flex; flex-wrap: wrap; gap: var(--sp-1) var(--sp-2); align-items: baseline; padding: var(--sp-1) var(--sp-2); border-radius: var(--r-md); border: 1px solid var(--line); font-size: var(--fs-sm); }
  .failure { background: var(--fail-t); border-color: var(--fail); }
  .warning { background: var(--warn-t); }
  .tag { font-weight: var(--fw-strong); }
  .failure .tag { color: var(--fail-text); }
  .warning .tag { color: var(--warn-text); }
  .text { flex: 1; min-width: 12em; overflow-wrap: anywhere; }
  .code { color: var(--muted); font: var(--fs-sm) var(--mono); }
</style>
