<script lang="ts">
  // The results of a request's `trace:` checks after a send or run, under the assertion results: a mark, the check and
  // what the trace showed. A trace check that could not be judged (no tracing backend, the trace never arrived) says so
  // in its own words, apart from one that failed.
  import Mark from '../display/Mark.svelte'
  import { traceResults, traceVerdictWord, type CheckLine } from '$lib/checks/tracechecks'

  let { results }: { results: CheckLine[] | null | undefined } = $props()
  const rows = $derived(traceResults(results))
  const mark = (v: string) => (v === 'passed' ? '✓' : v === 'failed' ? '✗' : '!')
</script>

{#if rows.length}
  <div class="trace" role="group" aria-label="Trace checks">
    <h4>Trace checks</h4>
    <!-- Keyed by place: the same check can be written twice. -->
    {#each rows as r, i (i)}
      <div class="row" class:ok={r.verdict === 'passed'} class:bad={r.verdict === 'failed'} class:warn={r.verdict !== 'passed' && r.verdict !== 'failed'}>
        <span class="tick" title={traceVerdictWord(r.verdict)}><Mark g={mark(r.verdict)} /></span>
        <div class="main">
          <code>{r.line}</code>
          {#if r.note}<span class="note">{r.note}</span>{/if}
        </div>
      </div>
    {/each}
  </div>
{/if}

<style>
  .trace { margin-top: var(--sp-2); }
  h4 { margin: 0 0 var(--sp-1); font-size: var(--fs-sm); color: var(--muted); }
  .row { display: flex; gap: var(--sp-2); padding: var(--sp-1) 0; border-top: 1px solid var(--line); }
  .tick { flex: none; }
  .ok .tick { color: var(--ok-text); }
  .bad .tick { color: var(--fail-text); }
  .warn .tick { color: var(--warn-text); }
  .main { display: flex; flex-direction: column; gap: var(--sp-1); min-width: 0; }
  code { font: var(--fs-sm) var(--mono); overflow-wrap: anywhere; }
  .note { color: var(--muted); font-size: var(--fs-sm); }
</style>
