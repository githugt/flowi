<script lang="ts">
  // Ask a response a question. A response a request kept (its last answer, a saved one, a pinned example) becomes a table: its
  // list of records, one row each. SQL runs over the tables of up to four responses, so two lists can be joined; a JSONPath
  // reads one. The answer is a table, and a bar chart when its rows suit one. Nothing is changed or sent: the responses are
  // read from what is already saved, and a statement that would write is refused.
  import { onMount } from 'svelte'
  import { WorkbenchService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import { MAX_SOURCES, answerLine, canAsk, isNull, starter, tableLine, toggle, type Picked } from '$lib/collection/workbench'
  import AreaField from '../ui/AreaField.svelte'
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import type { WorkbenchAnswer, WorkbenchChoice, WorkbenchView } from '$lib/app/types'

  let view = $state<WorkbenchView>({ choices: [] })
  let loaded = $state(false)
  let picked = $state<Picked[]>([])
  let mode = $state<'sql' | 'path'>('sql')
  let statement = $state('')
  let answer = $state<WorkbenchAnswer | null>(null)
  let shown = $state<'table' | 'chart'>('table')
  let busy = $state(false)

  onMount(() => {
    void (async () => {
      try {
        view = await WorkbenchService.State()
      } catch (e) {
        ui.toast(String((e as Error)?.message ?? e).replace(/^Error: /, ''), 'error')
      }
      loaded = true
    })()
  })

  const isPicked = (c: WorkbenchChoice) => picked.some((p) => p.choice === c.id)
  function pick(c: WorkbenchChoice) {
    const wasEmpty = picked.length === 0
    picked = toggle(picked, c)
    // The first pick fills in a statement to run, unless one has been written.
    if (wasEmpty && picked.length && !statement.trim()) statement = starter(mode, picked[0].name)
  }
  function setMode(next: string) {
    const was = mode
    mode = next === 'path' ? 'path' : 'sql'
    // A statement still as the starter gave it follows the mode; a written one stays.
    if (!statement.trim() || statement === starter(was, picked[0]?.name ?? '')) statement = picked.length ? starter(mode, picked[0].name) : ''
  }

  const ready = $derived(canAsk(picked, statement) && !busy)

  async function ask() {
    if (!ready) return
    busy = true
    try {
      answer = await WorkbenchService.Ask({ sources: picked, mode, statement })
      shown = answer.chart && !answer.error ? shown : 'table'
    } catch (e) {
      ui.toast(String((e as Error)?.message ?? e).replace(/^Error: /, ''), 'error')
    } finally {
      busy = false
    }
  }
  function onkey(e: KeyboardEvent) {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault()
      void ask()
    }
  }
</script>

