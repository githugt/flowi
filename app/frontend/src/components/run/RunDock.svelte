<script lang="ts">
  import Mark from '../display/Mark.svelte'
  import Icon from '../display/Icon.svelte'
  import Button from '../ui/Button.svelte'
  import DiffLines from '../code/DiffLines.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import Select from '../ui/Select.svelte'
  import Skeleton from '../display/Skeleton.svelte'
  import Tabs from '../ui/Tabs.svelte'
  import Verb from '../display/Verb.svelte'
  // The run inspector, a tab of the footer panel: one place to ask "what happened, and what changed since it last passed?". It
  // joins what the app already keeps: the run's saved report, the last run that passed (the rule the Runs tab uses), and the
  // waterfall. The panel is as wide as the window, so it is laid out for that: a verdict band across the top (the first
  // difference, with its lines, and what to do about it), the steps on the left as a timeline with a ghost tick for how long the
  // green run took, and the selected step on the right with what it sent and what it received side by side, line by line
  // against the green run. Picking a step here selects it on the canvas above, and a click on a card selects it here.
  // Before: it was a drawer that slid up over the foot of the canvas, as tall as 60% of it, with the sent and received lines in tabs.
  import { FlowService, RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { bugReportNote } from '$lib/app/bugreportcopy'
  import { copy } from '$lib/ui/clip'
  import { errorText } from '$lib/app/errors'
  import { baselineIndex, previousIndex } from '$lib/run/lastgreen'
  import { LIVE, dockPrefsOf, setDockPrefs } from '$lib/run/runpanels.svelte'
  import { changedInputs, dockRows, filterDockRows, firstDifferenceWords, pickStep, rerunWords, suggestCheck, variableCount, variableView, type DockFilter, type PartInput, type RunInspection, type StepInspection } from '$lib/run/runinspect'
  import { ui } from '$lib/app/ui.svelte'
  import type { FlowView } from '$lib/app/types'

  // `run` is LIVE for the run that just finished in this window, or a saved run's id.
  // `onselect` selects a step on the canvas (the step shown here is the canvas selection).
  // `onrerun` runs from a step with some variables changed; without it the dock only reads. `from` is the saved run it
  // reads the earlier steps and the variables from; it is left out for the run this window just made.
  // `onopen` opens the request a step calls, from the Open request button of the step's tab row.
  let { view, run, onselect, onrerun, onopen }: { view: FlowView; run: string; onselect: (step: string) => void; onrerun?: (step: string, vars: Record<string, string>, from?: string) => void; onopen?: (step: string) => void } = $props()

  const node = $derived(view.node)
  const runId = $derived(run === LIVE ? (view.run.runId ?? '') : run)
  const rows = $derived(app.history[node] ?? [])
  const at = $derived(rows.findIndex((r) => r.id === runId))
  const green = $derived(baselineIndex(rows, at))
  const previous = $derived(previousIndex(rows, at))
  // What the run is read against: the last run that passed (the default), the run just before it, or nothing. This, the steps
  // listed and the tab of the step are kept for the flow (lib/runpanels), so the footer finds them as left when it is built again.
  const prefs = $derived(dockPrefsOf(node))
  const compare = $derived(prefs.compare)
  const baseline = $derived(compare === 'green' && green >= 0 ? rows[green] : compare === 'previous' && previous >= 0 ? rows[previous] : null)
  const baselineId = $derived(baseline?.id ?? '')
  const baseWord = $derived(compare === 'previous' ? 'previous run' : 'last green run')
  // A run is read once it is over and the list of saved runs has it: the list tells which run came before it.
  const waiting = $derived(run === LIVE && view.run.running)

  // The saved runs are read again when the run is not in the list yet (it was just made).
  let listedFor = ''
  $effect(() => {
    if (runId && at < 0 && listedFor !== runId && !waiting) {
      listedFor = runId
      FlowService.LoadHistory(node)
    }
  })

  // A run the list still lacks a moment after it was asked for was never saved (a run that stopped before its report).
  let unlisted = $state(false)
  $effect(() => {
    unlisted = false
    if (!runId || at >= 0 || waiting) return
    const timer = setTimeout(() => (unlisted = true), 1500)
    return () => clearTimeout(timer)
  })

  let inspection = $state<RunInspection | null>(null)
  let problem = $state('')
  // A late answer for a run that is no longer the one shown must not replace the one that is.
  let latest = 0
  const stamp = $derived(runId && at >= 0 && !waiting ? `${runId}|${baselineId}` : '')
  $effect(() => {
    if (!stamp) {
      inspection = null
      return
    }
    const mine = ++latest
    FlowService.InspectRun(node, runId, baselineId).then(
      (v) => {
        if (mine !== latest) return
        problem = ''
        inspection = v
      },
      (e) => {
        if (mine !== latest) return
        inspection = null
        problem = errorText(e)
      },
    )
  })

  const steps = $derived(inspection?.steps ?? [])
  // The step shown is the canvas selection; with none of the run's steps selected, the failed one, else the first.
  const selected = $derived(pickStep(steps, view.selected, inspection?.failure))
  const selectedStep = $derived(steps.find((s) => s.id === selected))
  const filter = $derived(prefs.filter)
  const allRows = $derived(dockRows(steps, !!baseline))
  const listed = $derived(filterDockRows(allRows, filter))
  const selectedRow = $derived(allRows.find((r) => r.id === selected))
  // What a step is, as the canvas card says it: "POST" and "/login", for the second line of its row and the verb of its header.
  const verbOf = (id: string) => view.cards?.[id]?.face?.verb || view.cards?.[id]?.face?.badge || ''
  const lineOf = (id: string) => [view.cards?.[id]?.face?.badge, view.cards?.[id]?.face?.subline].filter(Boolean).join(' ')
  const stopped = $derived(inspection?.failure?.step ?? '')
  function rowKey(e: KeyboardEvent, id: string) {
    if (e.key !== 'Enter' && e.key !== ' ') return
    e.preventDefault()
    onselect(id)
  }

  const tab = $derived(prefs.tab)
  const setTab = (t: typeof tab) => setDockPrefs(node, { tab: t })
  let detail = $state<StepInspection | null>(null)
  let detailLatest = 0
  $effect(() => {
    const step = selected
    if (!stamp || !step) {
      detail = null
      return
    }
    const mine = ++detailLatest
    FlowService.InspectStep(node, runId, baselineId, step).then(
      (v) => {
        if (mine === detailLatest) detail = v
      },
      (e) => {
        if (mine === detailLatest) {
          detail = null
          problem = errorText(e)
        }
      },
    )
  })

  const runRow = $derived(rows[at])

  // Edit and re-run: change a variable the steps from here on read, and run from the selected step with it. The steps
  // before it are not run again; their results are the run's own: this window's last run for the one it just made, the
  // saved report for any other (a secret is not kept in a report, so a variable that held one comes back empty and is
  // not passed on unless a value is typed). The run it makes is kept as a part of the flow, never a green run.
  const isLast = $derived(!!runId && runId === view.run.runId && !view.run.running)
  const canEdit = $derived(!!onrerun && !!selected && !view.run.running && at >= 0 && !waiting)
  let editStep = $state('')
  let editInputs = $state<PartInput[]>([])
  let draft = $state<Record<string, string>>({})
  const editing = $derived(editStep !== '' && editStep === selected && canEdit)
  async function startEdit() {
    const step = selected
    try {
      const got = isLast ? await FlowService.PartInputs(node, step, 'from') : await FlowService.SavedPartInputs(node, runId, step)
      editInputs = (got ?? [])
    } catch (e) {
      problem = errorText(e)
      return
    }
    draft = {}
    editStep = step
    setTab('variables')
  }
  // What the last re-run did, said under the verdict once its run is the one shown.
  let rerun = $state<{ from: string; text: string } | null>(null)
  function rerunNow() {
    const vars = changedInputs(editInputs, draft)
    rerun = { from: runId, text: rerunWords(editStep, vars) }
    const step = editStep
    editStep = ''
    if (isLast) onrerun?.(step, vars)
    else onrerun?.(step, vars, runId)
  }
  const maskedInputs = $derived(editInputs.filter((i) => i.masked && draft[i.name] === undefined))

  // Copy for a bug report, and the bundle: both are written in Go from the saved run, masked as a request's report is.
  const baseLabel = $derived(baseline ? `${baseWord} (${baseline.label})` : '')
  async function copyReport() {
    try {
      const report = (await FlowService.RunBugReport(node, runId, baselineId, baseLabel))
      await copy(report.text, 'for a bug report', bugReportNote(report.masked))
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }
  async function saveBundle() {
    try {
      const file = await FlowService.SaveRunBundle(node, runId, baselineId, baseLabel)
      if (file) ui.toast(`Saved ${file}`)
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }

  // The check that would have caught the failure where it began: written from what the first differing step received in
  // the green run and in this one, and added to the request that step calls.
  const first = $derived(baseline ? inspection?.first : undefined)
  let suggestion = $state<{ step: string; line: string; why: string } | null>(null)
  let checkAdded = $state('')
  let suggestLatest = 0
  $effect(() => {
    const step = first?.step
    if (!stamp || !step) {
      suggestion = null
      return
    }
    const mine = ++suggestLatest
    FlowService.InspectStep(node, runId, baselineId, step).then(
      (v) => {
        if (mine !== suggestLatest) return
        const got = suggestCheck((v).received)
        suggestion = got ? { step, ...got } : null
      },
      () => {
        if (mine === suggestLatest) suggestion = null
      },
    )
  })
  async function addCheck() {
    const s = suggestion
    if (!s) return
    try {
      const target = await FlowService.TargetOf(node, s.step)
      if (!target) return ui.toast(`${s.step} does not call a request, so it has no assertions.`, 'error')
      const added = await RequestService.AddCheck(target, s.line)
      checkAdded = s.line
      ui.toast(added ? `Assertion added to ${s.step}: ${s.line}` : `${s.step} already has the assertion ${s.line}.`)
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }

  const ran = $derived(!!selectedStep && selectedStep.status !== '' && selectedStep.status !== 'skipped')
  const checksFailed = $derived(detail?.checks.filter((c) => !c.passed).length ?? 0)
  const vars = $derived(variableView(detail, inspection?.vars ?? []))
  const tabs = $derived([
    { id: 'io', label: 'Sent and received' },
    { id: 'variables', label: 'Variables', count: variableCount(vars, !!baseline) },
    { id: 'checks', label: 'Assertions', count: detail?.checks.length, tone: checksFailed ? ('fail' as const) : undefined },
    { id: 'outcome', label: 'Outcome' },
  ])
  const produced = $derived(inspection?.produced ?? [])
  const changedLines = (lines: { kind: string }[]) => lines.some((l) => l.kind !== 'same')
</script>

<!-- The footer panel opens with the slide of lib/ui/motion dock, so this does not slide on its own; its content fades in a beat later. -->
<section class="dock" aria-label="Run inspector">
  {#if waiting}
    <p class="note" role="status">The flow is running…</p>
  {:else if !runId}
    <EmptyState icon="clock" title="No run to inspect yet" hint="Run the flow, or pick a saved run in the Runs tab." compact />
  {:else if at < 0}
    <p class="note" role="status">{unlisted ? 'This run was not saved, so there is nothing to read.' : 'Reading the saved runs…'}</p>
  {:else if problem && !inspection}
    <p class="note err" role="alert">Could not read the run: {problem}</p>
  {:else if inspection}
    <div class="head">
      <span class="chip" class:fail={!!inspection.failure} class:ok={!inspection.failure}>{inspection.failure ? `failed at ${inspection.failure.step}` : (runRow?.status || 'ended')}</span>
      {#if runRow}<span class="muted run">{runRow.label}</span>{/if}
      <span class="grow"></span>
      <label class="cmp"><span>Compare with</span>
        <Select size="sm" label="Compare with" value={compare} onchange={(e) => setDockPrefs(node, { compare: e.currentTarget.value as 'green' | 'previous' | 'off' })}>
          <option value="green" disabled={green < 0}>{green >= 0 ? `last green run (${rows[green].label})` : 'last green run (none)'}</option>
          <option value="previous" disabled={previous < 0}>{previous >= 0 ? `previous run (${rows[previous].label})` : 'previous run (none)'}</option>
          <option value="off">nothing</option>
        </Select>
      </label>
      {#if canEdit && !editing}
        <Button small title="Change a variable the steps from {selected} on read, and run again from {selected}: the steps before it are not run again{isLast ? '' : ', and they read what this saved run kept'}" onclick={startEdit}>Edit &amp; re-run from {selected}…</Button>
      {/if}
      <Button small variant="ghost" title="Copy this run as text for a bug report: the failure, what differs, the steps and the failing request. Credentials are masked" onclick={copyReport}>Copy for a bug report</Button>
      <Button small variant="ghost" title="Save this run's steps, differences and failures as a file with credentials masked" onclick={saveBundle}>Save bundle</Button>
    </div>

    <div class="callout" class:bad={!!inspection.failure} role="status">
      <span class="mark" aria-hidden="true"><Mark g={inspection.failure ? '✗' : '✓'} /></span>
      <div class="txt">
        <p class="what">{inspection.failure ? inspection.failure.text : `The run ${runRow?.status || 'ended'}.`}</p>
        {#if rerun && rerun.from !== runId}<p class="first">{rerun.text}</p>{/if}
        {#if runRow && !runRow.counted}<p class="first">This run covered part of the flow, so it never counts as a green run.</p>{/if}
        {#if baseline && inspection.first}
          <p class="first">{firstDifferenceWords(inspection.first, baseline.label, baseWord)}</p>
        {:else if baseline && inspection.failure}
          <p class="first">No step differs from the {baseWord} ({baseline.label}) beyond its time.</p>
        {:else if !baseline && inspection.failure && compare === 'green'}
          <p class="first">No earlier run of the whole flow passed, so there is nothing to compare this one with.</p>
        {:else if !baseline && inspection.failure && compare === 'previous'}
          <p class="first">There is no earlier run of the whole flow to compare this one with.</p>
        {/if}
      </div>
      {#if baseline && inspection.first && inspection.first.lines.length}
        <div class="firstlines"><DiffLines lines={inspection.first.lines} label={`What differs in ${inspection.first.step}`} maxHeight={64} rail syntax /></div>
      {/if}
      <div class="acts">
        {#if baseline && inspection.first}
          <Button small onclick={() => onselect(inspection!.first!.step)}>Show {inspection.first.step}</Button>
        {/if}
        {#if suggestion}
          <Button small disabled={checkAdded === suggestion.line} title="{suggestion.why}. Adds this assertion to the request {suggestion.step} calls, so the next failure is reported there" onclick={addCheck}>
            {#if checkAdded === suggestion.line}<Icon name="check" size="xs" /> Assertion added to list{:else}Add assertion to list: <code>{suggestion.line}</code>{/if}
          </Button>
        {/if}
      </div>
    </div>

    <div class="split">
      <div class="steps">
        <div class="tools">
          <strong>Steps</strong>
          <span class="muted">{steps.filter((s) => s.status && s.status !== 'skipped').length} ran · {steps.filter((s) => s.status === 'skipped').length} skipped</span>
          <span class="grow"></span>
          <Segmented label="Show" value={filter} onpick={(id) => setDockPrefs(node, { filter: id as DockFilter })} items={[{ id: 'all', label: 'All' }, { id: 'failed', label: 'Failed' }, { id: 'changed', label: 'Changed', disabled: !baseline, title: 'Steps whose result differs from the last green run, and the ones that failed' }]} />
        </div>
        <div class="rows" role="list">
          {#each listed as r (r.id)}
            <div class="srow" class:sel={selected === r.id} role="listitem">
              <span class="status {r.status}" role="img" aria-label={r.status || 'not run'}>{r.mark}</span>
              <span class="nm" role="button" tabindex="0" title="Show {r.id} on the canvas" aria-pressed={selected === r.id} onclick={() => onselect(r.id)} onkeydown={(e) => rowKey(e, r.id)}>{r.id}{#if lineOf(r.id)}<small>{lineOf(r.id)}</small>{/if}</span>
              <span class="track" aria-hidden="true">
                {#if r.ran}<span class="bar {r.status}" style:left="{r.left}%" style:width="{r.width}%"></span>{/if}
                {#if r.ghostAt !== null}<span class="ghost" style:left="{r.ghostAt}%"></span>{/if}
              </span>
              <span class="dur">{r.duration}{#if r.delta}<i class="delta" class:slower={r.slower}>{r.delta}</i>{/if}</span>
              {#if r.changed}<span class="route" title="Its request or result differs from the last green run"><span class="differs">◆ result differs</span></span>
              {:else if !r.ran && stopped && r.status === 'skipped'}<span class="route">not reached: the flow stopped at {stopped}</span>{/if}
            </div>
          {/each}
        </div>
        {#if listed.length === 0}<p class="note">No step matches.</p>{/if}
      </div>

      <div class="insp">
        <div class="ih">
          {#if selectedStep}
            {#if verbOf(selected)}<Verb verb={verbOf(selected)} compact short />{/if}
            <strong>{selected}</strong>
            <span class="chip" class:fail={selectedStep.failed} class:ok={selectedStep.status === 'passed'}>{selectedStep.status || 'not run'}</span>
            {#if selectedRow?.ran}<span class="muted num">{selectedRow.duration}</span>{/if}
          {/if}
          <span class="grow"></span>
          {#if onopen && selected}<Button small variant="ghost" title="Open the request {selected} calls, in its own tab" onclick={() => onopen?.(selected)}>Open request</Button>{/if}
        </div>
        <div class="tabrow">
          <Tabs label="What the step did" size="md" bare active={tab} onpick={(id) => setTab(id as typeof tab)} items={tabs} />
        </div>
        <div class="body" class:io={tab === 'io' && ran}>
          {#if !selectedStep}
            <p class="note">{steps.length ? 'Select a step to see what it sent and received.' : 'This run has no steps.'}</p>
          {:else if !ran && tab !== 'variables'}
            <p class="note"><strong>{selected}</strong> did not run in this run{inspection.failure ? `: the flow stopped at ${inspection.failure.step}` : ''}.</p>
          {:else if tab === 'io'}
            <div class="cols">
              <section class="col" aria-label="Sent">
                <h4>Sent{#if baseline && detail && changedLines(detail.sent)}<span class="diff">differs</span>{/if}</h4>
                <div class="scroll">
                  {#if detail && detail.sent.length}
                    <DiffLines lines={detail.sent} label={`What ${selected} sent`} rail syntax maxHeight={4000} />
                    {#if baseline && !changedLines(detail.sent)}<p class="hint">The same request as in the {baseWord}.</p>{/if}
                    {#if !detail.hasRequest}
                      <p class="hint">This run was saved before reports kept the headers and body of a request, so only its method and address are shown.</p>
                    {:else if baseline && !detail.sentFull}
                      <p class="hint">The {baseWord} kept no headers or body for this step, so only the method and address are compared.</p>
                    {:else}
                      <p class="hint">Headers named like a credential show (redacted): a saved run never keeps them.</p>
                    {/if}
                  {:else if detail}
                    <p class="note">This step sent nothing.</p>
                  {/if}
                </div>
              </section>
              <section class="col" aria-label="Received">
                <h4>Received{#if baseline && detail && changedLines(detail.received)}<span class="diff">differs</span>{/if}</h4>
                <div class="scroll">
                  {#if detail && detail.received.length}
                    <DiffLines lines={detail.received} label={`What ${selected} received`} rail syntax maxHeight={4000} />
                    {#if baseline && !changedLines(detail.received)}<p class="hint">The same result as in the {baseWord}.</p>{/if}
                  {:else if detail}
                    <p class="note">Nothing was recorded for this step.</p>
                  {/if}
                </div>
              </section>
            </div>
          {:else if tab === 'variables'}
            {#if editing}
              {#if editInputs.length}
                <table>
                  <thead><tr><th scope="col">Variable</th><th scope="col">Value for the re-run</th><th scope="col">Read by</th></tr></thead>
                  <tbody>
                    {#each editInputs as v (v.name)}
                      <tr>
                        <td class="mono">{v.name}</td>
                        <td><input class="mono" value={draft[v.name] ?? v.value} placeholder={v.masked ? 'a secret: type a value' : ''} spellcheck="false" aria-label={`Value of ${v.name} for the re-run`} oninput={(e) => (draft[v.name] = e.currentTarget.value)} /></td>
                        <td class="mono">{v.readers.join(', ')}</td>
                      </tr>
                    {/each}
                  </tbody>
                </table>
                <p class="hint">A number, true or JSON is read as one; anything else is text.</p>
                {#if maskedInputs.length}
                  <p class="hint warn" role="note">{maskedInputs.map((i) => i.name).join(', ')} held a secret, and a run does not keep secrets. It is left unset in the re-run unless you type a value, so a step that reads it fails on a missing value instead of sending a made-up one.</p>
                {/if}
              {:else}
                <p class="note">No variable carries a value into the steps from {editStep} on. You can still run from here again.</p>
              {/if}
            {/if}
            {#if vars.scope === 'end' && !baseline}
              <p class="note">Compare with the last green run to see which variables ended differently.</p>
            {:else if vars.scope === 'end' && vars.rows.length === 0}
              <p class="note">Every variable ended with the same value as in the {baseWord}.</p>
            {:else if vars.rows.length === 0}
              <p class="note">No variable was set by the time this step ended.</p>
            {:else}
              <table>
                <thead><tr><th scope="col">Variable</th>{#if baseline}<th scope="col">{baseWord === 'previous run' ? 'Previous run' : 'Green run'}</th>{/if}<th scope="col">This run</th></tr></thead>
                <tbody>
                  {#each vars.rows as v (v.name)}
                    <tr class:chg={v.changed}><td class="mono">{v.name}</td>{#if baseline}<td class="mono">{v.hadBefore ? v.before : '–'}</td>{/if}<td class="mono" class:changed={v.changed}>{v.gone ? '–' : v.value}</td></tr>
                  {/each}
                </tbody>
              </table>
            {/if}
            <p class="hint">{vars.scope === 'step' ? `The values the flow held when ${selected} ended.` : 'These are the values the flow ended with: this run was saved before reports kept them step by step.'}</p>
          {:else if tab === 'outcome'}
            {#if detail}
              <p class="hint first-hint">An outcome that fired takes the arrows drawn from it. A named outcome with nothing connected lets the flow carry on as if it had not fired.</p>
              {#each detail.outcomes as o (o.name)}
                <div class="crow"><span class="yes" aria-hidden="true"><Icon name="check" size="xs" /></span><span><b>{o.name}</b> <span class="muted">fired</span></span>
                  <span class="got">{#if o.to.length}→ <b>{o.to.join(', ')}</b>{:else if o.dangling}<span class="warnc">nothing connected</span>{:else}ends here{/if}</span></div>
              {/each}
              {#if !detail.outcomes.length}<p class="note">This run recorded no outcome for the step.</p>{/if}
              {#if detail.extracted.length}
                <h4 class="sub">Taken from the response</h4>
                <table>
                  <thead><tr><th scope="col">Value</th>{#if baseline}<th scope="col">{baseWord === 'previous run' ? 'Previous run' : 'Green run'}</th>{/if}<th scope="col">This run</th></tr></thead>
                  <tbody>
                    {#each detail.extracted as v (v.name)}
                      <tr class:chg={v.changed}><td class="mono">{v.name}</td>{#if baseline}<td class="mono">{v.hadBefore ? v.before : '–'}</td>{/if}<td class="mono" class:changed={v.changed}>{v.gone ? '–' : v.value}</td></tr>
                    {/each}
                  </tbody>
                </table>
              {/if}
            {/if}
            {#if produced.length}
              <h4 class="sub">What the run produced</h4>
              <table>
                <thead><tr><th scope="col">Output</th>{#if baseline}<th scope="col">{baseWord === 'previous run' ? 'Previous run' : 'Green run'}</th>{/if}<th scope="col">This run</th></tr></thead>
                <tbody>
                  {#each produced as v (v.name)}
                    <tr class:chg={v.changed}><td class="mono">{v.name}</td>{#if baseline}<td class="mono">{v.hadBefore ? v.before : '–'}</td>{/if}<td class="mono" class:changed={v.changed}>{v.gone ? '–' : v.value}</td></tr>
                  {/each}
                </tbody>
              </table>
            {:else}
              <p class="hint">The flow declares no outputs, or this run ended before it had their values.</p>
            {/if}
          {:else if tab === 'checks'}
            {#if detail}
              {#each detail.checks as c}
                <div class="check" class:fail={!c.passed}><span aria-hidden="true"><Mark g={c.passed ? '✓' : '✗'} /></span><code>{c.name}</code>{#if c.detail}<span class="muted">{c.detail}</span>{/if}</div>
              {/each}
              {#each detail.problems as p}<pre class="problem">{p}</pre>{/each}
              {#if !detail.checks.length && !detail.problems.length}<p class="note">This step has no assertions.</p>{/if}
            {/if}
          {/if}
        </div>
        {#if editing}
          <div class="edbar">
            <span>Re-run from <strong>{editStep}</strong> using the earlier steps' results, with your change. The steps before it are not run again.</span>
            <span class="grow"></span>
            <Button small variant="ghost" onclick={() => (editStep = '')}>Cancel</Button>
            <Button small variant="go" onclick={rerunNow}>Re-run from {editStep}</Button>
          </div>
        {/if}
      </div>
    </div>
  {:else}
    <!-- The run is being read: the callout and the steps are about to be here. -->
    <div class="note"><Skeleton rows={5} label="Reading the run" /></div>
  {/if}
</section>

<style>
  /* The footer panel gives this the whole width and its own height (it is resizable), so the parts are rows of one column: the run
     and what to compare with, the verdict band, then the steps and the step side by side. Its content fades in a moment after the
     panel has risen, so it is never seen half laid out. */
  .dock { height: 100%; min-height: 0; display: flex; flex-direction: column; background: var(--bg); container-type: inline-size; }
  .callout, .split, .note { animation: dockin var(--t-base) var(--ease-out) var(--t-fast) backwards; }
  @keyframes dockin { from { opacity: 0; transform: translateY(4px); } }
  .head { flex: none; display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1-5) var(--sp-2-5); padding: var(--sp-1) var(--sp-3); border-bottom: 1px solid var(--line); }
  .chip { display: inline-flex; align-items: center; padding: 0 var(--sp-2); border-radius: var(--r-pill); background: color-mix(in srgb, var(--muted) 18%, transparent); color: var(--text); font-size: var(--fs-sm); line-height: 18px; white-space: nowrap; }
  .chip.ok { background: var(--ok-t); color: var(--ok); }
  .chip.fail { background: var(--fail-t); color: var(--fail-text); }
  .grow { flex: 1; }
  .run { font-size: var(--fs-sm); }
  .cmp { display: inline-flex; align-items: center; gap: var(--sp-2); color: var(--muted); font-size: var(--fs-sm); white-space: nowrap; max-width: 100%; min-width: 0; }
  .cmp :global(select) { min-width: 0; max-width: 100%; text-overflow: ellipsis; }
  .note { margin: 0; padding: var(--sp-2) var(--sp-3); color: var(--muted); font-size: var(--fs-sm); }
  .note.err { color: var(--fail-text); }
  .hint { margin: var(--sp-2) 0 0; color: var(--muted); font-size: var(--fs-sm); line-height: 1.5; }
  /* The verdict band: the sentence, the lines of the first difference beside it and what to do, across the panel. */
  .callout { flex: none; display: flex; align-items: flex-start; gap: var(--sp-3); padding: var(--sp-2) var(--sp-3); border-bottom: 1px solid var(--line); background: color-mix(in srgb, var(--ok) 9%, var(--bg)); max-height: 118px; overflow: auto; }
  .callout.bad { background: color-mix(in srgb, var(--fail) 9%, var(--bg)); }
  .callout .mark { font-weight: var(--fw-bold); color: var(--ok); }
  .callout.bad .mark { color: var(--fail-text); }
  .callout .txt { flex: 1 1 280px; min-width: 0; line-height: 1.5; }
  .callout p { margin: 0 0 var(--sp-1); }
  .callout .what { font-weight: var(--fw-strong); }
  .callout .first { color: var(--text); font-size: var(--fs-sm); }
  .firstlines { flex: 1 1 260px; min-width: 0; max-width: 46%; }
  .firstlines :global(pre) { margin: 0; background: var(--bg); border: 1px solid var(--line); border-radius: var(--r-md); }
  .split { flex: 1; min-height: 0; display: flex; }
  .steps { width: 38%; min-width: 300px; max-width: 520px; border-right: 1px solid var(--line); display: flex; flex-direction: column; min-height: 0; }
  .insp { flex: 1; min-width: 0; min-height: 0; display: flex; flex-direction: column; }
  .tools { flex: none; display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-1-5) var(--sp-2-5); border-bottom: 1px solid var(--line); font-size: var(--fs-sm); }
  .rows { flex: 1; min-height: 0; overflow: auto; }
  .srow { position: relative; display: grid; grid-template-columns: 18px minmax(70px, 110px) 1fr 62px; align-items: center; gap: var(--sp-2); padding: var(--sp-1) var(--sp-2-5); border-left: 3px solid transparent; }
  /* The steps are a timeline: a line runs down through the marks, from the first step to the last. */
  .srow::before { content: ''; position: absolute; left: 20px; top: 0; bottom: 0; width: 1px; background: var(--line-strong); }
  .srow:first-child::before { top: 50%; }
  .srow:last-child::before { bottom: 50%; }
  .srow:only-child::before { display: none; }
  .srow:hover { background: var(--tint-hover); }
  .srow.sel { background: var(--tint-sel); border-left-color: var(--accent); }
  .nm { font-weight: var(--fw-strong); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; cursor: pointer; }
  /* The name's box covers the whole row, so a click anywhere on it selects the step. */
  .nm::after { content: ''; position: absolute; inset: 0; }
  .nm small { display: block; color: var(--muted); font-weight: var(--fw-normal); font-size: var(--fs-sm); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .status { position: relative; text-align: center; font-weight: var(--fw-bold); color: var(--muted); background: var(--bg); border-radius: 50%; line-height: 18px; }
  .srow.sel .status { background: transparent; }
  .status.passed { color: var(--ok); }
  .status.failed, .status.error, .status.aborted { color: var(--fail-text); }
  .track { position: relative; height: 10px; background: color-mix(in srgb, var(--muted) 10%, transparent); border-radius: var(--r-sm); }
  .bar { position: absolute; top: 0; bottom: 0; border-radius: var(--r-sm); background: var(--muted); }
  .bar.passed { background: var(--ok); }
  .bar.failed, .bar.error, .bar.aborted { background: var(--fail); }
  .ghost { position: absolute; top: -2px; bottom: -2px; width: 2px; background: var(--text); opacity: 0.7; border-radius: var(--r-sm); }
  .dur { color: var(--muted); font-size: var(--fs-sm); text-align: right; font-variant-numeric: tabular-nums; white-space: nowrap; }
  .delta { display: block; font-style: normal; }
  .delta.slower { color: var(--warn); }
  .route { grid-column: 2 / 4; margin-top: calc(var(--sp-0-5) * -1); color: var(--muted); font-size: var(--fs-sm); }
  .differs { color: var(--warn); }
  .ih { flex: none; display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); padding: var(--sp-1) var(--sp-3); border-bottom: 1px solid var(--line); min-height: 33px; }
  .tabrow { flex: none; display: flex; align-items: center; height: var(--tabbar-h); padding: 0 var(--sp-1-5); border-bottom: 1px solid var(--line); }
  .body { flex: 1; min-height: 0; overflow: auto; padding: var(--sp-2-5) var(--sp-3); }
  /* What the step sent and what it received, side by side: each scrolls on its own, so a long body does not push the other away. */
  .body.io { overflow: hidden; padding: 0; }
  .cols { height: 100%; display: grid; grid-template-columns: minmax(0, 1fr) minmax(0, 1fr); }
  .col { min-width: 0; min-height: 0; display: flex; flex-direction: column; }
  .col + .col { border-left: 1px solid var(--line); }
  .col h4 { flex: none; display: flex; align-items: center; gap: var(--sp-2); margin: 0; padding: var(--sp-1-5) var(--sp-3); border-bottom: 1px solid var(--line); font-size: var(--fs-xs); font-weight: var(--fw-strong); color: var(--muted); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  .col h4 .diff { padding: 0 var(--sp-1-5); border-radius: var(--r-pill); background: var(--warn-t); color: var(--warn); font-size: var(--fs-sm); text-transform: none; letter-spacing: 0; line-height: 16px; }
  .scroll { flex: 1; min-height: 0; overflow: auto; padding: var(--sp-2) 0 var(--sp-2); }
  .scroll .hint, .scroll .note { padding-inline: var(--sp-3); }
  table { width: 100%; border-collapse: collapse; font-size: var(--fs-sm); }
  th { text-align: left; color: var(--muted); font-weight: var(--fw-strong); font-size: var(--fs-xs); text-transform: uppercase; letter-spacing: var(--ls-caps); padding: var(--sp-1) var(--sp-2); border-bottom: 1px solid var(--line); }
  td { padding: var(--sp-1-5) var(--sp-2); border-bottom: 1px solid var(--line); vertical-align: top; }
  .mono { font-family: var(--mono); word-break: break-all; }
  td.changed { color: var(--warn); }
  tr.chg td { background: color-mix(in srgb, var(--warn) 9%, transparent); }
  h4.sub { margin: var(--sp-3) 0 var(--sp-1); font-size: var(--fs-xs); font-weight: var(--fw-strong); color: var(--muted); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  .crow { display: grid; grid-template-columns: 20px 1fr auto; gap: var(--sp-2); padding: var(--sp-1-5) 0; border-bottom: 1px solid var(--line); align-items: baseline; font-size: var(--fs-sm); }
  .crow .yes { color: var(--ok); font-weight: var(--fw-bold); }
  .crow .got { color: var(--muted); font-size: var(--fs-sm); text-align: right; }
  .warnc { color: var(--warn); }
  .hint.warn { color: var(--warn); }
  .hint.first-hint { margin: 0 0 var(--sp-2); }
  .acts { display: flex; flex-wrap: wrap; gap: var(--sp-1-5); }
  .acts code { font: var(--fs-sm) var(--mono); }
  .check { display: flex; align-items: baseline; gap: var(--sp-2); font-size: var(--fs-sm); color: var(--ok); }
  .check.fail { color: var(--fail-text); }
  .check code { font: var(--fs-sm) var(--mono); color: var(--text); }
  .edbar { flex: none; display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-2) var(--sp-3); border-top: 1px solid var(--line); background: color-mix(in srgb, var(--warn) 9%, var(--panel)); font-size: var(--fs-sm); }
  input { width: 100%; min-width: 120px; padding: var(--sp-0-5) var(--sp-1-5); font: var(--fs-sm) var(--mono); }
  .problem { margin: var(--sp-1) 0 0; font: var(--fs-sm) var(--mono); white-space: pre-wrap; color: var(--fail-text); }
  /* A narrow panel stacks what the step sent over what it received, and the steps over the step. */
  @container (max-width: 760px) {
    .split { flex-direction: column; }
    .steps { width: auto; max-width: none; min-width: 0; max-height: 40%; border-right: 0; border-bottom: 1px solid var(--line); }
    .cols { grid-template-columns: minmax(0, 1fr); grid-template-rows: minmax(0, 1fr) minmax(0, 1fr); }
    .col + .col { border-left: 0; border-top: 1px solid var(--line); }
    .firstlines { max-width: none; }
  }
  @media (prefers-reduced-motion: reduce) { .callout, .split, .note { animation: none; } }
  :global([data-animations='off']) .callout, :global([data-animations='off']) .split, :global([data-animations='off']) .note { animation: none; }
</style>
