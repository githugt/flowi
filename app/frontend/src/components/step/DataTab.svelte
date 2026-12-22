<script lang="ts">
  import Mark from '../display/Mark.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import StepValues from './StepValues.svelte'
  import { FlowService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { FlowView, NodeData, RunComparison } from '$lib/app/types'
  import Parts from '../response/Parts.svelte'
  import DiffLines from '../code/DiffLines.svelte'
  import Select from '../ui/Select.svelte'
  import Tabs from '../ui/Tabs.svelte'
  import Button from '../ui/Button.svelte'
  import ConformanceNotes from '../response/ConformanceNotes.svelte'
  import { app } from '$lib/app/app.svelte'
  import { errorText } from '$lib/app/errors'
  import { flowActions } from '$lib/flow/flowactions'
  import { openStepTarget } from '$lib/flow/opentarget'

  let { view }: { view: FlowView } = $props()
  let data = $state<NodeData | null>(null)
  let format = $state('json')
  type ViewName = 'response' | 'request' | 'values' | 'checks'
  let chosen = $state<ViewName>('response')

  const step = $derived(view.selected)
  // Refetch when the step, its status or the run state changes: the status is
  // the cheap signal that the data changed.
  const stamp = $derived(`${step}|${view.run.statuses[step] ?? ''}|${view.run.running}|${format}`)

  $effect(() => {
    void stamp
    if (!step) {
      data = null
      return
    }
    FlowService.NodeData(view.node, step, format).then((d) => (data = d))
  })

  const head = $derived(data?.head)
  // The code and the times are drawn at the top, so the lines that only said them are left out of the response.
  const response = $derived(
    (data?.output ?? []).filter((p) => !(head?.code && !p.heading && p.kind === 'lines') && !(head?.phases?.length && p.heading === 'Timings')),
  )
  const hasValues = $derived((data?.takes?.length ?? 0) + (data?.gives?.length ?? 0) > 0)
  const checks = $derived((data?.tests?.length ?? 0) + (data?.conformance?.length ?? 0) + (data?.diags?.length ?? 0))
  const tabs = $derived(
    [
      { id: 'response', label: data?.input?.length ? 'Response' : 'Output', has: response.length > 0 },
      { id: 'request', label: 'Request', has: (data?.input?.length ?? 0) > 0 },
      { id: 'values', label: 'Values', has: hasValues },
      { id: 'checks', label: 'Checks', has: checks > 0, count: checks || undefined },
    ].filter((t) => t.has),
  )
  // A step without the chosen view shows its first one; the choice is kept for the next step that has it.
  const shown = $derived(tabs.some((t) => t.id === chosen) ? chosen : (tabs[0]?.id as ViewName | undefined))
  const phaseText = $derived((head?.phases ?? []).map((p) => `${p.name} ${p.ms}ms`).join(' · '))
  const select = (id: string) => FlowService.Select(view.node, id)

  // The outputs of this step in the last passed run against the newest one, asked for with a button.
  const history = $derived(app.history[view.node] ?? [])
  const green = $derived(history.findIndex((r, i) => i > 0 && r.counted !== false && r.status === 'passed'))
  let diffFor = $state('')
  let diff = $state<RunComparison | null>(null)
  let problem = $state('')
  const diffKey = $derived(`${step}|${history[0]?.id ?? ''}`)
  async function toggleDiff() {
    if (diffFor === diffKey) return (diffFor = '')
    diffFor = diffKey
    diff = null
    problem = ''
    try {
      diff = await FlowService.CompareRunDetail(view.node, green, 0)
    } catch (e) {
      problem = errorText(e)
    }
  }
</script>

<div class="data">
  {#if !step}
    <EmptyState icon="flow" title="No step selected" hint="Select a step to see what the last run did there." compact />
  {:else if !data || data.step !== step || !data.status}
    <EmptyState icon="clock" title="{step} has not run yet" compact />
    {#if data?.step === step && hasValues}<StepValues takes={data.takes} gives={data.gives} onselect={select} />{/if}
  {:else if data.status === 'skipped'}
    <div class="skipped">
      <strong>{step} did not run</strong>
      {#if head?.after}
        <p>{head.after} failed before it.</p>
        <Button small variant="primary" disabled={view.run.running} title="Run again from {head.after}, the step that failed" onclick={() => flowActions(view.node)?.rerun(head.after, {})}>Re-run from {head.after}</Button>
      {:else if head?.reason}
        <p>{head.reason}</p>
      {/if}
    </div>
    {#if hasValues}<StepValues takes={data.takes} gives={data.gives} onselect={select} />{/if}
  {:else}
    <div class="name"><h3 title={step}>{step}</h3><span class="muted">latest run</span></div>
    <div class="head">
      <span class="code" class:bad={head?.bad}>{head?.code || data.status}</span>
      <span class="what">
        {#if head?.text}<strong>{head.text}</strong>{/if}
        <span class="muted">{data.duration}{data.size ? ` · ${data.size}` : ''}{data.instances > 1 ? ` · ${data.instances} instances` : ''}</span>
      </span>
      {#if green > 0}<Button small variant="link" aria-expanded={diffFor === diffKey} title="How this step's outputs differ from the last run that passed" onclick={toggleDiff}>Diff with last pass</Button>{/if}
    </div>
    {#if head?.phases?.length}
      <div class="phases" role="img" aria-label={phaseText} title={phaseText}>
        {#each head.phases as p (p.name)}<i class={p.name} style:flex-grow={Math.max(p.ms, 1)}></i>{/each}
      </div>
    {/if}
    {#if head?.bad && head.reason}<p class="reason" role="status">{head.reason}</p>{/if}
    {#if diffFor === diffKey}
      {#if problem}
        <p class="reason">{problem}</p>
      {:else if diff}
        {@const lines = diff.steps?.[step]}
        {#if lines}<DiffLines {lines} label={`Outputs of ${step} since the last run that passed`} />{:else}<p class="muted">The same outputs as the last run that passed.</p>{/if}
      {/if}
    {/if}

    {#if shown}
      <Tabs label="What to show of this step" size="sm" fill items={tabs} active={shown} onpick={(id) => (chosen = id as ViewName)} />
    {/if}
    {#if shown === 'response'}
      {#if data.input.length}
        <div class="format">
          <Select bind:value={format} label="Body format" size="sm">
            <option value="json">JSON</option>
            <option value="text">Text</option>
            <option value="raw">Raw</option>
          </Select>
        </div>
      {/if}
      <Parts parts={response} />
    {:else if shown === 'request'}
      <Parts parts={data.input} />
      {#if data.kind !== 'step'}<Button small variant="link" title="Open the request this step calls" onclick={() => openStepTarget(view.node, step)}>Open request ↗</Button>{/if}
    {:else if shown === 'values'}
      <StepValues takes={data.takes} gives={data.gives} onselect={select} />
    {:else if shown === 'checks'}
      {#each data.tests as t}
        <div class="test" class:fail={!t.passed}><Mark g={t.passed ? '✓' : '✗'} /> {t.name}{#if t.detail}<pre>{t.detail}</pre>{/if}</div>
      {/each}
      <ConformanceNotes findings={data.conformance} />
      {#each data.diags as d}<pre class="diag">{d}</pre>{/each}
    {/if}
  {/if}
</div>

<style>
  .data { display: flex; flex-direction: column; gap: var(--sp-1-5); }
  .name { display: flex; align-items: baseline; justify-content: space-between; gap: var(--sp-2); }
  h3 { margin: 0; font-size: var(--fs-md); overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  .muted { color: var(--muted); font-size: var(--fs-sm); margin: 0; }
  .head { display: flex; align-items: center; gap: var(--sp-2); }
  .code { font-family: var(--mono); font-size: var(--fs-xl); font-weight: var(--fw-strong); color: var(--ok); }
  .code.bad { color: var(--fail-text); }
  .what { flex: 1; min-width: 0; display: flex; flex-direction: column; }
  .phases { display: flex; gap: 1px; height: var(--sp-1); border-radius: var(--r-pill); overflow: hidden; }
  .phases i { flex-basis: 0; background: var(--muted); }
  .phases .waiting { background: var(--accent); }
  .phases .download { background: var(--ok); }
  .reason { margin: 0; padding: var(--sp-1-5) var(--sp-2); border-radius: var(--r-md); background: var(--fail-t); font-size: var(--fs-sm); }
  .format { display: flex; justify-content: flex-end; }
  .skipped { display: flex; flex-direction: column; align-items: center; gap: var(--sp-1-5); padding: var(--sp-4) var(--sp-2); border: 1px solid var(--line); border-radius: var(--r-lg); text-align: center; }
  .skipped p { margin: 0; color: var(--muted); font-size: var(--fs-sm); }
  .test { font-size: var(--fs-sm); color: var(--ok); }
  .test.fail { color: var(--fail-text); }
  pre { margin: var(--sp-0-5) 0 0; font: var(--fs-sm) var(--mono); white-space: pre-wrap; -webkit-user-select: text; user-select: text; }
  .diag { color: var(--fail-text); }
</style>
