<script lang="ts">
  // The load test of the Run tab: virtual users run the kept flow turn after turn for the time asked, and the window
  // shows how it goes: the users, how fast the turns come, the p95 time and the errors, second by second; at the end,
  // whether each limit held and how each step did next to the test before. Go runs it (lib/load_api.go); this draws it.
  import { onMount } from 'svelte'
    import { addLimit, changeText, changeTone, chartRows, csvExample, durationText, LIMIT_EXAMPLES, leftText, lengthText, loadHeadline, msText, rowCount, sawText, shareText, stepLimit } from '$lib/run/load'
  import { load } from '$lib/run/loadstate.svelte'
  import type { RunWindow } from '$lib/run/runner'
  import AreaField from '../ui/AreaField.svelte'
  import Button from '../ui/Button.svelte'
  import Field from '../ui/Field.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Icon from '../display/Icon.svelte'

  let { view }: { view: RunWindow } = $props()
  onMount(() => void load.watch())

  const lv = $derived(load.view)
  const phase = $derived(lv?.phase ?? 'idle')
  const result = $derived(lv?.result ?? null)
  const series = $derived(lv?.series ?? [])
  const W = 320
  const H = 44
  const rows = $derived(chartRows(series, lv?.total ?? 1, W, H))
  const last = $derived(series.at(-1))
  const summary = $derived(
    last ? `${last.vus} users, ${Math.round(last.perSecond)} turns a second, ${lv?.errors ?? 0} failed turns so far` : 'No second of the test has been measured yet.',
  )
  // The steps a limit can name, with the id the flow knows each by, and the inputs a CSV column can fill.
  const stepRows = $derived(view.groups.flatMap((g) => g.steps).filter((r) => r.on && r.node))
  const inputNames = $derived(view.inputs.map((i) => i.name))
  const dataRows = $derived(rowCount(load.form.data))
  const needName = $derived(view.protected)
  const pct = $derived(lv && lv.total ? Math.min(100, (lv.elapsed / lv.total) * 100) : 0)
</script>

