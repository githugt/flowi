<script lang="ts">
  import RunBars from './RunBars.svelte'
  import RunSteps from './RunSteps.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Button from '../ui/Button.svelte'
  import Icon from '../display/Icon.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import Skeleton from '../display/Skeleton.svelte'
  import DiffLines from '../code/DiffLines.svelte'
  import { openExternal } from '$lib/app/openurl'
  import { FlowService, TracingService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { errorText } from '$lib/app/errors'
  import type { DiffView, FlowView, HistoryRow, RunComparison } from '$lib/app/types'
  import { plural } from '$lib/format/plural'
  import { ui } from '$lib/app/ui.svelte'
  import { arrived, row } from '$lib/ui/motion'
  import { flowActions } from '$lib/flow/flowactions'
  import { inspectorOpen, runPanelsOf, shownRunOf, toggleInspector, toggleRunPanel, toggleShownRun } from '$lib/run/runpanels.svelte'

  let { view }: { view: FlowView } = $props()
  const runs = $derived(app.history[view.node] ?? [])
  const totals = $derived(app.trends[view.node])
  const overview = $derived(totals?.overview)
  const failing = $derived(totals?.failing?.step ? totals.failing : undefined)
  // The bars are the latest runs of the flow itself, oldest first, as Go counts them.
  const barIds = $derived(runs.filter((r) => r.counted !== false).slice(0, totals?.bars?.length ?? 0).reverse().map((r) => r.id))

  // The latest run is open until another is, or it is closed.
  let chosen = $state<string | null | undefined>(undefined)
  const openId = $derived(chosen === undefined ? (runs[0]?.id ?? '') : (chosen ?? ''))

  const filters = ['All', 'Failed', 'Mine', 'Scheduled'] as const
  let filter = $state<(typeof filters)[number]>('All')
  const keeps: Record<(typeof filters)[number], (r: HistoryRow) => boolean> = {
    All: () => true,
    Failed: (r) => r.failed,
    Mine: (r) => r.source === 'you',
    Scheduled: (r) => r.source === 'schedule',
  }
  const shownRuns = $derived(runs.filter(keeps[filter]))

  // The run waiting for a second one to be compared with, then the two compared: the earlier one is "from".
  let waiting = $state('')
  let pair = $state<{ from: string; to: string } | null>(null)
  let diff = $state<DiffView[]>([])
  let depth = $state<RunComparison | null>(null)
  let open = $state<string | null>(null)
  let problem = $state('')
  // The saved runs that come when the tab opens are not "made": only a run that arrives after them is eased in.
  let seen = $state('')
  $effect(() => {
    if (app.history[view.node]) seen = view.node
  })
  const panels = $derived(runPanelsOf(view.node))
  const shown = $derived(shownRunOf(view.node))

  // Where each run's trace is in the person's tracing tool (the otel.trace_url setting), when one is set.
  let traces = $state<Record<string, string>>({})
  $effect(() => {
    const ids = runs.map((r) => r.id)
    Promise.all(ids.map((id) => TracingService.TraceURL(id))).then((urls) => (traces = Object.fromEntries(ids.map((id, i) => [id, urls[i]]))))
  })

  // The list is read when the tab opens and after each run ends.
  $effect(() => {
    void view.run.running
    FlowService.LoadHistory(view.node)
  })

  const indexOf = (id: string) => runs.findIndex((r) => r.id === id)
  const changedBody = (step: string) => !!depth?.steps?.[step]
  const changes = $derived(diff.filter((d) => d.changed || changedBody(d.step)))
  const nameOf = (id: string) => {
    const r = runs[indexOf(id)]
    return r ? `${r.day} ${r.clock}` : ''
  }

  async function compare(a: string, b: string) {
    // Runs are newest first, so the earlier of the two has the larger index.
    const [from, to] = indexOf(a) >= indexOf(b) ? [a, b] : [b, a]
    waiting = ''
    pair = { from, to }
    open = null
    depth = null
    diff = []
    problem = ''
    try {
      diff = await FlowService.CompareRuns(view.node, indexOf(from), indexOf(to))
      depth = await FlowService.CompareRunDetail(view.node, indexOf(from), indexOf(to))
    } catch (e) {
      problem = errorText(e)
    }
  }

  // What a run is usually compared with, by name; any other is picked in the list.
  function compareMenu(e: MouseEvent, id: string) {
    const at = (e.currentTarget as HTMLElement).getBoundingClientRect()
    const older = runs.slice(indexOf(id) + 1)
    const before = older[0]
    const passed = older.find((r) => r.status === 'passed')
    ui.openMenu(at.left, at.bottom, [
      { label: before ? `The run before it · ${before.day} ${before.clock}` : 'The run before it', disabled: !before, run: () => void compare(id, before!.id) },
      { label: passed ? `The last run that passed · ${passed.day} ${passed.clock}` : 'The last run that passed', disabled: !passed, run: () => void compare(id, passed!.id) },
      { label: 'Another run…', disabled: runs.length < 2, run: () => ((waiting = id), (filter = 'All')) },
    ])
  }

  // A click on a run opens it, or, while one waits to be compared, compares the two.
  function pick(id: string) {
    if (waiting && waiting !== id) void compare(waiting, id)
    else chosen = openId === id ? null : id
  }

  // The list changes under a comparison when runs go, so what was picked and shown for it is let go.
  function forgetPicks() {
    waiting = ''
    pair = null
    chosen = undefined
    open = null
    problem = ''
  }
  // Runs are a record the engine wrote, not something the person made, so one goes at once; all of them ask first, as
  // does one that is the only record of something left behind.
  function clearOne(id: string) {
    const go = () => {
      forgetPicks()
      FlowService.DeleteRun(view.node, id).catch(ui.fail)
    }
    const owed = runs.find((r) => r.id === id)?.owed ?? 0
    if (!owed) return go()
    ui.confirm('Clear this run?', `The Ledger forgets the ${plural(owed, 'thing')} it made and did not remove. This cannot be undone.`, go, 'Clear run')
  }
  function clearAll() {
    ui.confirm('Clear all runs?', `The ${plural(runs.length, 'saved run')} of this flow will be deleted, and the Ledger forgets anything they made and did not remove. This cannot be undone.`, () => {
      forgetPicks()
      return FlowService.ClearRuns(view.node).then(() => undefined)
    }, 'Clear all')
  }
  function runMenu(e: MouseEvent, id: string) {
    e.preventDefault()
    ui.openMenu(e.clientX, e.clientY, [
      { label: shown === id ? 'Stop showing on canvas' : 'Show on canvas cards', run: () => toggleShownRun(view.node, id) },
      { label: 'Steps', checked: panels.steps === id, run: () => toggleRunPanel(view.node, 'steps', id) },
      { label: 'Timeline', checked: panels.timeline === id, run: () => toggleRunPanel(view.node, 'timeline', id) },
      { label: 'Requests and responses', checked: inspectorOpen(view.node, id), run: () => toggleInspector(view.node, id) },
      { label: 'Compare with another run…', run: () => ((waiting = id), (filter = 'All')) },
      { label: '', separator: true, run: () => {} },
      { label: 'Clear this run', run: () => clearOne(id) },
      { label: 'Clear all runs…', run: clearAll },
    ])
  }

  // It asks what any run asks (a protected environment, the inputs): the editor's Run menu does the running.
  const rerun = (step: string, run: string) => flowActions(view.node)?.rerun(step, {}, run)
</script>

<div>
  {#if view.run.error}<p class="err">{view.run.error}</p>{/if}

  {#if failing}
    <div class="failing" role="status">
      <div class="top"><strong>Failing at {failing.name}</strong><span>step {failing.at} of {failing.of}</span></div>
      {#if failing.reason}<div class="why">{failing.reason}</div>{/if}
      <p>{failing.change}</p>
      <div class="acts">
        <Button small variant="primary" disabled={view.run.running} title="Run again from {failing.name}, reading the earlier steps from that run" onclick={() => rerun(failing.step, failing.runId)}>Re-run from {failing.name}</Button>
        {#if failing.lastPassed >= 0}<Button small title="Compare it with the last run that passed" onclick={() => compare(runs[failing.lastPassed].id, failing.runId)}>What changed</Button>{/if}
      </div>
    </div>
  {/if}

  <!-- Until the saved runs have been read the flow has no list at all, which is not the same as an empty one. -->
  {#if !app.history[view.node]}
    <Skeleton rows={3} label="Reading the saved runs" />
  {:else if !runs.length}
    <EmptyState icon="clock" title="No saved runs yet" hint="Each run of this flow is kept here, so two runs can be compared." compact />
  {:else}
    {#if overview?.total}
      <div class="sum"><span><strong>{overview.passed} of {overview.total}</strong> passed{overview.median ? ` · median ${overview.median}` : ''}</span>{#if overview.flaky}<span class="muted" title="It has both passed and failed, more than once">flaky</span>{/if}</div>
    {/if}
    {#if totals?.bars?.length}
      <RunBars bars={totals.bars} ids={barIds} selected={openId} medianMs={overview?.medianMs ?? 0} onpick={(id) => { filter = 'All'; chosen = id }} />
    {/if}
    {#if totals?.slowNote}<p class="muted">{totals.slowNote}</p>{/if}

    <div class="filters">
      <Segmented items={filters.map((f) => ({ id: f, label: f }))} value={filter} onpick={(f) => (filter = f as typeof filter)} label="Which runs" />
    </div>

    {#if waiting}
      <div class="note" role="status"><span>Pick a run to compare with {nameOf(waiting)}.</span><Button small variant="link" onclick={() => (waiting = '')}>Cancel</Button></div>
    {/if}
    {#if pair}
      <section class="compare">
        <div class="top"><strong>{nameOf(pair.from)} → {nameOf(pair.to)}</strong><Button small variant="link" onclick={() => (pair = null)}>Close</Button></div>
        {#if problem}<p class="err">{problem}</p>{/if}
        {#if changes.length}
          <table>
            <tbody>
              {#each changes as d (d.step)}
                <tr>
                  <td>{d.name || d.step}</td>
                  <td class="muted">{d.before || '–'}</td>
                  <td>→</td>
                  <td>{d.after || '–'}</td>
                  <td class="gap">{#if changedBody(d.step)}<Button variant="link" small aria-expanded={open === d.step} title="Its outputs differ: click to see how" onclick={() => (open = open === d.step ? null : d.step)}>outputs</Button>{/if}</td>
                </tr>
                {@const lines = depth?.steps?.[d.step]}
                {#if open === d.step && lines}
                  <tr><td colspan="5"><DiffLines {lines} label={`Outputs of ${d.name || d.step}, line by line`} /></td></tr>
                {/if}
              {/each}
            </tbody>
          </table>
        {/if}
        {#if diff.length}<p class="muted">{plural(diff.length - changes.length, 'step')} ended the same way.</p>{/if}
        {#if depth?.vars?.length}
          <h5>Variables that ended differently</h5>
          <table>
            <tbody>
              {#each depth.vars as v (v.name)}
                <tr><td>{v.name}</td><td class="val">{v.hadBefore ? v.before : '–'}</td><td>→</td><td class="val">{v.hadAfter ? v.after : '–'}</td></tr>
              {/each}
            </tbody>
          </table>
        {/if}
      </section>
    {/if}

    <!-- A run that was just made opens its place at the top and a cleared one closes its gap; the list read for the first time does not. -->
    {#each shownRuns as r, i (r.id)}
      <div class="runitem" in:row={{ quiet: seen !== view.node }} out:row use:arrived={{ quiet: seen !== view.node }}>
        {#if r.day !== shownRuns[i - 1]?.day}<h5>{r.day}</h5>{/if}
        <div class="runrow">
  <button class="run" class:active={openId === r.id || waiting === r.id} aria-expanded={openId === r.id} title={r.label} onclick={() => pick(r.id)} oncontextmenu={(e) => runMenu(e, r.id)}>
            <span class="line">
              <span class="dot {r.status}" role="img" aria-label={r.status || 'did not finish'}></span>
              <strong>{r.clock}</strong>
              <span class="note-text" class:bad={r.failed}>{r.note}</span>
              {#if shown === r.id}<span class="tag">on canvas</span>{/if}
              <!-- While picking, the duration makes room for the button, so how the run went stays readable. -->
            {#if !waiting}<span class="muted">{r.took}</span>{/if}
            </span>
            {#if r.at}
              <span class="reach" title="Stopped at step {r.at} of {r.of}">
                <span class="track"><i style:width="{((r.at - 1) / r.of) * 100}%"></i><em style:left="{((r.at - 1) / r.of) * 100}%"></em></span>
                <small>{r.at} of {r.of}</small>
              </span>
            {/if}
          </button>
          {#if waiting && waiting !== r.id}<Button small aria-label="Compare the run of {r.day} {r.clock}" onclick={() => void compare(waiting, r.id)}>Pick</Button>{/if}
        </div>
        {#if openId === r.id}
          <div class="detail">
            <p class="muted">{r.env ? `${r.env} · ` : ''}started by {r.who}</p>
            {#key r.id}<RunSteps node={view.node} run={r.id} />{/key}
            <div class="acts">
              <!-- One run at a time is drawn on the canvas, so this is a button that says which way it goes, not a box to tick. -->
              <Button small pressed={shown === r.id} title="Each card on the canvas takes the colour and the result of what this run did there; nothing runs" onclick={() => toggleShownRun(view.node, r.id)}>{shown === r.id ? 'Stop showing on canvas' : 'Show on canvas cards'}</Button>
              <Button small pressed={inspectorOpen(view.node, r.id)} title="Each step's request, response and timing, in the run inspector at the foot of the window" onclick={() => toggleInspector(view.node, r.id)}>Requests and responses</Button>
              <Button small aria-haspopup="menu" title="See what differs between this run and another" onclick={(e) => compareMenu(e, r.id)}>Compare <Icon name="chevd" size="xs" /></Button>
              {#if r.failedStep}<Button small disabled={view.run.running} title="Run again from the step that failed, reading the earlier steps from this run" onclick={() => rerun(r.failedStep, r.id)}>Re-run from failure</Button>{/if}
              {#if traces[r.id]}<Button small title="Open this run's trace in your tracing tool" onclick={() => openExternal(traces[r.id])}>Open trace</Button>{/if}
            </div>
          </div>
        {/if}
      </div>
    {/each}
    {#if !shownRuns.length}<p class="muted">No runs match this filter.</p>{/if}

    <div class="foot">
      <span>{plural(runs.length, 'saved run')}</span>
      <Button small variant="ghost" danger title="Delete every saved run of this flow" onclick={clearAll}>Clear all</Button>
    </div>
  {/if}
</div>

<style>
  .muted { color: var(--muted); font-size: var(--fs-sm); margin: 0; }
  .err { color: var(--fail-text); font-size: var(--fs-sm); margin: 0 0 var(--sp-2); }
  .failing { margin: 0 0 var(--sp-3); padding: var(--sp-2-5); border: 1px solid var(--fail); border-radius: var(--r-lg); background: var(--fail-t); font-size: var(--fs-sm); }
  .failing p { margin: var(--sp-1) 0 var(--sp-2); color: var(--muted); }
  .top { display: flex; align-items: baseline; justify-content: space-between; gap: var(--sp-2); }
  .failing .top strong { color: var(--fail-text); }
  .why { margin-top: var(--sp-1); font-family: var(--mono); word-break: break-word; }
  .sum { display: flex; justify-content: space-between; gap: var(--sp-2); margin-bottom: var(--sp-1-5); font-size: var(--fs-sm); }
  .filters { margin: var(--sp-2) 0 var(--sp-1); }
  .note { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-2); padding: var(--sp-1-5) var(--sp-2); border-radius: var(--r-md); background: var(--tint-sel); font-size: var(--fs-sm); }
  .compare { margin: var(--sp-1-5) 0; padding: var(--sp-2); border: 1px solid var(--line); border-radius: var(--r-lg); font-size: var(--fs-sm); }
  /* The wrapper holds its own margins, so the height that opens and closes is the whole of the run's place. */
  .runitem { display: flow-root; }
  h5 { margin: var(--sp-2-5) 0 var(--sp-1); color: var(--muted); font-size: var(--fs-xs); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  .run { display: block; flex: 1; min-width: 0; text-align: left; background: none; border: 0; color: var(--text); font: inherit; font-size: var(--fs-sm); padding: var(--sp-1-5) var(--sp-2); border-radius: var(--r-md); }
  .run:hover { background: var(--tint-hover); }
  .run.active { background: var(--tint-sel); }
  .line { display: flex; align-items: center; gap: var(--sp-2); }
  .note-text { flex: 1; min-width: 0; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; color: var(--muted); }
  .note-text.bad { color: var(--fail-text); }
  .reach { display: flex; align-items: center; gap: var(--sp-2); margin-top: var(--sp-1); }
  .track { flex: 1; position: relative; height: var(--sp-1); border-radius: var(--r-pill); background: var(--line); }
  .track i { position: absolute; top: 0; bottom: 0; left: 0; border-radius: var(--r-pill); background: var(--ok); }
  .track em { position: absolute; top: calc(var(--sp-0-5) * -1); width: var(--sp-2); height: var(--sp-2); border-radius: var(--r-pill); background: var(--fail); }
  .reach small { color: var(--muted); font-size: var(--fs-sm); }
  .detail { padding: var(--sp-1) var(--sp-2) var(--sp-2) calc(var(--sp-6) + var(--sp-1)); }
  .acts { display: flex; flex-wrap: wrap; gap: var(--sp-1); }
  /* Quiet dots on a rail, as on Home: the words beside each say how it went, so colour is not the only sign. */
  .runrow { position: relative; display: flex; align-items: center; gap: var(--sp-1-5); }
  .runrow::before { content: ''; position: absolute; left: var(--sp-2); top: 0; bottom: 0; width: 2px; background: var(--line); }
  .dot { position: relative; width: 8px; height: 8px; margin: 0 var(--sp-0-5) 0 calc(var(--sp-0-5) * -1); border-radius: 50%; background: var(--muted); box-shadow: 0 0 0 3px var(--panel); flex: none; }
  .dot.passed { background: var(--ok); }
  .dot.failed, .dot.error, .dot.aborted { background: var(--fail); }
  .run[aria-expanded='true'] .dot { box-shadow: 0 0 0 2px var(--panel), 0 0 0 4px var(--accent); }
  .tag { flex: none; padding: 0 var(--sp-1-5); border-radius: var(--r-pill); background: var(--tint-accent); color: var(--accent); font-size: var(--fs-sm); }
  table { width: 100%; border-collapse: collapse; }
  td { padding: var(--sp-0-5) var(--sp-1); }
  .gap { text-align: right; }
  .val { font-family: var(--mono); word-break: break-all; }
  .foot { display: flex; align-items: center; justify-content: space-between; margin-top: var(--sp-3); color: var(--muted); font-size: var(--fs-sm); }
</style>
