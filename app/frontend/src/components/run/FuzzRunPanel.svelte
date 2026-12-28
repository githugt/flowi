<script lang="ts">
  // The Fuzz way of running, in the Run window: every ticked request of the list gets bad bodies, one request after another,
  // and the window shows how each one did. It is the request's Fuzz tab done in bulk, with the built-in values in every field;
  // to choose places or values, use that tab. Go runs it (bridge/runner_fuzz.go); this lists what it found.
  import { onMount } from 'svelte'
  import { FUZZ_EXPECTS, FUZZ_MAX } from '$lib/request/fuzz'
  import { fuzzRun } from '$lib/run/fuzzrunstate.svelte'
  import type { RunWindow } from '$lib/run/runner'
  import Button from '../ui/Button.svelte'
  import Field from '../ui/Field.svelte'
  import Select from '../ui/Select.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Icon from '../display/Icon.svelte'
  import FuzzResultView from '../request/FuzzResultView.svelte'

  let { view }: { view: RunWindow } = $props()
  onMount(() => void fuzzRun.watch())

  const fv = $derived(fuzzRun.view)
  const phase = $derived(fv?.phase ?? 'idle')
  const hint = $derived(FUZZ_EXPECTS.find((e) => e.value === fuzzRun.expect)?.hint ?? '')
  const ticked = $derived(view.groups.flatMap((g) => g.steps).filter((r) => r.on).length)
  const broke = $derived((fv?.rows ?? []).filter((r) => r.result && r.result.failed > 0).length)
  const doneCount = $derived((fv?.rows ?? []).filter((r) => r.state === 'done').length)
  const headline = $derived(
    fv?.problem ? fv.problem : broke ? `${broke} of ${fv?.rows.length} requests broke.` : doneCount === (fv?.rows.length ?? 0) && doneCount ? 'Every request handled its bad bodies.' : 'Stopped before it ended.',
  )
</script>

<div class="fz">
  {#if phase === 'idle'}
    <p class="hint">Sends bad bodies to each ticked request in turn: the request’s own JSON body with one thing wrong each time (the wrong type, empty, far too long, a quote that breaks SQL…), in every field. {ticked} ticked. To pick places or write bad values, use the request’s Fuzz tab (under More).</p>
    <div class="grid">
      <Field label="At most this many for each request"><TextInput bind:value={fuzzRun.count} label="Most bad bodies for each request" inputmode="numeric" /></Field>
      <Field label="A pass means">
        <Select fill label="A pass means" bind:value={fuzzRun.expect}>
          {#each FUZZ_EXPECTS as e (e.value)}<option value={e.value}>{e.label}</option>{/each}
        </Select>
      </Field>
    </div>
    <p class="hint">{hint} The number is the total for one request, not for each field (most {FUZZ_MAX}). A request with no JSON body, or one that reads a value an earlier step made, says so and is skipped.</p>
    {#if view.protected}
      <div class="note warn" role="note">
        <Icon name="alert" size="sm" />
        <div>
          <b>{view.env} asks before it changes data.</b> Bad bodies can break or change what is there. Type its name to go on.
          <TextInput bind:value={fuzzRun.confirm} label={`Type ${view.env} to confirm`} placeholder={view.env} />
        </div>
      </div>
    {/if}
    {#if fuzzRun.refused}<p class="hint bad" role="alert">{fuzzRun.refused}</p>{/if}
  {:else}
    <div class="head" aria-live="polite">
      {#if phase === 'running'}
        <b>Sending</b><span class="muted">{doneCount} of {fv?.rows.length} requests done · {fv?.env}</span>
      {:else}
        <b class={broke || fv?.problem ? 'fail' : 'ok'}>{headline}</b><span class="muted">{fv?.env}</span>
      {/if}
    </div>
    {#if fv?.left.length}<p class="hint">Left out, not requests: {fv.left.join(', ')}.</p>{/if}
    <ul class="rows" aria-label="Requests fuzzed">
      {#each fv?.rows ?? [] as r (r.node)}
        <li class={r.result ? (r.result.failed || r.result.problem ? 'fail' : 'ok') : ''}>
          <div class="line">
            <Icon name={r.state === 'done' ? (r.result?.failed || r.result?.problem ? 'cross' : 'check') : r.state === 'running' ? 'refresh' : 'clock'} size="sm" />
            <b>{r.name}</b>
            <span class="muted">
              {#if r.result?.problem}{r.result.problem}
              {:else if r.result}{r.result.cases} sent{r.result.planned > r.result.cases ? ` of ${r.result.planned}` : ''} · {r.result.failed} broke it
              {:else if r.state === 'running'}sending…
              {:else}waiting{/if}
            </span>
          </div>
          {#if r.result && !r.result.problem && (r.result.failures.length || r.result.statuses.length)}
            <div class="detail"><FuzzResultView result={r.result} quiet /></div>
          {/if}
        </li>
      {/each}
    </ul>
    {#if phase === 'finished'}<div class="acts"><Button type="button" small onclick={() => void fuzzRun.clear()}>New fuzz</Button></div>{/if}
  {/if}
</div>

<style>
  .fz { display: flex; flex-direction: column; gap: var(--sp-3); }
  .grid { display: grid; grid-template-columns: repeat(auto-fit, minmax(180px, 1fr)); gap: var(--sp-3); }
  .hint { margin: 0; color: var(--muted); font-size: var(--fs-sm); line-height: 1.45; }
  .hint.bad { color: var(--fail-text); }
  .muted { color: var(--muted); font-size: var(--fs-sm); }
  .head { display: flex; flex-wrap: wrap; gap: var(--sp-2) var(--sp-3); align-items: baseline; }
  .head b { font-size: var(--fs-lg); font-weight: var(--fw-strong); }
  .ok { color: var(--ok-text); }
  .fail { color: var(--fail-text); }
  .rows { list-style: none; margin: 0; padding: 0; border: 1px solid var(--line); border-radius: var(--r-md); }
  .rows li { padding: var(--sp-2) var(--sp-3); border-bottom: 1px solid var(--line); }
  .rows li:last-child { border-bottom: 0; }
  .line { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); }
  .line b { font-weight: var(--fw-strong); color: var(--text); }
  li.fail .line :global(svg) { color: var(--fail-text); }
  li.ok .line :global(svg) { color: var(--ok-text); }
  .detail { margin-top: var(--sp-1-5); }
  .note { display: flex; gap: var(--sp-2); padding: var(--sp-2-5); border-radius: var(--r-md); font-size: var(--fs-sm); }
  .note.warn { background: var(--warn-t); }
  .acts { display: flex; }
</style>