<div class="load">
  {#if phase === 'idle'}
    <p class="hint">Runs the flow with many virtual users at once, each one turn after another, and measures how long the turns take. It runs the list as it is now, so nothing needs saving first.</p>
    <div class="grid">
      <Field label="Virtual users"><TextInput bind:value={load.form.vus} label="Virtual users" inputmode="numeric" /></Field>
      <Field label="Ramp up (s)"><TextInput bind:value={load.form.ramp} label="Seconds to bring the users in" inputmode="numeric" /></Field>
      <Field label="Hold (s)"><TextInput bind:value={load.form.hold} label="Seconds to hold all users" inputmode="numeric" /></Field>
      <Field label="Think time (ms)"><TextInput bind:value={load.form.think} label="Milliseconds a user waits between turns" inputmode="numeric" /></Field>
    </div>
    <p class="hint">Takes about {lengthText(load.form)}. Users start evenly over the ramp, then all run until the hold is over.</p>

    <Field label="Pass only if (one limit a line)">
      <AreaField rows={3} value={load.form.limits} oninput={(t) => (load.form.limits = t)} placeholder="p95<500ms&#10;errors<1%" />
    </Field>
    <details class="help">
      <summary>What can I write here?</summary>
      <p>A limit is a measure, a <code>&lt;</code> and a ceiling. The test passes only when every limit holds; with none, it passes when no turn fails. A turn is one whole run of the list by one user. Click one to add it.</p>
      <ul class="examples">
        {#each LIMIT_EXAMPLES as e (e.text)}
          <li><Button type="button" small variant="ghost" onclick={() => (load.form.limits = addLimit(load.form.limits, e.text))}><code>{e.text}</code></Button><span>{e.says}</span></li>
        {/each}
      </ul>
      <p>Measures: <code>avg</code> <code>p50</code> <code>p90</code> <code>p95</code> <code>p99</code> <code>max</code> take a time (<code>500ms</code>, <code>1.5s</code>); <code>errors</code> takes a share (<code>1%</code>). p95 means "95 of every 100 turns were faster than this".</p>
      {#if stepRows.length}
        <p>For one step instead of the whole turn, put its id first. Click a step to add a limit for it:</p>
        <ul class="examples">
          {#each stepRows as r (r.id)}
            <li><Button type="button" small variant="ghost" onclick={() => (load.form.limits = addLimit(load.form.limits, stepLimit(r.node)))}><code>{stepLimit(r.node)}</code></Button><span>{r.name}</span></li>
          {/each}
        </ul>
      {/if}
    </details>

    <Field label="Data for the flow's inputs (CSV, optional)">
      <AreaField rows={4} value={load.form.data} oninput={(t) => (load.form.data = t)} placeholder="user,plan&#10;ada,pro&#10;grace,free" />
    </Field>
    <details class="help">
      <summary>How does the data work?{#if dataRows} · {dataRows} {dataRows === 1 ? 'row' : 'rows'}{/if}</summary>
      <p>Without data, every turn uses the same input values from above. With data, the first line names the inputs and each line after it is one set of values. Each turn takes the next row, and goes back to the first after the last, so many users can each act as someone else.</p>
      <p>{#if inputNames.length}This list's inputs: {#each inputNames as n, i (n)}{i ? ', ' : ''}<code>{n}</code>{/each}. Use their names as the column names; a row's value wins over the one typed above.{:else}This list has no inputs yet, so a column has nothing to fill. Name a column after an input of the flow.{/if}</p>
      <Button type="button" small onclick={() => (load.form.data = csvExample(inputNames))}>Start from an example</Button>
    </details>
    {#if needName}
      <div class="note warn" role="note">
        <Icon name="alert" size="sm" />
        <div>
          <b>{view.env} asks before it changes data.</b> A load test sends a great many requests to it. Type its name to go on.
          <TextInput bind:value={load.form.confirm} label={`Type ${view.env} to confirm`} placeholder={view.env} />
        </div>
      </div>
    {/if}
    {#if load.refused}<p class="hint bad" role="alert">{load.refused}</p>{/if}
  {:else}
    <div class="head" aria-live="polite">
      {#if phase === 'running'}
        <b>Running</b><span class="muted">{durationText(lv?.elapsed ?? 0)} of {durationText(lv?.total ?? 0)} · {leftText(lv!)}</span>
      {:else}
        <b class={result?.passed ? 'ok' : 'fail'}>{loadHeadline(lv!)}</b>
        <span class="muted">{lv?.turns ?? 0} turns · {durationText(lv?.elapsed ?? 0)} · {lv?.env}</span>
      {/if}
    </div>
    {#if phase === 'running'}<div class="bar" role="progressbar" aria-label="Load test progress" aria-valuenow={Math.round(pct)} aria-valuemin="0" aria-valuemax="100"><span style:width="{pct}%"></span></div>{/if}

    <figure class="chart" aria-label={summary}>
      {#each rows as r (r.key)}
        <div class="mini">
          <div class="mhead">
            <span class="mname {r.key}" title={r.about}>{r.name}</span>
            <span class="mnow">{r.now}</span>
            <span class="mpeak">highest {r.peak}</span>
          </div>
          <svg viewBox="0 0 {W} {H}" preserveAspectRatio="none" aria-hidden="true">
            <line x1="0" y1={H} x2={W} y2={H} class="base" />
            <polyline class={r.key} points={r.points} />
          </svg>
        </div>
      {/each}
      <figcaption>Each line runs from zero to its own highest value, so read the numbers above it, not the heights against each other.</figcaption>
    </figure>

    {#if result}
      {#if result.thresholds.length}
        <ul class="limits" aria-label="Limits">
          {#each result.thresholds as t (t.text)}
            <li class={t.passed ? 'ok' : 'fail'}><Icon name={t.passed ? 'check' : 'cross'} size="sm" /><code>{t.text}</code><span>saw {sawText(t)}</span></li>
          {/each}
        </ul>
      {/if}
      {#if result.failures?.length}
        <!-- Before: a test could end at 100% failed without a word about why. -->
        <h4 class="why">Why turns failed</h4>
        <ul class="failures" aria-label="Why turns failed">
          {#each result.failures as f (f.step + f.reason)}
            <li><span class="fail">{f.count}×</span><span>{#if f.step}<b>{f.step}</b>:{' '}{/if}{f.reason}</span></li>
          {/each}
        </ul>
      {/if}
      <table class="steps">
        <caption class="sr">Each step of the flow over the whole test</caption>
        <thead><tr><th scope="col">Step</th><th scope="col" class="n">p50</th><th scope="col" class="n">p95</th><th scope="col" class="n">p99</th><th scope="col" class="n">Failed</th>{#if lv?.hasBaseline}<th scope="col" class="n">p95 vs last test</th>{/if}</tr></thead>
        <tbody>
          <tr class="all"><th scope="row">Whole turn</th><td class="n">{msText(result.turns.p50)}</td><td class="n">{msText(result.turns.p95)}</td><td class="n">{msText(result.turns.p99)}</td><td class="n">{shareText(result.turns.count ? result.turns.errors / result.turns.count : 0)}</td>{#if lv?.hasBaseline}<td></td>{/if}</tr>
          {#each lv?.steps ?? [] as s (s.id)}
            <tr><th scope="row">{s.name}</th><td class="n">{msText(s.p50)}</td><td class="n">{msText(s.p95)}</td><td class="n">{msText(s.p99)}</td><td class="n">{shareText(s.count ? s.errors / s.count : 0)}</td>{#if lv?.hasBaseline}<td class="n {changeTone(s)}">{changeText(s)}</td>{/if}</tr>
          {/each}
        </tbody>
      </table>
    {/if}
    {#if phase === 'finished'}<div class="acts"><Button type="button" small onclick={() => void load.clear()}>New test</Button></div>{/if}
  {/if}
</div>

<style>
  .load { display: flex; flex-direction: column; gap: var(--sp-3); }
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(140px, 1fr)); gap: var(--sp-3); }
  .hint { margin: 0; color: var(--muted); font-size: var(--fs-sm); line-height: 1.45; }
  .hint.bad { color: var(--fail-text); }
  .muted { color: var(--muted); font-size: var(--fs-sm); }
  .head { display: flex; flex-wrap: wrap; gap: var(--sp-2) var(--sp-3); align-items: baseline; }
  .head b { font-size: var(--fs-lg); font-weight: var(--fw-strong); }
  .ok { color: var(--ok-text); }
  .fail { color: var(--fail-text); }
  .bar { height: 4px; border-radius: var(--r-pill, 99px); background: var(--line); overflow: hidden; }
  .bar span { display: block; height: 100%; background: var(--accent); }
  .chart { margin: 0; border: 1px solid var(--line); border-radius: var(--r-md); padding: var(--sp-2) var(--sp-3); background: var(--panel); display: flex; flex-direction: column; gap: var(--sp-2); }
  .mhead { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-1) var(--sp-3); font-size: var(--fs-sm); }
  .mname { color: var(--muted); }
  .mname::before { content: ''; display: inline-block; width: 14px; border-top: 2px solid; margin-right: var(--sp-1); vertical-align: middle; }
  .mname.p95::before { border-color: var(--warn); }
  .mname.rate::before { border-color: var(--info); }
  .mname.users::before { border-color: var(--muted); border-top-style: dashed; }
  .mnow { font-weight: var(--fw-strong); font-variant-numeric: tabular-nums; }
  .mpeak { margin-left: auto; color: var(--muted); font-variant-numeric: tabular-nums; }
  .chart svg { width: 100%; height: 44px; display: block; overflow: visible; }
  .base { stroke: var(--line); stroke-width: 1; vector-effect: non-scaling-stroke; }
  polyline { fill: none; stroke-width: 2; vector-effect: non-scaling-stroke; stroke-linejoin: round; }
  polyline.p95 { stroke: var(--warn); }
  polyline.rate { stroke: var(--info); }
  polyline.users { stroke: var(--muted); stroke-dasharray: 4 3; }
  figcaption { font-size: var(--fs-sm); color: var(--muted); }
  .help { font-size: var(--fs-sm); color: var(--muted); }
  .help summary { cursor: pointer; color: var(--text); }
  .help p { margin: var(--sp-2) 0 0; line-height: 1.45; }
  .help code { font-family: var(--mono); color: var(--text); }
  .examples { list-style: none; margin: var(--sp-2) 0 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .examples li { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-2); }
  .help > :global(button) { margin-top: var(--sp-2); }
  .limits { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); }
  .limits li { display: flex; align-items: center; gap: var(--sp-2); }
  .limits span { margin-left: auto; color: var(--muted); font-size: var(--fs-sm); }
  .why { margin: 0; font-size: var(--fs-sm); font-weight: var(--fw-strong); }
  .failures { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); font-size: var(--fs-sm); }
  .failures li { display: flex; gap: var(--sp-2); overflow-wrap: anywhere; }
  .failures li > span:first-child { font-variant-numeric: tabular-nums; flex: none; }
  .steps { border-collapse: collapse; width: 100%; font-size: var(--fs-sm); }
  .steps th, .steps td { padding: var(--sp-1) var(--sp-2); border-bottom: 1px solid var(--line); text-align: left; font-weight: normal; }
  .steps thead th { color: var(--muted); }
  .steps .n { text-align: right; font-variant-numeric: tabular-nums; }
  .steps .all th, .steps .all td { font-weight: var(--fw-strong); }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
  .note { display: flex; gap: var(--sp-2); padding: var(--sp-2-5); border-radius: var(--r-md); font-size: var(--fs-sm); }
  .note.warn { background: var(--warn-t); }
  .acts { display: flex; }
</style>
