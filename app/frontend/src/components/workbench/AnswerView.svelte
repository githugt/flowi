<script lang="ts">
  // The answer to a question: an error, or rows as a table, or as bars when they suit a chart.
  import { answerLine, isNull } from '$lib/collection/workbench'
  import Segmented from '../ui/Segmented.svelte'
  import type { WorkbenchAnswer } from '$lib/app/types'

  let { answer, shown = $bindable('table') }: { answer: WorkbenchAnswer; shown?: 'table' | 'chart' } = $props()
</script>

{#if answer.error}
  <p class="bad" role="alert">{answer.error}</p>
{:else}
  <div class="line">
    <span class="muted" role="status">{answerLine(answer)}</span>
    {#if answer.chart}
      <Segmented label="Show as" items={[{ id: 'table', label: 'Table' }, { id: 'chart', label: 'Chart' }]} value={shown} onpick={(id) => (shown = id === 'chart' ? 'chart' : 'table')} />
    {/if}
  </div>
  {#if shown === 'chart' && answer.chart}
    {@const chart = answer.chart}
    <figure class="chart">
      <figcaption class="muted">{chart.valueColumn} by {chart.labelColumn}</figcaption>
      {#each chart.labels as label, i (i)}
        <div class="bar-row">
          <span class="bar-label" title={label}>{label || '(empty)'}</span>
          <span class="track"><span class="bar" style:width="{chart.share[i] * 100}%"></span></span>
          <span class="bar-value">{chart.values[i]}</span>
        </div>
      {/each}
    </figure>
  {:else if answer.columns.length}
    <div class="scroll">
      <table>
        <!-- By position: a written join can give two columns one name. -->
        <thead><tr>{#each answer.columns as col, c (c)}<th scope="col">{col}</th>{/each}</tr></thead>
        <tbody>
          {#each answer.rows as row, r (r)}
            <tr>{#each row as cell, c (c)}<td class:null={isNull(cell)}>{isNull(cell) ? '' : cell}</td>{/each}</tr>
          {/each}
        </tbody>
      </table>
    </div>
  {/if}
{/if}

<style>
  .muted { color: var(--muted); font-size: var(--fs-sm); margin: 0; }
  .line { display: flex; align-items: center; gap: var(--sp-3); margin: var(--sp-2) 0; }
  .bad { color: var(--fail-text); font-size: var(--fs-sm); margin: var(--sp-2) 0; overflow-wrap: anywhere; }
  .scroll { overflow: auto; max-height: 55vh; border: 1px solid var(--line); border-radius: var(--r-md); }
  table { border-collapse: collapse; font-size: var(--fs-sm); width: 100%; }
  th, td { text-align: left; padding: var(--sp-1) var(--sp-2-5); border-bottom: 1px solid var(--line); white-space: nowrap; font-family: var(--mono); max-width: 28em; overflow: hidden; text-overflow: ellipsis; }
  th { position: sticky; top: 0; background: var(--panel); color: var(--muted); font-weight: var(--fw-strong); }
  td.null::after { content: 'null'; color: var(--muted); font-style: italic; }
  .chart { margin: var(--sp-2) 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .bar-row { display: grid; grid-template-columns: minmax(6em, 14em) 1fr minmax(4em, auto); align-items: center; gap: var(--sp-2-5); font-size: var(--fs-sm); }
  .bar-label { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .track { display: block; background: var(--sunk); border-radius: var(--r-sm); height: var(--sp-3); }
  .bar { display: block; height: 100%; background: var(--accent); border-radius: var(--r-sm); min-width: 1px; }
  .bar-value { font-family: var(--mono); text-align: right; }
</style>
