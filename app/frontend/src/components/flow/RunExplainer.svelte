<script lang="ts">
  import Button from '../ui/Button.svelte'
  import DiffLines from '../code/DiffLines.svelte'
  import Mark from '../display/Mark.svelte'
  import { FlowService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { copyRunReport } from '$lib/run/runreport'
  import { LIVE, openRunPanel, setDockPrefs } from '$lib/run/runpanels.svelte'
  import { errorText } from '$lib/app/errors'
  import { explainerParts } from '$lib/run/explainer'
  import type { RunInspection, StepInspection } from '$lib/run/runinspect'

  // A failed run explained where its steps are: under the lane, what the run says about itself in two panels. "First
  // difference" is where the run first stopped matching the last passing run (often not the step that failed), "Where it
  // failed" is the step that went wrong and the check that said so. Go reads the run (FlowService.InspectRun) and words the
  // verdict; the run inspector in the footer keeps the whole story (variables, assertions, the full log), one click away.
  // Before: the explanation was in the run inspector in the footer, away from the steps it was about.
  let {
    node,
    run,
    inspection,
    baselineLabel,
    baselineId,
    onshow,
    onrerun,
    onopen,
    onclose,
  }: {
    node: string
    /** LIVE for the run this window just made, or a saved run's id. */
    run: string
    inspection: RunInspection
    /** The run it is read against ("15:30"); '' when nothing earlier passed. */
    baselineLabel: string
    baselineId: string
    /** Selects the step on the canvas and brings it into view. */
    onshow: (step: string) => void
    onrerun: (step: string) => void
    onopen: (step: string) => void
    onclose: () => void
  } = $props()

  const parts = $derived(explainerParts(inspection, !!baselineId))
  // With several failed steps the person picks which one the second panel is about; the first one failed is the default.
  let picked = $state('')
  const failedStep = $derived(parts.failedSteps.includes(picked) ? picked : (inspection.failure?.step ?? parts.failedSteps[0] ?? ''))
  let detail = $state<StepInspection | null>(null)
  let problem = $state('')
  let latest = 0
  $effect(() => {
    const step = failedStep
    const id = inspection.runId
    const base = inspection.baselineId
    if (!step) {
      detail = null
      return
    }
    const mine = ++latest
    FlowService.InspectStep(node, id, base, step).then(
      (v) => {
        if (mine !== latest) return
        problem = ''
        detail = v
      },
      (e) => {
        if (mine !== latest) return
        detail = null
        problem = errorText(e)
      },
    )
  })
  const why = $derived(failedStep === inspection.failure?.step ? (inspection.failure?.text ?? '') : (detail?.problems[0] ?? `${failedStep} failed`))
  const failedChecks = $derived((detail?.checks ?? []).filter((c) => !c.passed))
  const changed = $derived((detail?.received ?? []).filter((l) => l.kind !== 'same'))
  // The same step is the first difference and the failure: one panel says both, so the person does not read the step twice.
  const merged = $derived(parts.first !== null && parts.first.step === failedStep)

  function seeAll(tab: 'io' | 'variables' | 'checks') {
    setDockPrefs(node, { tab })
    openRunPanel(node, 'inspector', run)
  }
</script>

<section class="why" aria-label="Why the run failed">
  <div class="top">
    <strong class="headline">{inspection.verdict.headline}</strong>
    {#if inspection.verdict.tally}<span class="tally">{inspection.verdict.tally}</span>{/if}
    <span class="grow"></span>
    <Button small variant="ghost" onclick={onclose}>Hide</Button>
  </div>

  {#if parts.failedSteps.length > 1}
    <div class="others" role="group" aria-label="Steps that failed">
      <span class="muted">Failed steps:</span>
      {#each parts.failedSteps as s (s)}
        <Button small variant={s === failedStep ? 'primary' : 'secondary'} aria-pressed={s === failedStep} onclick={() => ((picked = s), onshow(s))}>{s}</Button>
      {/each}
    </div>
  {/if}

  <div class="panels" class:single={merged || !parts.first}>
    {#if merged && parts.first}
      <article class="panel bad" aria-labelledby="why-both">
        <h3 id="why-both"><Mark g="✗" /> First difference, and where it failed: <code>{failedStep}</code></h3>
        <p>{parts.first.sentence}</p>
        <p class="say">{why}</p>
        {#if failedChecks.length}<ul class="checks">{#each failedChecks as c (c.name)}<li><Mark g="✗" /> {c.name}</li>{/each}</ul>{/if}
        {#if parts.first.lines.length}<div class="diff"><DiffLines lines={parts.first.lines} label={`What differs in ${failedStep}`} maxHeight={96} rail syntax /></div>{/if}
        <div class="acts">
          <Button small onclick={() => onrerun(failedStep)}>Re-run from {failedStep}</Button>
          <Button small onclick={() => onopen(failedStep)}>Open request</Button>
        </div>
      </article>
    {:else}
      {#if parts.first}
        <article class="panel warn" aria-labelledby="why-first">
          <h3 id="why-first">First difference: <code>{parts.first.step}</code></h3>
          <p>{parts.first.sentence}</p>
          {#if parts.first.lines.length}<div class="diff"><DiffLines lines={parts.first.lines} label={`What differs in ${parts.first.step}`} maxHeight={96} rail syntax /></div>{/if}
          <div class="acts">
            <Button small onclick={() => onrerun(parts.first!.step)}>Re-run from {parts.first.step}</Button>
            <Button small onclick={() => onopen(parts.first!.step)}>Open request</Button>
          </div>
        </article>
      {:else}
        <p class="nofirst" role="status">{baselineId ? `No step differs from the last passing run (${baselineLabel}) beyond its time.` : 'No earlier run of the whole flow passed, so there is nothing to compare this one with.'}</p>
      {/if}
      <article class="panel bad" aria-labelledby="why-failed">
        <h3 id="why-failed">Where it failed: <code>{failedStep}</code></h3>
        <p class="say">{why}</p>
        {#if problem}<p class="muted">Could not read the step: {problem}</p>{/if}
        {#if failedChecks.length}<ul class="checks">{#each failedChecks as c (c.name)}<li><Mark g="✗" /> {c.name}</li>{/each}</ul>{/if}
        {#if changed.length}<div class="diff"><DiffLines lines={changed} label={`What ${failedStep} received, against the last passing run`} maxHeight={96} rail syntax /></div>{/if}
        <div class="acts">
          <Button small onclick={() => onrerun(failedStep)}>Re-run from {failedStep}</Button>
          <Button small onclick={() => void copyRunReport(node, inspection.runId, baselineId, baselineLabel ? `last passing run (${baselineLabel})` : '')}>Copy bug report</Button>
        </div>
      </article>
    {/if}
  </div>

  <p class="foot">
    {#if baselineId}Compared with the last passing run, {baselineLabel}.{:else}Nothing to compare with.{/if}
    <Button small variant="link" onclick={() => seeAll('variables')}>Variables</Button>
    <Button small variant="link" onclick={() => seeAll('checks')}>Assertions</Button>
    <Button small variant="link" onclick={() => seeAll('io')}>Full log</Button>
  </p>
</section>

<style>
  .why { flex: none; max-height: 46%; overflow: auto; display: flex; flex-direction: column; gap: var(--sp-2); padding: var(--sp-2-5) var(--sp-3); border-top: 1px solid var(--line); background: var(--panel); }
  .top { display: flex; align-items: center; gap: var(--sp-2-5); flex-wrap: wrap; }
  .headline { color: var(--fail-text); }
  .tally { color: var(--muted); font-size: var(--fs-sm); }
  .grow { flex: 1; }
  .others { display: flex; align-items: center; gap: var(--sp-1-5); flex-wrap: wrap; font-size: var(--fs-sm); }
  .muted { color: var(--muted); }
  .panels { display: grid; grid-template-columns: repeat(2, minmax(0, 1fr)); gap: var(--sp-3); }
  .panels.single { grid-template-columns: minmax(0, 1fr); }
  @media (max-width: 900px) { .panels { grid-template-columns: minmax(0, 1fr); } }
  /* Each panel hangs from a dashed rule: the first difference is a step along the lane, and so is the failure. */
  .panel { position: relative; display: flex; flex-direction: column; gap: var(--sp-1-5); padding: var(--sp-2) var(--sp-3); border: 1px solid var(--line); border-top: 2px dashed var(--line-strong); border-radius: var(--r-md); background: var(--bg); min-width: 0; }
  .panel.warn { border-top-color: var(--warn); }
  .panel.bad { border-top-color: var(--fail); }
  h3 { margin: 0; font-size: var(--fs-md); font-weight: var(--fw-strong); display: flex; align-items: center; gap: var(--sp-1-5); flex-wrap: wrap; }
  p { margin: 0; font-size: var(--fs-sm); }
  .say { color: var(--fail-text); }
  .nofirst { align-self: center; color: var(--muted); }
  .checks { margin: 0; padding: 0; list-style: none; font-size: var(--fs-sm); display: grid; gap: var(--sp-0-5); }
  .acts { display: flex; gap: var(--sp-1-5); flex-wrap: wrap; }
  code { font-family: var(--mono); }
  .foot { display: flex; align-items: center; gap: var(--sp-2); flex-wrap: wrap; color: var(--muted); }
</style>
