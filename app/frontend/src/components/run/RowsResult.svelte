<script lang="ts">
  // The outcome of a run over rows of data: a line for each row, what it filled in, and what failed first. A row opens
  // its run. Before: the matrix varied one input, so a table of test data could not be run.
  import Button from '../ui/Button.svelte'
  import Mark from '../display/Mark.svelte'
  import { copy } from '$lib/ui/clip'
  import { stoppedNote } from '$lib/flow/matrixprogress'
  import type { MatrixView } from '$lib/app/types'

  let { matrix, onopen, onrerun }: { matrix: MatrixView; onopen: (run: string) => void; onrerun: (rows: number[]) => void } = $props()
  const rows = $derived(matrix.rows!)
  // The row's number is a cell's last label; what comes before it is the environment and scenario it ran in.
  const lines = $derived(matrix.cells.map((c) => ({ ...c, n: Number(c.labels[c.labels.length - 1]), where: c.labels.slice(0, -1).join(' · ') })))
  const failed = $derived([...new Set(lines.filter((l) => l.status !== 'passed').map((l) => l.n))])
  const mark = (s: string) => ({ passed: '✓', failed: '✗', error: '!', cancelled: '–' })[s] ?? '?'
</script>

<p class="result">{matrix.passed} of {matrix.cells.length} passed</p>
{#if matrix.cancelled}<p class="note" role="status">{stoppedNote(matrix)}</p>{/if}
<div class="scroll">
<table>
  <caption class="sr-only">Each row of data and how its run ended</caption>
  <thead><tr><th scope="col">Row</th>{#each rows.columns as c (c)}<th scope="col">{c}</th>{/each}<th scope="col">Result</th><th scope="col">First failure</th></tr></thead>
  <tbody>
    {#each lines as l (l.labels.join('·'))}
      <!-- The row's number is the button a keyboard reaches; a click anywhere on the row does the same. -->
      <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_noninteractive_element_interactions -->
      <tr class:opens={l.run} onclick={() => l.run && onopen(l.run)}>
        <th scope="row">
          {#if l.run}<Button variant="link" small title="Open this run" onclick={(e) => { e.stopPropagation(); onopen(l.run!) }}>{l.n}</Button>{:else}{l.n}{/if}
          {#if l.where}<span class="note">{l.where}</span>{/if}
        </th>
        {#each rows.values[l.n - 1] ?? [] as v, i (i)}<td>{#if v}{v}{:else}<span class="note">(empty)</span>{/if}</td>{/each}
        <td class="outcome {l.status}"><Mark g={mark(l.status)} /> {l.status}</td>
        <td class="why">{l.why ?? ''}</td>
      </tr>
    {/each}
  </tbody>
</table>
</div>
<div class="acts">
  <span class="note">Click a row to inspect that run.</span>
  {#if failed.length}<Button small onclick={() => onrerun(failed)}>Run failed rows</Button>{/if}
  <Button small onclick={() => void copy(rows.report, 'the report')}>Copy report</Button>
</div>

<style>
  .result { margin: var(--sp-1) 0 0; font-weight: var(--fw-strong); }
  table { border-collapse: collapse; font-size: var(--fs-sm); margin: var(--sp-1) 0; width: 100%; }
  .scroll { overflow-x: auto; }
  /* Before: a value could break anywhere, so a long failure text squeezed every other column to a letter a line. */
  th, td { border-bottom: 1px solid var(--line); padding: var(--sp-1) var(--sp-2); text-align: left; vertical-align: top; overflow-wrap: break-word; }
  thead th, tbody th, .outcome { white-space: nowrap; }
  thead th { color: var(--muted); font-weight: var(--fw-strong); }
  tbody th :global(button.link) { padding: 0; }
  tr.opens { cursor: pointer; }
  tr.opens:hover { background: var(--tint-hover); }
  .passed { color: var(--ok); }
  .failed { color: var(--fail-text); }
  .error { color: var(--warn); }
  .cancelled, .note { color: var(--muted); }
  .why { color: var(--muted); overflow-wrap: anywhere; min-width: 16ch; }
  .acts { display: flex; align-items: center; justify-content: flex-end; gap: var(--sp-2); flex-wrap: wrap; }
  .acts .note { margin-right: auto; font-size: var(--fs-sm); }
</style>
