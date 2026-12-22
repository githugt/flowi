<script lang="ts">
  import { untrack } from 'svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Peek from '../display/Peek.svelte'
  import PeekList from '../display/PeekList.svelte'
  import Status from '../display/Status.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import Verb from '../display/Verb.svelte'
  import SearchField from '../ui/SearchField.svelte'
  import { TRAFFIC_MODES, dotTone as dot, filterTraffic, type TrafficMode, type TrafficRow } from '$lib/run/traffic'
  import { callCurl } from '$lib/run/callcurl'
  import { copy } from '$lib/ui/clip'
  import Button from '../ui/Button.svelte'
  import { statusTone as tone } from '$lib/response/statustone'
  import { tookTone } from '$lib/response/took'
  import Code from '../code/Code.svelte'
  import { ReplayerService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { CallView, CallPart } from '$lib/app/types'

  let { rows, addr = '' }: { rows: TrafficRow[]; addr?: string } = $props()

  let query = $state('')
  let mode = $state<TrafficMode>('all')
  // The call opened in place, by its number. While it is open the list holds still: calls that arrive are counted and
  // wait, so what is being read does not move down the page.
  let open = $state<number | null>(null)
  let heldAt = $state<number | null>(null)
  let reading = $state(false)
  const held = $derived(heldAt !== null && (reading || rows.some((r) => r.seq === open)) ? heldAt : null)
  const newest = () => rows.reduce((n, r) => Math.max(n, r.seq), 0)
  // The pointer resting on a call holds the list as an open one does.
  function read(on: boolean) {
    reading = on
    if (on) heldAt ??= newest()
    else if (open === null) heldAt = null
  }
  const fetchCall = async (seq: number) => {
    calls[seq] ??= (await ReplayerService.Call(seq)) as CallView
  }
  const visible = $derived(held === null ? rows : rows.filter((r) => r.seq <= held))
  const waiting = $derived(rows.length - visible.length)
  const shown = $derived(filterTraffic(visible, query, mode))
  // What was already logged when the list was drawn does not arrive; only what comes after does.
  const newestAtOpen = untrack(() => rows.reduce((n, r) => Math.max(n, r.seq), 0))
  // The headers and bodies of calls that were opened, by number: fetched once, as the rows do not carry them.
  let calls = $state<Record<number, CallView>>({})
  async function toggle(seq: number) {
    const was = held
    open = open === seq ? null : seq
    heldAt = open === null ? null : (was ?? newest())
    if (open !== null) await fetchCall(seq)
  }
  // What the log knows of a call besides the line: the saved answer it got and what was added on purpose.
  const detailOf = (t: TrafficRow): [string, string][] =>
    ([
      ['Matched request', t.request],
      ['Version', t.version],
      ['Answered with', t.example ? `${t.example}${t.source ? ` (${t.source})` : ''}` : ''],
      ['About this answer', t.sourceNote],
      ['Delay added', t.delay],
      ['Time to answer', t.duration],
      ['From', t.remote],
    ] as [string, string][]).filter(([, v]) => v)
</script>

{#snippet part(title: string, p: CallPart)}
  <section>
    <h5>{title}</h5>
    {#if p.headers.length}
      <dl class="hdr">{#each p.headers as h}<dt>{h.name}</dt><dd>{h.value}</dd>{/each}</dl>
    {/if}
    {#if p.body}<Code text={p.body} />{:else}<p class="none">No body.</p>{/if}
    {#if p.truncated}<p class="none">Cut here: only the first part of the body is kept.</p>{/if}
  </section>
{/snippet}

<div class="log">
  <div class="bar">
    <div class="find"><SearchField small bind:value={query} placeholder="Filter calls" label="Filter calls" /></div>
    <Segmented label="Which calls" items={TRAFFIC_MODES} value={mode} onpick={(id) => (mode = id as typeof mode)} />
    <!-- In the bar, not above the list: a button that appears there would push the row being read. -->
    {#if waiting > 0}<button type="button" class="newpill pop-in key key-accent" onclick={() => { open = heldAt = null; reading = false }}>{waiting} new {waiting === 1 ? 'call' : 'calls'}</button>
    {:else}<span class="count-note">{shown.length === rows.length ? `${rows.length} calls` : `${shown.length} of ${rows.length}`}</span>{/if}
  </div>
  <PeekList onreading={read}>
    {#each shown as t (t.seq)}
      <Peek open={open === t.seq} tone={dot(t.status)} fresh={t.seq > newestAtOpen} ontoggle={() => toggle(t.seq)} onshow={() => void fetchCall(t.seq)}>
        {#snippet head()}
          <span class="at">{t.at}</span>
          <span class="v"><Verb verb={t.method} short /></span>
          <span class="path" title={t.path}>{t.path}</span>
          <span class="code"><Status block tone={tone(t.status)}>{t.status}</Status></span>
          <span class="match" title="How the call was answered">{t.match}{t.request ? ' · ' + t.request : ''}{#if t.synthesized}<span class="synth" title={t.sourceNote}>synthesized</span>{/if}</span>
          <span class="took num {tookTone(t.duration)}">{t.duration}</span>
        {/snippet}
        <dl class="det">
          {#each detailOf(t) as [k, v]}<dt>{k}</dt><dd>{v}</dd>{/each}
        </dl>
        <div class="copyrow"><Button small variant="ghost" onclick={() => copy(callCurl(addr, t, calls[t.seq]?.captured ? calls[t.seq].sent : undefined), 'the call as curl')}>Copy as curl</Button></div>
        {#if calls[t.seq]?.captured}
          <div class="msgs">
            {@render part('What the caller sent', calls[t.seq].sent)}
            {@render part('What it was answered with', calls[t.seq].got)}
          </div>
        {/if}
      </Peek>
    {/each}
  </PeekList>
  {#if !rows.length}<EmptyState icon="log" title="No calls yet" compact />{:else if !shown.length}<EmptyState kind="filtered" compact {query} onclear={() => { query = ''; mode = 'all' }} />{/if}
</div>

<style>
  .log { display: flex; flex-direction: column; gap: 1px; container-type: inline-size; }
  .bar { display: flex; align-items: center; gap: var(--sp-2); padding-bottom: var(--sp-1-5); }
  .find { flex: 1; max-width: 280px; }
  .code { flex: none; width: 54px; }
  .count-note { margin-left: auto; color: var(--muted); font-size: var(--fs-sm); }
  .newpill { flex: none; margin-left: auto; border: 0; border-radius: var(--r-pill); height: 26px; padding: 0 var(--sp-3); background: var(--primary-fill); color: var(--on-primary); font-family: inherit; font-size: var(--fs-sm); font-weight: var(--fw-strong); cursor: pointer; box-shadow: var(--shadow-lift); }
  .copyrow { padding: var(--sp-0-5) var(--sp-3) var(--sp-1); background: var(--sunk); }
  .det { margin: 0; padding: var(--sp-2) var(--sp-3) var(--sp-2-5); display: grid; grid-template-columns: max-content 1fr; gap: var(--sp-1) var(--sp-4); font-size: var(--fs-sm); background: var(--sunk); border-radius: var(--r-md) var(--r-md) 0 0; }
  .msgs { display: grid; grid-template-columns: 1fr 1fr; gap: var(--sp-3); padding: 0 var(--sp-3) var(--sp-2-5); background: var(--sunk); border-radius: 0 0 var(--r-md) var(--r-md); }
  .msgs h5 { margin: 0 0 var(--sp-1); color: var(--muted); font-size: var(--fs-xs); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  .msgs section { min-width: 0; display: flex; flex-direction: column; gap: var(--sp-1-5); }
  .hdr { margin: 0; display: grid; grid-template-columns: max-content 1fr; gap: var(--sp-0-5) var(--sp-3); font-size: var(--fs-sm); }
  .hdr dt { color: var(--muted); }
  .hdr dd { margin: 0; font-family: var(--mono); overflow-wrap: anywhere; }
  .det dd { margin: 0; font-family: var(--mono); overflow-wrap: anywhere; }
  .at { flex: none; width: 66px; color: var(--muted); font-family: var(--mono); }
  .v { flex: none; width: 56px; display: inline-flex; }
  .path { flex: 1 0 14ch; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-family: var(--mono); }
  /* Fixed widths, so the rows of 200 and 404 line up whatever the status and how it was answered say. */
  .match { flex: 0 1 28%; min-width: 6ch; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--muted); }
  .synth { margin-left: var(--sp-1); padding: 0 var(--sp-1); border-radius: var(--r-pill); background: var(--tint-accent); color: var(--accent); font-size: var(--fs-sm); }
  .took { flex: none; width: 58px; text-align: right; color: var(--muted); font-family: var(--mono); }
  .took.slow { color: var(--warn); }
  .took.verySlow { color: var(--fail-text); }
  .none { color: var(--muted); font-size: var(--fs-sm); margin: var(--sp-2) 0; }
  /* A narrow log keeps when, what was asked and the answer; how it was answered and how long are in the open row. */
  @container (max-width: 520px) {
    .match, .took { display: none; }
  }
</style>