<div class="page shell-page">
  <p class="note">
    Pick the responses to ask about (up to {MAX_SOURCES}). Each becomes a table named in the box beside it: the list of records in its body, one row each, with nested objects as columns
    (<code>address_city</code>). SQL can join them; a JSONPath reads the first. Only what is already saved is read, and nothing is changed.
  </p>

  {#if loaded && !view.choices.length}
    <EmptyState icon="table" title="No saved responses yet" hint="Send a request and its answer is kept; it shows up here to ask." compact />
  {:else}
    <ul class="choices" aria-label="Responses to ask about">
      {#each view.choices as c (c.id)}
        <li>
          <Checkbox checked={isPicked(c)} onchange={() => pick(c)} disabled={!isPicked(c) && picked.length >= MAX_SOURCES} label={`${c.request}, ${c.what}`}>
            <span class="req">{c.request}</span> <span class="muted">{c.path} · {c.collection} · {c.what}</span>
          </Checkbox>
          {#if isPicked(c)}
            {@const p = picked.find((x) => x.choice === c.id)}
            {#if p}<span class="as">as <TextInput bind:value={p.name} mono label={`Table name for ${c.request}`} style="width: 12em" /></span>{/if}
          {/if}
        </li>
      {/each}
    </ul>

    <div class="ask" onkeydown={onkey} role="presentation">
      <div class="tools">
        <Segmented label="How to read the statement" items={[{ id: 'sql', label: 'SQL' }, { id: 'path', label: 'JSONPath' }]} value={mode} onpick={setMode} />
        <span class="muted hint">Ctrl+Enter runs it</span>
        <span class="shell-spacer"></span>
        <Button variant="primary" disabled={!ready} aria-busy={busy} onclick={() => void ask()}>{busy ? 'Running…' : 'Run'}</Button>
      </div>
      <AreaField label="Statement" value={statement} oninput={(t) => (statement = t)} rows={5} placeholder={mode === 'sql' ? 'SELECT * FROM … JOIN …' : '$.data[*].id'} />
    </div>

    {#if answer}
      {#if answer.error}<p class="bad" role="alert">{answer.error}</p>{/if}
      {#if answer.tables.length}
        <ul class="tables" aria-label="The tables">
          {#each answer.tables as t (t.name)}<li class="muted">{tableLine(t)}</li>{/each}
        </ul>
      {/if}
      {#if !answer.error}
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
              <thead><tr>{#each answer.columns as col (col)}<th scope="col">{col}</th>{/each}</tr></thead>
              <tbody>
                {#each answer.rows as row, r (r)}
                  <tr>{#each row as cell, c (c)}<td class:null={isNull(cell)}>{isNull(cell) ? '' : cell}</td>{/each}</tr>
                {/each}
              </tbody>
            </table>
          </div>
        {/if}
      {/if}
    {/if}
  {/if}
</div>

<style>
  .note, .muted { color: var(--muted); font-size: var(--fs-sm); margin: 0 0 var(--sp-1); }
  .choices { list-style: none; margin: var(--sp-2) 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1-5); }
  .choices li { display: flex; align-items: center; gap: var(--sp-3); flex-wrap: wrap; font-size: var(--fs-sm); }
  .req { font-weight: var(--fw-strong); }
  .as { display: inline-flex; align-items: center; gap: var(--sp-1-5); color: var(--muted); }
  .ask { display: flex; flex-direction: column; gap: var(--sp-2); margin: var(--sp-3) 0; }
  .tools { display: flex; align-items: center; gap: var(--sp-2-5); }
  .hint { margin: 0; }
  .tables { list-style: none; margin: var(--sp-2) 0; padding: 0; }
  .tables li { margin: 0; font-family: var(--mono); overflow-wrap: anywhere; }
  .line { display: flex; align-items: center; gap: var(--sp-3); margin: var(--sp-2) 0; }
  .line .muted { margin: 0; }
  .bad { color: var(--fail-text); font-size: var(--fs-sm); margin: var(--sp-2) 0 0; overflow-wrap: anywhere; }
  .scroll { overflow: auto; max-height: 60vh; border: 1px solid var(--line); border-radius: var(--r-md); }
  table { border-collapse: collapse; font-size: var(--fs-sm); width: 100%; }
  th, td { text-align: left; padding: var(--sp-1) var(--sp-2-5); border-bottom: 1px solid var(--line); white-space: nowrap; font-family: var(--mono); }
  th { position: sticky; top: 0; background: var(--panel); color: var(--muted); font-weight: var(--fw-strong); }
  td.null::after { content: 'null'; color: var(--muted); font-style: italic; }
  .chart { margin: var(--sp-2) 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .bar-row { display: grid; grid-template-columns: minmax(6em, 14em) 1fr minmax(4em, auto); align-items: center; gap: var(--sp-2-5); font-size: var(--fs-sm); }
  .bar-label { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .track { display: block; background: var(--sunk); border-radius: var(--r-sm); height: var(--sp-3); }
  .bar { display: block; height: 100%; background: var(--accent); border-radius: var(--r-sm); min-width: 1px; }
  .bar-value { font-family: var(--mono); text-align: right; }
  code { font: var(--fs-sm) var(--mono); }
</style>
