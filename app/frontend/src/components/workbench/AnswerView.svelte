<script lang="ts">
  // The answer to a question: an error, or rows as a table, or as columns when they suit a chart.
  import { answerLine } from '$lib/collection/workbench'
  import Button from '../ui/Button.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import RowsTable from './RowsTable.svelte'
  import type { WorkbenchAnswer } from '$lib/app/types'

  let {
    answer,
    shown = $bindable(''),
    heading = '',
    onfix,
    onshow,
  }: {
    answer: WorkbenchAnswer
    /** "" is the chart for an answer that sums something up, else the table. */
    shown?: '' | 'table' | 'chart'
    /** The name of the card the answer is in: it takes the place of the line that counts the rows. */
    heading?: string
    /** Put the suggested word in place of the marked part of the statement. */
    onfix?: () => void
    /** Select the marked part in the statement's box. */
    onshow?: () => void
  } = $props()

  // Columns stand side by side while they fit; more of them than that lie down, one to a line.
  const UPRIGHT = 8
  const TONES = ['var(--accent)', 'var(--c-teal)', 'var(--c-purple)', 'var(--c-amber)', 'var(--c-pink)', 'var(--c-green)']
  const HEIGHT = 120

  const summed = $derived((answer.steps ?? []).some((s) => s.kind === 'group' || s.kind === 'show'))
  const drawn = $derived(answer.chart && (shown || (summed ? 'chart' : 'table')) === 'chart' ? answer.chart : null)
</script>

{#if answer.error && !answer.problem}
  <p class="banner bad" role="alert">{answer.error}</p>
{:else if answer.error}
  {@const p = answer.problem}
  <div class="banner bad problem" role="alert">
    <b>{answer.error}</b>
    {#if p?.line}
      <div class="place">
        <span class="at-line">Line {p.line}, column {p.column}</span>
        <code>{p.before}<mark>{p.at || ' '}</mark>{p.after}</code>
      </div>
    {/if}
    {#if p?.hint}<span>{p.hint}</span>{/if}
    {#if p && ((p.fix && onfix) || (p.line && onshow))}
      <div class="row">
        {#if p.fix && onfix}<Button small variant="primary" onclick={onfix}>Use “{p.fix}”</Button>{/if}
        {#if p.line && onshow}<Button small onclick={onshow}>Show in statement</Button>{/if}
      </div>
    {/if}
  </div>
{:else}
  <div class="row between head">
    {#if heading}<h4>{heading}</h4>{/if}
    <small role="status" class:sr-only={heading}>{answerLine(answer)}</small>
    {#if answer.chart}
      <Segmented label="Show as" items={[{ id: 'chart', label: 'Chart' }, { id: 'table', label: 'Table' }]} value={drawn ? 'chart' : 'table'} onpick={(id) => (shown = id === 'chart' ? 'chart' : 'table')} />
    {/if}
  </div>
  {#if drawn}
    {@const chart = drawn}
    <figure>
      <figcaption class:sr-only={heading}>{chart.valueColumn} by {chart.labelColumn}</figcaption>
      {#if chart.labels.length <= UPRIGHT}
        <div class="colchart">
          {#each chart.labels as label, i (i)}
            <div style:--c={TONES[i % TONES.length]}><em>{chart.values[i]}</em><i style:height="{Math.max(2, (chart.share[i] ?? 0) * HEIGHT)}px"></i><span title={label}>{label || '(empty)'}</span></div>
          {/each}
        </div>
      {:else}
        {#each chart.labels as label, i (i)}
          <div class="bar-row">
            <span class="bar-label" title={label}>{label || '(empty)'}</span>
            <span class="bar" style:--c="var(--accent)"><i style:width="{(chart.share[i] ?? 0) * 100}%"></i></span>
            <span class="bar-value">{chart.values[i]}</span>
          </div>
        {/each}
      {/if}
    </figure>
  {:else if answer.columns.length}
    <RowsTable columns={answer.columns} rows={answer.rows} />
  {/if}
{/if}

<style>
  .head { min-height: var(--ctl-h); }
  .problem { display: flex; flex-direction: column; align-items: flex-start; gap: var(--sp-2); }
  .place { align-self: stretch; display: flex; flex-direction: column; gap: var(--sp-1); }
  .at-line { font-size: var(--fs-sm); color: var(--muted); }
  code { display: block; background: var(--bg); border-radius: var(--r-md); padding: var(--sp-2); font: var(--fs-sm) var(--mono); white-space: pre-wrap; color: var(--text); }
  mark { background: color-mix(in srgb, var(--fail) 35%, transparent); color: inherit; text-decoration: underline wavy var(--fail); border-radius: var(--r-sm); }
  figure { margin: 0; display: flex; flex-direction: column; gap: var(--sp-1-5); }
  figcaption { color: var(--muted); font-size: var(--fs-sm); }
  .bar-row { display: grid; grid-template-columns: minmax(6em, 14em) 1fr minmax(4em, auto); align-items: center; gap: var(--sp-2-5); font-size: var(--fs-sm); }
  .bar-label { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .bar-value { font-family: var(--mono); text-align: right; }
</style>
