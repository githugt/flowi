<script lang="ts">
  import { reorders } from '$lib/ui/motion'
  import Mark from '../display/Mark.svelte'
  import { tick } from 'svelte'
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import Icon from '../display/Icon.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import SearchField from '../ui/SearchField.svelte'
  import RunnerSuggest from './RunnerSuggest.svelte'
  import Verb from '../display/Verb.svelte'
  // The left side of the Run window: the steps, in the order they run, each with a tick. Before a run the order can be
  // changed (drag a row, or press the arrow keys on its handle); during and after, each step shows how it got on.
  // Go owns the list and the order; this draws it and sends back what was done.
  import { RunnerService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { runner } from '$lib/run/runnerstate.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { plural } from '$lib/format/plural'
  import { canReorder, dropTarget, elapsedText, filterGroups, groupState, resultText, resultTone, type RunnerRow, type RunWindow } from '$lib/run/runner'

  let { view, act, now }: { view: RunWindow; act: (p: Promise<unknown>) => Promise<void>; now: number } = $props()

  let query = $state('')
  let suggesting = $state(false)
  let dragging = $state('')
  let over = $state('')
  let list = $state<HTMLElement>()

  const setup = $derived(view.phase === 'setup')
  const reorder = $derived(canReorder(view, query))
  const groups = $derived(filterGroups(view.groups, query))
  // Results show only the steps that were ticked: the others were never part of the run.
  const shown = $derived(setup ? groups : groups.map((g) => ({ ...g, steps: g.steps.filter((s) => s.on) })).filter((g) => g.steps.length > 0))
  const warning = $derived(view.warnings[0])
  const named = $derived(shown.some((g) => g.name))

  // The step that is running is kept in sight, so a long list shows where the run has got to without scrolling by hand.
  const current = $derived(view.held || (view.groups.flatMap((g) => g.steps).find((s) => s.result?.state === 'running')?.id ?? ''))
  $effect(() => {
    if (!current) return
    void tick().then(() => list?.querySelector(`[data-step="${CSS.escape(current)}"]`)?.scrollIntoView({ block: 'nearest' }))
  })

  // A step's request is shut by pressing the step again; another step opens in its place.
  function pick(id: string) {
    runner.picked = runner.picked === id ? '' : id
    runner.pickedCall = -1
  }

  function drop(id: string) {
    const target = dropTarget(dragging, id)
    const moving = dragging
    dragging = over = ''
    if (target) act(RunnerService.Move(moving, target))
  }

  // The arrow keys on a handle move the step; the handle keeps the focus where the step went.
  async function nudge(e: KeyboardEvent, r: RunnerRow) {
    const by = e.key === 'ArrowUp' ? -1 : e.key === 'ArrowDown' ? 1 : 0
    if (!by) return
    e.preventDefault()
    await act(RunnerService.Shift(r.id, by))
    await tick()
    list?.querySelector<HTMLElement>(`[data-handle="${CSS.escape(r.id)}"]`)?.focus()
    ui.said = `${r.name} moved ${by < 0 ? 'up' : 'down'}`
  }
</script>

<section class="left" aria-label="What to run">
  <div class="lh">
    <b>{setup ? 'What to run' : view.phase === 'running' ? 'Running' : 'Result'}</b>
    <span class="cnt">{plural(view.ticked, 'step')}{view.iterations > 1 ? ` × ${view.iterations}` : ''}{setup && view.total > 1 ? ` of ${view.total}` : ''}</span>
    {#if setup && view.total > 1}<Button type="button" variant="link" onclick={() => act(RunnerService.Reset())}>Reset</Button>{/if}
    <span class="sp"></span>
    {#if setup}
      <Button type="button" small pressed={suggesting} onclick={() => (suggesting = !suggesting)} title="Steps a request needs first, and flows that already do it">
        Suggestions{#if view.offers > 0}<span class="count">{view.offers}</span>{/if}
      </Button>
    {/if}
  </div>

  {#if setup && suggesting}<RunnerSuggest {view} {act} initial={warning?.step ?? ''} />{/if}

  {#if setup && view.total > 6}
    <div class="srch"><SearchField small bind:value={query} label="Filter steps by name" placeholder="Filter by name" /></div>
  {/if}

  <div class="body" bind:this={list}>
    {#if view.total === 0}
      <p class="muted pad">There are no requests here to run.</p>
    {:else if shown.length === 0}
      <p class="muted pad">{query ? 'No step has that name.' : 'No step is ticked.'}</p>
    {/if}
    <ul class="lst" use:reorders>
      {#each shown as g (g.first)}
        {#if g.name && named}
          <li class="grp" class:res={!setup} role="presentation">
            {#if setup}
              <span></span>
              <Checkbox checked={groupState(g) === 'all'} label={`Include all of ${g.name}`} title={groupState(g) === 'some' ? 'Some of its steps are ticked' : undefined} onchange={() => act(RunnerService.ToggleGroup(g.first))} />
            {/if}
            <span class="gn">{g.name}</span>
            <span class="bd">{g.ticked} of {g.steps.length}</span>
          </li>
        {/if}
        {#each g.steps as r (r.id)}
          {@const res = r.result}
          <li class="rw" data-step={r.id} class:now={res?.state === 'running' || view.held === r.id} class:picked={!setup && runner.picked === r.id} class:off={setup && !r.on} class:ind={g.name && named} class:above={over === r.id && dragging !== r.id} class:dragged={dragging === r.id}
              draggable={reorder && r.on ? 'true' : undefined} ondragstart={(e) => { dragging = r.id; e.dataTransfer?.setData('text/plain', r.id) }} ondragend={() => (dragging = over = '')}
              ondragover={(e) => { if (dragging) { e.preventDefault(); over = r.id } }} ondrop={(e) => { e.preventDefault(); drop(r.id) }}>
            {#if setup}
              {#if reorder}
                <IconButton icon="grip" size="xs" label={`Move ${r.name}: arrow keys change its place`} hint="Drag to change the order, or use the arrow keys" data-handle={r.id} onkeydown={(e: KeyboardEvent) => void nudge(e, r)} />
              {:else}<span></span>{/if}
              <Checkbox checked={r.on} label={`Include ${r.name}`} onchange={() => act(RunnerService.Toggle(r.id))} />
              <span class="no">{r.pos || ''}</span>
            {:else}
              <span class="st {resultTone(res?.state ?? '')}" role="img" aria-label={res?.state ?? 'waiting'}><Mark g={res?.state === 'passed' ? '✓' : res?.state === 'failed' ? '✗' : res?.state === 'skipped' ? '–' : ''} /></span>
              <span></span>
              <span class="no">{r.pos}</span>
            {/if}
            <Verb verb={r.verb || 'GET'} compact />
            {#if !setup && res}
              <span class="nm" title={r.name}><Button type="button" variant="link" onclick={() => pick(r.id)} title="What it sent and what came back" aria-current={runner.picked === r.id ? 'true' : undefined}>{r.name}</Button></span>
            {:else}
              <span class="nm" title={r.name}>{r.name}</span>
            {/if}
            <span class="bd">
              {#if view.held === r.id}
                <span class="pill">next</span>
              {:else if setup}
                {#if r.warn}<span class="wi" role="img" aria-label={r.warn} title={r.warn}><Icon name="alert" size="sm" /></span>{/if}
                {#if r.write && app.advanced}<span class="pill" title="This step changes data">changes data</span>{/if}
              {:else if res}
                {#if res.lane}<span class="lane">{res.lane}</span>{/if}
                {res.state === 'running' ? ['running', elapsedText(res.since, now)].filter(Boolean).join(' · ') : resultText(res)}
                {#if res.was}<span class="was">{res.was}</span>{/if}
              {/if}
            </span>
            {#if !setup && res?.problem}<p class="why" role="note">{res.problem}{#if res.code}{' '}<code>{res.code}</code>{/if}</p>{/if}
          </li>
        {/each}
      {/each}
    </ul>

    {#if setup && warning}
      <div class="note warn" role="note">
        <Icon name="alert" size="sm" />
        <div>
          <b>{plural(view.warnings.length, 'step needs', 'steps need')} a value that is not set before it.</b>
          {warning.text}
          <div class="acts">
            <Button type="button" small onclick={() => act(RunnerService.Fix(warning.step))}>{warning.fix}</Button>
            <Button type="button" small variant="ghost" onclick={() => (suggesting = true)}>See suggestions</Button>
          </div>
        </div>
      </div>
    {/if}
  </div>
</section>

<style>
  .left { width: min(460px, 52%); flex: none; border-right: 1px solid var(--line); background: var(--chrome); display: flex; flex-direction: column; min-height: 0; min-width: 0; }
  .lh { display: flex; align-items: center; gap: var(--sp-2-5); padding: var(--sp-2-5) var(--sp-4); flex: none; }
  .cnt { color: var(--muted); font-size: var(--fs-sm); }
  .sp { flex: 1; }
  .srch { padding: 0 var(--sp-4) var(--sp-2); flex: none; }
  .body { flex: 1; min-height: 0; overflow: auto; display: flex; flex-direction: column; }
  .pad { padding: var(--sp-2) var(--sp-4); margin: 0; }
  .lst { list-style: none; margin: 0; padding: 0 var(--sp-2) var(--sp-2); display: flex; flex-direction: column; }
  .rw, .grp { display: grid; grid-template-columns: 24px 20px 22px auto minmax(0, 1fr) auto; align-items: center; gap: var(--sp-1-5); min-height: 30px; padding: 0 var(--sp-2); border-radius: var(--r-md); border-top: 2px solid transparent; }
  .rw:hover { background: var(--tint-hover); }
  .rw.now { background: var(--tint-sel); }
  .rw.picked { background: var(--tint-sel); }
  .rw { position: relative; grid-template-rows: minmax(30px, auto); }
  /* A pressed button is scaled a little (app.css), which would make it the box its stretched area is measured from. */
  .nm :global(button:active) { transform: none; }
  .nm :global(button)::after { content: ''; position: absolute; inset: 0; }
  .nm :global(button) { max-width: 100%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .rw.ind { padding-left: var(--sp-5); }
  .rw.off .nm, .rw.off :global(.verb) { opacity: 0.55; }
  .rw.dragged { opacity: 0.5; }
  .rw.above { border-top-color: var(--accent); }
  .grp { grid-template-columns: 24px 20px minmax(0, 1fr) auto; margin-top: var(--sp-2); font-weight: var(--fw-strong); }
  .grp.res { grid-template-columns: minmax(0, 1fr) auto; }
  .gn { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .no { color: var(--muted); font: var(--fs-sm) var(--mono); text-align: right; }
  .nm { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .bd { display: inline-flex; align-items: center; gap: var(--sp-1-5); color: var(--muted); font-size: var(--fs-sm); white-space: nowrap; justify-self: end; }
  .wi { color: var(--warn); display: inline-flex; }
  .pill { padding: 0 var(--sp-1-5); border-radius: var(--r-pill); background: var(--warn-t); color: var(--text); font-size: var(--fs-sm); }
  .lane { color: var(--muted); }
  .was { padding: 0 var(--sp-1-5); border: 1px solid var(--line); border-radius: var(--r-pill); }
  .st { display: inline-grid; place-items: center; width: 16px; height: 16px; border-radius: 50%; font-size: var(--fs-xs); font-weight: var(--fw-bold); color: var(--muted); }
  .st.ok { color: var(--ok); }
  .st.bad { color: var(--fail-text); }
  .st.info { background: var(--info); width: 8px; height: 8px; justify-self: center; }
  .why { grid-column: 1 / -1; margin: 0 0 var(--sp-1-5) calc(var(--sp-6) + var(--sp-5)); color: var(--fail-text); font-size: var(--fs-sm); line-height: 1.45; overflow-wrap: anywhere; }
  .note { margin: var(--sp-1) var(--sp-4) var(--sp-4); padding: var(--sp-2-5) var(--sp-3); display: flex; gap: var(--sp-2); border: 1px solid var(--line); border-radius: var(--r-lg); font-size: var(--fs-sm); line-height: 1.45; flex: none; }
  .note.warn { border-color: color-mix(in srgb, var(--warn) 55%, transparent); background: var(--warn-t); }
  .note :global(svg) { flex: none; margin-top: var(--sp-0-5); color: var(--warn); }
  .acts { display: flex; gap: var(--sp-2); margin-top: var(--sp-2); }
  @container runner (max-width: 760px) { .left { width: auto; border-right: 0; border-bottom: 1px solid var(--line); flex: none; max-height: 55%; } }
</style>
