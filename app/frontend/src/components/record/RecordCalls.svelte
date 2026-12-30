<script lang="ts">
  // Every call the recorder has passed on, newest first, and what became of it: kept for a request, or ignored and why.
  // A call can be opened to read what went through; credentials in it are already replaced.
  import EmptyState from '../display/EmptyState.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import Status from '../display/Status.svelte'
  import Verb from '../display/Verb.svelte'
  import Peek from '../display/Peek.svelte'
  import PeekList from '../display/PeekList.svelte'
  import Code from '../code/Code.svelte'
  import { RecorderService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { RecCall } from '$lib/app/types'
  import { stateWord } from '$lib/run/recorder'
  import { dotTone as dot } from '$lib/run/traffic'
  import { statusTone } from '$lib/response/statustone'
  import { errorText } from '$lib/app/errors'

  let { calls, total, bare = false }: { calls: RecCall[]; total: number; /** The calls of one request, shown inside its row: no filter and no empty state. */ bare?: boolean } = $props()

  type Detail = Awaited<ReturnType<typeof RecorderService.Call>>
  let show = $state('all')
  let open = $state<number | null>(null)
  let details = $state<Record<number, Detail>>({})
  let failed = $state('')

  const shown = $derived(calls.filter((c) => (show === 'all' ? true : show === 'kept' ? c.state === 'kept' : c.state !== 'kept')))
  const filters = $derived([
    { id: 'all', label: 'All' },
    { id: 'kept', label: 'Kept' },
    { id: 'other', label: 'Left out' },
  ])

  // A click, a tap or Enter opens a row the mouse never rested on, so its detail is asked for here too.
  // Before: it said "Loading…" for good (loading was on the mouse resting only, which an open row also switches off).
  function toggle(seq: number) {
    open = open === seq ? null : seq
    if (open !== null) void fetchCall(seq)
  }
  // Read when the row is about to show: the call's headers and bodies are not part of the list.
  async function fetchCall(seq: number) {
    if (details[seq]) return
    failed = ''
    try {
      details[seq] = await RecorderService.Call(seq)
    } catch (e) {
      failed = errorText(e)
    }
  }
</script>

{#if calls.length === 0 && bare}
  <p class="note">These calls are older than the newest {total} that are listed.</p>
{:else if calls.length === 0}
  <EmptyState compact icon="record" title="Waiting for calls" hint="Point your app or curl at the recorder’s address. Each call is passed on to the API and shown here." />
{:else}
  {#if !bare}
    <div class="top">
      <Segmented label="Show" items={filters} value={show} onpick={(id) => (show = id)} />
      {#if total > calls.length}<span class="note">The newest {calls.length} of {total} calls</span>{/if}
    </div>
  {/if}
  <PeekList>
    {#each shown as c (c.seq)}
      <Peek open={open === c.seq} tone={dot(c.status)} ontoggle={() => toggle(c.seq)} onshow={() => void fetchCall(c.seq)}>
        {#snippet head()}
          <span class="at">{c.at}</span>
          <span class="v"><Verb verb={c.method} short /></span>
          <span class="path" title={c.path}>{c.path}</span>
          <span class="code">{#if c.status}<Status block tone={statusTone(c.status)}>{c.status}</Status>{/if}</span>
          <span class="why" title={c.reason}>{c.state === 'kept' ? 'kept' : c.reason || stateWord(c.state)}</span>
        {/snippet}
        {#if details[c.seq]}
          {@const d = details[c.seq]}
          <p class="url"><code>{d.url}</code>{#if d.truncated}<span class="note"> · a long body is cut</span>{/if}</p>
          <div class="cols">
            <section>
              <h5>Request</h5>
              <dl>{#each d.reqHeaders as h (h.name + h.value)}<dt>{h.name}</dt><dd>{h.value}</dd>{/each}</dl>
              {#if d.reqBody}<Code text={d.reqBody} />{/if}
            </section>
            <section>
              <h5>Answer</h5>
              <dl>{#each d.resHeaders as h (h.name + h.value)}<dt>{h.name}</dt><dd>{h.value}</dd>{/each}</dl>
              {#if d.resBody}<Code text={d.resBody} />{/if}
            </section>
          </div>
        {:else if failed}<p class="err">{failed}</p>
        {:else}<p class="note">Loading…</p>{/if}
      </Peek>
    {/each}
  </PeekList>
  {#if !shown.length && !bare}<EmptyState kind="filtered" compact title="No calls like that yet" onclear={() => (show = 'all')} />{/if}
{/if}

<style>
  .top { display: flex; align-items: center; gap: var(--sp-3); padding: var(--sp-1-5) 0; }
  .note { color: var(--muted); font-size: var(--fs-sm); margin: 0; }
  .at { flex: none; width: 66px; color: var(--muted); font-family: var(--mono); }
  .v { flex: none; width: 56px; display: inline-flex; }
  .path { flex: 1 0 14ch; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-family: var(--mono); }
  .code { flex: none; width: 54px; }
  .why { flex: 0 1 30%; min-width: 6ch; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--muted); }
  .url { margin: 0; padding: var(--sp-2) var(--sp-3) 0; overflow-wrap: anywhere; background: var(--sunk); }
  .cols { display: grid; grid-template-columns: 1fr 1fr; gap: var(--sp-3); padding: var(--sp-2) var(--sp-3); background: var(--sunk); }
  section { min-width: 0; display: flex; flex-direction: column; gap: var(--sp-1-5); }
  h5 { margin: 0; color: var(--muted); font-size: var(--fs-xs); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  dl { margin: 0; display: grid; grid-template-columns: max-content 1fr; gap: var(--sp-0-5) var(--sp-3); font-size: var(--fs-sm); }
  dt { color: var(--muted); }
  dd { margin: 0; font-family: var(--mono); overflow-wrap: anywhere; }
  .err { color: var(--fail-text); margin: 0; }
</style>
