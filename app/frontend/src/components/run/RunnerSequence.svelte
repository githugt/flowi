<script lang="ts">
  import { tick } from 'svelte'
  import Button from '../ui/Button.svelte'
  import Mark from '../display/Mark.svelte'
  import Verb from '../display/Verb.svelte'
  import ResponsePane from '../response/ResponsePane.svelte'
  // What happened, in the order it happened: every request the run sent, step after step and time round after time round,
  // each with how it went. Pick one, here or in the list on the left, and what it sent and what came back shows under the
  // sequence. Go keeps the calls and words them; this asks for what it has not got yet and draws it.
  import { RunnerService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { errorText } from '$lib/app/errors'
  import { runner } from '$lib/run/runnerstate.svelte'
  import { callView } from '$lib/run/callview'
  import { callText, openCall, resultTone, type RunnerCallView, type RunnerSeqRow, type RunWindow } from '$lib/run/runner'

  let { view }: { view: RunWindow } = $props()

  let rows = $state<RunnerSeqRow[]>([])
  let ofRun = 0
  let busy = false
  let again = false
  let problem = $state('')
  let list = $state<HTMLElement>()

  // The calls are asked for from where the window's list ends, so a run that goes on only adds. A new run starts it over.
  async function sync() {
    if (busy) {
      again = true
      return
    }
    busy = true
    try {
      do {
        again = false
        const got = await RunnerService.Sequence(ofRun === view.runNo ? rows.length : 0)
        if (got.run !== ofRun) {
          ofRun = got.run
          rows = got.rows
        } else if (got.rows.length) {
          rows = [...rows, ...got.rows]
        }
      } while (again)
      problem = ''
    } catch (e) {
      problem = errorText(e)
    } finally {
      busy = false
    }
  }
  $effect(() => {
    void view.rev
    void sync()
  })

  const shown = $derived(openCall(rows, runner.picked, runner.pickedCall))
  const rounds = $derived(view.iterations > 1)

  let detail = $state<RunnerCallView | null>(null)
  let latest = 0
  $effect(() => {
    const at = shown
    if (!at) {
      detail = null
      return
    }
    const mine = ++latest
    RunnerService.Call(at.step, at.index).then(
      (v) => {
        if (mine === latest) detail = v
      },
      (e) => {
        if (mine === latest) problem = errorText(e)
      },
    )
  })
  // A step picked in the list on the left is brought into sight here.
  $effect(() => {
    const at = shown
    if (!at) return
    void tick().then(() => list?.querySelector(`[data-seq="${at.seq}"]`)?.scrollIntoView({ block: 'nearest' }))
  })

  const response = $derived(detail?.response)

  // The request that is open is shut by pressing it again; any other opens in its place.
  function pick(r: RunnerSeqRow) {
    if (shown?.seq === r.seq) return void (runner.picked = '')
    runner.picked = r.step
    runner.pickedCall = r.index
  }
</script>

<section class="seq" aria-label="What happened, in order">
  <h4>In the order it happened{rows.length ? ` · ${rows.length} ${rows.length === 1 ? 'request' : 'requests'}` : ''}</h4>
  {#if problem}<p class="bad" role="alert">{problem}</p>{/if}
  {#if rows.length === 0}<p class="muted">{view.phase === 'running' ? 'Nothing has finished yet.' : 'No request was sent.'}</p>{/if}
  <ol class="list" bind:this={list}>
    {#each rows as r, i (r.seq)}
      {#if rounds && r.round && r.round !== rows[i - 1]?.round}<li class="round" role="presentation">{r.round}</li>{/if}
      <li data-seq={r.seq}>
        <Button type="button" variant="ghost" small pressed={shown?.seq === r.seq} onclick={() => pick(r)} title="What it sent and what came back">
          <span class="st {resultTone(r.state)}" role="img" aria-label={r.state}><Mark g={r.state === 'passed' ? '✓' : r.state === 'failed' ? '✗' : '–'} /></span>
          <Verb verb={r.verb || 'GET'} compact />
          <span class="nm">{r.name}</span>
          <span class="tx">{callText(r) || r.state}</span>
        </Button>
      </li>
    {/each}
  </ol>

  {#if shown && detail}
    <div class="one" role="group" aria-label={`What ${shown.name} sent and got`}>
      <p class="head">
        <b>{shown.name}</b>{#if shown.round}<span class="muted">{shown.round}</span>{/if}<span class="muted">{callText(shown) || shown.state}</span>
        <span class="grow"></span>
        <Button type="button" variant="ghost" small onclick={() => (runner.picked = '')}>Hide</Button>
      </p>
      {#if detail.reason}<p class="muted">{detail.reason}</p>{/if}
      {#if detail.row.problem && !response}<p class="bad" role="note">{detail.row.problem}</p>{/if}
      {#if detail.note}<p class="muted">{detail.note}</p>{/if}
      {#if response}
        <div class="pane"><ResponsePane view={callView(shown.name, response)} readonly /></div>
      {/if}
    </div>
  {/if}
</section>

<style>
  .seq { display: flex; flex-direction: column; gap: var(--sp-2); min-width: 0; }
  h4 { margin: 0; font-size: var(--fs-xs); letter-spacing: var(--ls-caps); text-transform: uppercase; color: var(--muted); }
  .list { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-0-5); max-height: 260px; overflow: auto; }
  .list :global(button.ghost.small) { width: 100%; display: flex; align-items: center; justify-content: flex-start; gap: var(--sp-2); text-align: left; }
  .round { margin-top: var(--sp-1-5); color: var(--muted); font-size: var(--fs-xs); letter-spacing: var(--ls-caps); text-transform: uppercase; }
  .nm { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
  .tx { color: var(--muted); margin-left: auto; font-size: var(--fs-sm); white-space: nowrap; }
  .st { display: inline-grid; place-items: center; width: 16px; height: 16px; font-size: var(--fs-xs); font-weight: var(--fw-bold); color: var(--muted); }
  .st.ok { color: var(--ok); }
  .st.bad { color: var(--fail-text); }
  .one { display: flex; flex-direction: column; gap: var(--sp-1-5); min-width: 0; border-top: 1px solid var(--line); padding-top: var(--sp-2); }
  .head { margin: 0; display: flex; gap: var(--sp-2); align-items: center; }
  .grow { flex: 1; }
  /* The response panel fills the box it is in: a box of its own, as tall as it needs to be to read. */
  .pane { height: 460px; display: flex; flex-direction: column; border: 1px solid var(--line); border-radius: var(--r-lg); overflow: hidden; }
  .pane > :global(section) { flex: 1; min-height: 0; }
  .muted { color: var(--muted); font-size: var(--fs-sm); margin: 0; }
  .bad { color: var(--fail-text); font-size: var(--fs-sm); margin: 0; overflow-wrap: anywhere; }
</style>
