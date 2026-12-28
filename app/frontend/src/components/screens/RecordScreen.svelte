<script lang="ts">
  // The Record tool. A recording starts only here. While it runs, the Calls tab shows what passes through and the Requests
  // tab shows what they make, to be renamed and tidied as they come; after Stop the review keeps the ones to keep.
  import { onMount } from 'svelte'
  import ScreenPage from '../display/ScreenPage.svelte'
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Select from '../ui/Select.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import RecordPipe from '../record/RecordPipe.svelte'
  import RecordSetup from '../record/RecordSetup.svelte'
  import RecordRules from '../record/RecordRules.svelte'
  import RecordRequests from '../record/RecordRequests.svelte'
  import RecordIgnored from '../record/RecordIgnored.svelte'
  import { live } from '$lib/app/live'
  import { RecorderService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { RecorderForm, RecorderView } from '$lib/app/types'
  import { errorText } from '$lib/app/errors'
  import { barText, changesExisting, credentialsLine, defaultEnvironment, ignoredHeading, keepLabel, keptCount, proxyUrl, startTicked } from '$lib/run/recorder'
  import { ui } from '$lib/app/ui.svelte'

  let view = $state<RecorderView | null>(null)
  let form = $state<RecorderForm>({ addr: '', upstream: '', place: '', examples: true, baseUrl: '' })
  let loadError = $state('')
  let ticked = $state<string[]>([])
  let seen = new Set<string>()
  let ignoredOpen = $state(false)
  let flow = $state(false)
  let flowName = $state('Recorded session')
  let notice = $state('')
  // Where the credentials go: '' keeps none. Chosen again whenever the review is entered; what the person picked stays while it lasts.
  let storeIn = $state<string | null>(null)
  let stop = () => {}

  // The form is what the person last typed while nothing records; while it does, it is what the recording started with.
  function adopt(v: RecorderView) {
    const was = view?.state
    if (v.state !== 'idle' || !was || was !== 'idle') form = { ...v.form }
    if (v.state === 'review') {
      // Entering the review ticks every request but the failed ones; one that appears later (added back, or caught after
      // "Continue recording") follows the same rule, and what was unticked stays unticked.
      const again = seen.size > 0
      const fresh = v.requests.filter((r) => !seen.has(r.key))
      ticked = [...(again ? ticked : []), ...startTicked(fresh)]
      seen = new Set(v.requests.map((r) => r.key))
    } else if (v.state === 'idle' && seen.size > 0) {
      ticked = []
      seen = new Set()
      flow = false
      storeIn = null
    }
    view = v
  }
  function load() {
    loadError = ''
    stop()
    stop = live<RecorderView>('recorder', () => RecorderService.State().catch((e) => { loadError = errorText(e); throw e }), adopt)
  }
  onMount(() => {
    load()
    return () => stop()
  })

  const recording = $derived(view?.state === 'starting' || view?.state === 'recording' || view?.state === 'stopping')
  const portOf = (addr: string) => addr.slice(addr.lastIndexOf(':') + 1)
  const keys = $derived(view ? view.requests.filter((r) => ticked.includes(r.key)).map((r) => r.key) : [])

  async function saveHar() {
    notice = ''
    const r = await RecorderService.SaveHAR().catch((e) => ({ path: '', error: errorText(e) }))
    notice = r.error ? r.error : r.path ? `Saved ${r.path}.` : ''
  }
  function discard() {
    ui.confirm('Discard this recording?', 'The calls it held are thrown away. Nothing has been kept in the collection.', () => RecorderService.Discard(), 'Discard', true)
  }
  const keptN = $derived(view ? keptCount(view.requests, ticked) : 0)
  const environment = $derived(storeIn ?? (view ? defaultEnvironment(view.environments, view.selected) : ''))
  const flowArg = () => (flow ? flowName.trim() || 'Recorded session' : '')
  const doKeep = () => RecorderService.Keep(keys, flowArg(), view && view.credentials.length ? environment : '')
  // Keeping that changes a request the collection has says first what it would change.
  async function keep() {
    if (!view || !changesExisting(view.requests, ticked)) return void doKeep()
    const changes = await RecorderService.Changes(keys, flowArg()).catch(() => [])
    if (!changes.length) return void doKeep()
    const text = changes.map((c) => `${c.action === 'overwrite' ? 'Replace' : c.action === 'version' ? 'Add a version to' : 'Add a scenario to'} ${c.request}${c.lines.map((l) => `\n   · ${l}`).join('')}`).join('\n')
    ui.confirm('Change requests you have?', `${text}\n\nYou can undo this right after.`, () => void doKeep(), 'Keep', false)
  }
</script>

{#if !view}
  <ScreenPage width={860}>
    {#if loadError}
      <p class="note">The recorder could not be loaded: {loadError}</p>
      <Button onclick={load}>Try again</Button>
    {:else}
      <p class="note">Loading the recorder…</p>
    {/if}
  </ScreenPage>
{:else if view.state === 'idle'}
  <ScreenPage width={860}>
    <RecordSetup {view} bind:form />
  </ScreenPage>
{:else if recording}
  <ScreenPage width={1000} column>
    <RecordPipe mode={view.paused ? 'paused' : 'recording'} port={portOf(view.addr || form.addr)} upstream={form.upstream} place={form.place} places={view.places}>
      {#snippet stats()}
        <span class="chip"><strong>{view!.counts.calls}</strong> call{view!.counts.calls === 1 ? '' : 's'}</span>
        <span class="chip"><strong>{view!.counts.requests}</strong> request{view!.counts.requests === 1 ? '' : 's'}</span>
        {#if view!.counts.ignored + view!.counts.unsupported}<span class="chip dim"><strong>{view!.counts.ignored + view!.counts.unsupported}</strong> ignored</span>{/if}
      {/snippet}
    </RecordPipe>
    <header class="head">
      <span class="sr-only" role="status">{barText(view)}</span>
      <div class="rules"><strong>Leave out</strong><RecordRules rules={view.rules} /></div>
      <span class="spacer"></span>
      <Button disabled={view.state !== 'recording'} pressed={view.paused} onclick={() => RecorderService.Pause(!view!.paused)}>{view.paused ? 'Resume' : 'Pause'}</Button>
      <Button variant="stop" disabled={view.state !== 'recording'} onclick={() => RecorderService.Stop()}>Stop recording</Button>
    </header>
    {#if view.error}<p class="err" role="alert">{view.error}</p>{/if}
    {#if view.requests.length === 0}
      <EmptyState compact icon="record" title="Waiting for calls" hint="Point your app or curl at {proxyUrl(view.addr || form.addr)}. Each call is passed on to the API, and the requests they make appear here." />
    {:else}
      <RecordRequests requests={view.requests} statuses={view.statuses} bind:ticked examples={form.examples} calls={view.calls} total={view.counts.calls} />
    {/if}
    <RecordIgnored id="rec-ignored" groups={view.ignored} count={view.counts.ignored + view.counts.unsupported} bind:open={ignoredOpen} />
  </ScreenPage>
{:else}
  <ScreenPage width={1000} column>
    <header class="head">
      <h2>Record · Review</h2>
      <span class="spacer"></span>
      <Button small onclick={() => { ignoredOpen = true; document.getElementById('rec-ignored')?.scrollIntoView({ block: 'nearest' }) }}>{ignoredHeading(view.counts.ignored + view.counts.unsupported)}</Button>
    </header>
    <p class="note">{view.counts.calls} calls made {view.counts.requests} requests. Untick what you do not want; rename them here or later in the collection.{#if view.counts.failed} {view.counts.failed} failed calls are not in the list.{/if}</p>
    {#if view.error}<p class="err" role="alert">{view.error}</p>{/if}
    <RecordRequests requests={view.requests} statuses={view.statuses} bind:ticked examples={form.examples} review calls={view.calls} total={view.counts.calls} />
    <RecordIgnored id="rec-ignored" groups={view.ignored} count={view.counts.ignored + view.counts.unsupported} bind:open={ignoredOpen} />
    <div class="flow">
      <Checkbox bind:checked={flow}>Make a flow from this session</Checkbox>
      {#if flow}<TextInput label="Name of the flow" bind:value={flowName} />{/if}
    </div>
    {#if view.credentials.length}
      <div class="creds">
        <p class="note">{credentialsLine(view.credentials, view.environments)}</p>
        {#if view.environments.length}
          <Select size="sm" label="Store them in" value={environment} onchange={(e) => (storeIn = e.currentTarget.value)}>
            {#each view.environments as e (e)}<option value={e}>{e}</option>{/each}
            <option value="">Do not store them</option>
          </Select>
        {/if}
      </div>
    {/if}
    {#if notice}<p class="note" role="status">{notice}</p>{/if}
    <footer class="foot">
      <Button variant="ghost" danger onclick={discard}>Discard recording</Button>
      <Button onclick={saveHar}>Save session as HAR</Button>
      <span class="spacer"></span>
      <Button disabled={view.state !== 'review'} title="Go back to recording: the calls held stay, and new ones are added" onclick={() => RecorderService.Resume()}>Continue recording</Button>
      <Button variant="primary" disabled={keptN === 0 || view.state !== 'review'} onclick={keep}>{keepLabel(keptN)}</Button>
    </footer>
  </ScreenPage>
{/if}

<style>
  .head { display: flex; align-items: center; gap: var(--sp-2-5); }
  .head h2 { margin: 0; font-size: var(--fs-lg); }
  .chip { border: 1px solid var(--line); border-radius: var(--r-pill); padding: 0 var(--sp-2); background: color-mix(in srgb, var(--bg) 60%, transparent); font-size: var(--fs-sm); }
  .chip.dim { color: var(--muted); }
  .spacer { flex: 1; }
  .note { margin: 0; color: var(--muted); font-size: var(--fs-sm); }
  .err { margin: 0; color: var(--fail-text); }
  .rules { display: flex; align-items: center; flex-wrap: wrap; gap: var(--sp-2-5); }
  .creds { display: flex; align-items: center; flex-wrap: wrap; gap: var(--sp-3); }
  .flow { display: flex; align-items: center; gap: var(--sp-3); }
  .foot { display: flex; align-items: center; gap: var(--sp-2); padding-top: var(--sp-2); border-top: 1px solid var(--line); position: sticky; bottom: 0; background: var(--bg); }
</style>
