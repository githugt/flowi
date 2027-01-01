<script lang="ts">
  // The Record tool. A recording starts only here. While it runs, the Calls tab shows what passes through and the Requests
  // tab shows what they make, to be renamed and tidied as they come; after Stop the review keeps the ones to keep.
  import { onMount } from 'svelte'
  import ToolPage from '../display/ToolPage.svelte'
  import Icon from '../display/Icon.svelte'
  import Button from '../ui/Button.svelte'
  import Stat from '../display/Stat.svelte'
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
  <ToolPage title="Record" sub="Calls sent to the recorder are passed on to the API, and a copy of each is kept." tone="var(--c-red)">
    {#if loadError}
      <p class="banner bad" role="alert">The recorder could not be loaded: {loadError}</p>
      <div class="row"><Button onclick={load}>Try again</Button></div>
    {:else}
      <p class="muted">Loading the recorder…</p>
    {/if}
  </ToolPage>
{:else if view.state === 'idle'}
  <ToolPage title="Record" sub="Calls sent to the recorder are passed on to the API, and a copy of each is kept. When you stop, you choose what to keep." tone="var(--c-red)">
    <RecordSetup {view} bind:form />
  </ToolPage>
{:else if recording}
  <ToolPage title="Record" sub={view.paused ? 'Paused: calls are passed on, and none are kept.' : 'Recording: the requests the calls make appear below as they come.'} tone="var(--c-red)">
    {#snippet actions()}
      <span class="sr-only" role="status">{barText(view!)}</span>
      <Button disabled={view!.state !== 'recording'} pressed={view!.paused} onclick={() => RecorderService.Pause(!view!.paused)}><Icon name={view!.paused ? 'play' : 'pause'} size="sm" />{view!.paused ? 'Resume' : 'Pause'}</Button>
      <Button variant="stop" disabled={view!.state !== 'recording'} onclick={() => RecorderService.Stop()}><Icon name="stop" size="sm" />Stop recording</Button>
    {/snippet}
    <RecordPipe mode={view.paused ? 'paused' : 'recording'} port={portOf(view.addr || form.addr)} upstream={form.upstream} place={form.place} places={view.places}>
      {#snippet stats()}
        <span class="chip" style:--c="var(--c-sky)"><strong>{view!.counts.calls}</strong> call{view!.counts.calls === 1 ? '' : 's'}</span>
        <span class="chip" style:--c="var(--c-green)"><strong>{view!.counts.requests}</strong> request{view!.counts.requests === 1 ? '' : 's'}</span>
        {#if view!.counts.ignored + view!.counts.unsupported}<span class="chip" style:--c="var(--muted)"><strong>{view!.counts.ignored + view!.counts.unsupported}</strong> ignored</span>{/if}
      {/snippet}
    </RecordPipe>
    <div class="card row wrap leave"><h4>Leave out</h4><RecordRules rules={view.rules} /></div>
    {#if view.error}<p class="banner bad" role="alert">{view.error}</p>{/if}
    {#if view.requests.length === 0}
      <div class="card">
        <EmptyState compact icon="record" title="Waiting for calls" hint="Point your app or curl at {proxyUrl(view.addr || form.addr)}. Each call is passed on to the API, and the requests they make appear here." />
      </div>
    {:else}
      <div class="card">
        <RecordRequests requests={view.requests} statuses={view.statuses} bind:ticked examples={form.examples} calls={view.calls} total={view.counts.calls} />
      </div>
    {/if}
    <RecordIgnored id="rec-ignored" groups={view.ignored} count={view.counts.ignored + view.counts.unsupported} bind:open={ignoredOpen} />
  </ToolPage>
{:else}
  <ToolPage title="Record" sub="Review: untick what you do not want, then keep the rest. Rename them here or later in the collection." tone="var(--c-red)">
    {#snippet actions()}
      <Button small onclick={() => { ignoredOpen = true; document.getElementById('rec-ignored')?.scrollIntoView({ block: 'nearest' }) }}>{ignoredHeading(view!.counts.ignored + view!.counts.unsupported)}</Button>
    {/snippet}
    <div class="stats mini">
      <Stat value={view.counts.calls} label={view.counts.calls === 1 ? 'call recorded' : 'calls recorded'} />
      <Stat value={view.counts.requests} label={view.counts.requests === 1 ? 'request made' : 'requests made'} tone="var(--c-green)" />
      <Stat value={view.counts.failed} label={view.counts.failed === 1 ? 'failed call, not in the list' : 'failed calls, not in the list'} tone={view.counts.failed ? 'var(--fail)' : undefined} />
    </div>
    {#if view.error}<p class="banner bad" role="alert">{view.error}</p>{/if}
    <div class="card" style:--edge="var(--c-green)">
      <RecordRequests requests={view.requests} statuses={view.statuses} bind:ticked examples={form.examples} review calls={view.calls} total={view.counts.calls} />
    </div>
    <RecordIgnored id="rec-ignored" groups={view.ignored} count={view.counts.ignored + view.counts.unsupported} bind:open={ignoredOpen} />
    <div class="grid2">
      <div class="card">
        <h4>Also</h4>
        <Checkbox bind:checked={flow}>Make a flow from this session</Checkbox>
        {#if flow}<TextInput label="Name of the flow" bind:value={flowName} />{/if}
      </div>
      {#if view.credentials.length}
        <div class="card" style:--edge="var(--c-amber)">
          <h4>Credentials</h4>
          <p class="muted small">{credentialsLine(view.credentials, view.environments)}</p>
          {#if view.environments.length}
            <Select size="sm" label="Store them in" value={environment} onchange={(e) => (storeIn = e.currentTarget.value)}>
              {#each view.environments as e (e)}<option value={e}>{e}</option>{/each}
              <option value="">Do not store them</option>
            </Select>
          {/if}
        </div>
      {/if}
    </div>
    {#if notice}<p class="muted small" role="status">{notice}</p>{/if}
    <footer class="foot row wrap">
      <Button variant="ghost" danger onclick={discard}>Discard recording</Button>
      <Button onclick={saveHar}>Save session as HAR</Button>
      <span class="grow"></span>
      <Button disabled={view.state !== 'review'} title="Go back to recording: the calls held stay, and new ones are added" onclick={() => RecorderService.Resume()}>Continue recording</Button>
      <Button variant="primary" disabled={keptN === 0 || view.state !== 'review'} onclick={keep}>{keepLabel(keptN)}</Button>
    </footer>
  </ToolPage>
{/if}

<style>
  .leave { align-items: center; }
  .foot { position: sticky; bottom: 0; background: var(--panel); border: 1px solid var(--line); border-radius: var(--r-xl); padding: var(--sp-2) var(--sp-3); box-shadow: var(--elev-3); }
</style>
