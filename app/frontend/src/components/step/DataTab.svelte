<script lang="ts">
  import Mark from '../display/Mark.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import { FlowService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { FlowView, NodeData } from '$lib/app/types'
  import Parts from '../response/Parts.svelte'
  import Select from '../ui/Select.svelte'
  import Hint from '../display/Hint.svelte'
  import Button from '../ui/Button.svelte'
  import ConformanceNotes from '../response/ConformanceNotes.svelte'

  let { view }: { view: FlowView } = $props()
  let data = $state<NodeData | null>(null)
  let format = $state('json')

  const step = $derived(view.selected)
  // Where the step takes values from and who takes values from it: wiring, so it shows before the step has run.
  const wiring = $derived(view.form.step)
  const hasValues = $derived(!!wiring && wiring.id === step && (wiring.uses.length > 0 || wiring.usedBy.length > 0))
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
</script>

<div class="data">
  {#if hasValues && wiring}
    <h4><span>Values<Hint>Where this step takes values from, and who takes values from it. The canvas draws these as dotted lines under the cards.</Hint></span></h4>
    <div class="wires">
    {#each wiring.uses as u}
      <Button variant="ghost" small onclick={() => FlowService.Select(view.node, u.from)}>← <code>{u.name}</code>{#if u.type} <span class="type" title="What the value is">{u.type}</span>{/if} · from {u.from}</Button>
    {/each}
    {#each wiring.usedBy as u}
      <Button variant="ghost" small onclick={() => FlowService.Select(view.node, u.to)}>→ <code>{u.name}</code>{#if u.type} <span class="type" title="What the value is">{u.type}</span>{/if} · used by {u.to}</Button>
    {/each}
    </div>
  {/if}
  {#if !step}
    <EmptyState icon="flow" title="No step selected" hint="Select a step to see what the last run did there." compact />
  {:else if !data || !data.status}
    <EmptyState icon="clock" title="{step} has not run yet" compact />
  {:else}
    <h3>{step} <span class="status {data.status}">{data.status}</span></h3>
    <p class="muted-note">{data.instances} {data.instances === 1 ? 'instance' : 'instances'} · {data.duration}</p>
    {#if data.tests.length}
      <h5>Checks</h5>
      {#each data.tests as t}
        <div class="test" class:fail={!t.passed}><Mark g={t.passed ? '✓' : '✗'} /> {t.name}{#if t.detail}<pre>{t.detail}</pre>{/if}</div>
      {/each}
    {/if}
    {#if data.input.length}
      <h4>Input</h4>
      <Parts parts={data.input} />
    {/if}
    {#if data.output.length}
      <h4>
        Output
        <Select bind:value={format} label="Body format" size="sm">
          <option value="json">JSON</option>
          <option value="text">Text</option>
          <option value="raw">Raw</option>
        </Select>
      </h4>
      <Parts parts={data.output} />
    {/if}
    <ConformanceNotes findings={data.conformance} />
    {#if data.diags.length}
      <h4>Diagnostics</h4>
      {#each data.diags as d}<pre class="diag">{d}</pre>{/each}
    {/if}
  {/if}
</div>

<style>
  .data { display: flex; flex-direction: column; gap: var(--sp-1); }
  h3 { margin: 0; font-size: var(--fs-md); }
  h4 { margin: var(--sp-2-5) 0 var(--sp-0-5); font-size: var(--fs-sm); display: flex; justify-content: space-between; align-items: center; }
  h5 { margin: var(--sp-2) 0 var(--sp-0-5); color: var(--muted); font-size: var(--fs-xs); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  .status { font-size: var(--fs-xs); font-weight: var(--fw-strong); margin-left: var(--sp-1-5); }
  .status.passed { color: var(--ok); }
  .status.failed, .status.error, .status.aborted { color: var(--fail-text); }
  .type { color: var(--muted); font-size: var(--fs-sm); border: 1px solid var(--line); border-radius: var(--r-pill); padding: 0 var(--sp-1-5); }
  .wires { display: flex; flex-direction: column; align-items: flex-start; gap: var(--sp-0-5); }
  .test { font-size: var(--fs-sm); color: var(--ok); }
  .test.fail { color: var(--fail-text); }
  pre { margin: var(--sp-0-5) 0 0; font: var(--fs-sm) var(--mono); white-space: pre-wrap; -webkit-user-select: text; user-select: text; }
  .diag { color: var(--fail-text); }
</style>
