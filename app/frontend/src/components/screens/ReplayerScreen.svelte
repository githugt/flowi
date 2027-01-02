<script lang="ts">
  import { app } from '$lib/app/app.svelte'
  import { folding } from '$lib/ui/motion'
  import ToolPage from '../display/ToolPage.svelte'
  import RadioGroup from '../ui/RadioGroup.svelte'
  import Tile from '../display/Tile.svelte'
  import Icon from '../display/Icon.svelte'
  import Select from '../ui/Select.svelte'
  import Status from '../display/Status.svelte'
  import Field from '../ui/Field.svelte'
  import { replayerDraft } from '$lib/run/replayerdraft.svelte'
  import CliLine from '../code/CliLine.svelte'
  import { serveCommand } from '$lib/ui/cliline'
  import TextInput from '../ui/TextInput.svelte'
  import Toggle from '../ui/Toggle.svelte'
  import Button from '../ui/Button.svelte'
  import { onMount } from 'svelte'
  import { live } from '$lib/app/live'
  import { ReplayerService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { ReplayerView } from '$lib/app/types'
  import { errorText } from '$lib/app/errors'
  import TrafficLog from '../response/TrafficLog.svelte'
  import ExamplesFeed from '../examples/ExamplesFeed.svelte'
  import { forwardPreview } from '$lib/run/replayer'
  import { recordedHeadline, recordedList } from '$lib/run/recorded'
  import type { ForwardPreview } from '$lib/app/types'
  import Tabs from '../ui/Tabs.svelte'
  import { copy } from '$lib/ui/clip'
  import { faultCount, faultsGate, headline, serveUrl } from '$lib/run/replayerhead'

  let view = $state<ReplayerView | null>(null)
  let form = $state<ReplayerView['form']>({ addr: '', latency: '', sequence: false, cors: false, strict: false, forward: '', forwardTo: '', forwardOnly: '', env: '', recordTo: '', recordFolder: '', recordHar: '', faultErrorPercent: '', faultStatus: '', faultDropPercent: '', faultJitter: '', faultCutPercent: '', faultBodyRate: '' })
  let seeded = false
  // Every change is kept for the replay bar and for the next time this tab is shown.
  $effect(() => {
    if (seeded) replayerDraft.form = { ...form }
  })

  // The form starts from the defaults Go read; after that it is the user's.
  function adopt(v: ReplayerView) {
    view = v
    if (!seeded || v.state !== 'stopped') {
      // A stopped replayer shows what was typed last (here or in the bar); a running one shows what it started with.
      form = v.state === 'stopped' && replayerDraft.form ? { ...replayerDraft.form } : { ...v.form }
      seeded = v.state === 'stopped' ? seeded : true
    }
    if (!seeded && v.form.addr) seeded = true
  }

  // Before this, a state that never came (or failed) left the tab blank, with nothing to say why or to try again.
  let loadError = $state('')
  let stop = () => {}
  function load() {
    loadError = ''
    stop()
    stop = live<ReplayerView>('replayer', () => ReplayerService.State().catch((e) => { loadError = errorText(e); throw e }), adopt)
  }
  onMount(() => {
    load()
    return () => stop()
  })

  // Where each API of the saved requests is, for the preview; looked up again when the saved requests may have changed.
  let targets = $state<ForwardPreview | null>(null)
  $effect(() => {
    if (view && !running) ReplayerService.Preview().then((p) => (targets = p)).catch(() => (targets = null))
  })
  const preview = $derived(forwardPreview(form, targets, (id) => view?.targets.find((t) => t.id === id)?.label ?? ''))
  const modes = [
    { value: '', label: 'Replay only', hint: 'Saved responses only; calls with no saved answer are not found.' },
    { value: 'pass', label: 'Pass through', hint: 'Calls with no saved answer go to the real API; nothing is saved.' },
    { value: 'save', label: 'Pass through and save', hint: 'As pass through, and the answers are saved so the next call is replayed.' }
  ] as const

  const running = $derived(view?.state === 'running' || view?.state === 'stopping')
  const head = $derived(headline(view?.state ?? 'stopped', view?.addr ?? ''))
  const gate = $derived(faultsGate(form))
  let tab = $state('mode')
  const tabs = $derived([
    { id: 'mode', label: 'Mode' },
    { id: 'faults', label: 'Faults', count: faultCount(form) || undefined },
    { id: 'record', label: 'Forward and save' },
  ])
</script>

{#if !view}
  <ToolPage title="Replayer" sub="Answers calls with the responses saved in your requests’ examples" tone="var(--c-teal)">
    {#if loadError}
      <p class="banner bad" role="alert">The replayer could not be loaded: {loadError}</p>
      <CliLine command={serveCommand(form)} />
      <div class="row"><Button onclick={load}>Try again</Button></div>
    {:else}
      <p class="muted">Loading the replayer…</p>
    {/if}
  </ToolPage>
{:else}
  <ToolPage title="Replayer" sub="Answers calls with the responses saved in your requests’ examples" tone="var(--c-teal)">
    <!-- The state and the two things done to it stay in view while the settings below scroll. -->
    <div class="card row wrap now" style:--edge={running ? 'var(--c-green)' : 'var(--line)'}>
      <Tile icon="replay" tone={running ? 'var(--c-green)' : 'var(--c-teal)'} />
      <div class="grow">
        <span class="state" role="status"><Status plain tone={head.tone === 'ok' ? 'ok' : head.tone === 'busy' ? 'warn' : ''}>{head.text}</Status></span>
        <small>{running ? 'Calls sent to this address are answered from your saved examples.' : 'Nothing is answered until you start it. Triggers and schedules are not run here.'}</small>
      </div>
      {#if running}<Button small title="Copy the address a client calls" onclick={() => copy(serveUrl(view!.addr), 'the replayer address')}><Icon name="copy" size="sm" />Copy address</Button>{/if}
      <Button title="Empty the list of calls answered" onclick={() => ReplayerService.Clear()}>Clear calls</Button>
      {#if running}
        <Button variant="stop" disabled={view.state === 'stopping'} onclick={() => ReplayerService.Stop()}><Icon name="stop" size="sm" />{view.state === 'stopping' ? 'Stopping…' : 'Stop'}</Button>
      {:else}
        <Button variant="go" disabled={view.state === 'starting'} onclick={() => ReplayerService.Start(form)}><Icon name="play" size="sm" />{view.state === 'starting' ? 'Starting…' : 'Start'}</Button>
      {/if}
    </div>
    {#if view.error}<p class="banner bad" role="alert">{view.error}</p>{/if}
    {#each view.notes as n}<p class="muted small">{n}</p>{/each}
    <div class="cols" class:running>
      <div class="col formcol">
        <Tabs label="Replayer settings" items={tabs} active={tab} onpick={(id) => (tab = id)} />
        {#if tab === 'mode'}
          <div class="card">
            <div class="grid2">
              <Field label="Listen on (host:port)"><TextInput mono bind:value={form.addr} disabled={running} /></Field>
              <Field label="Latency (e.g. 250ms)"><TextInput mono bind:value={form.latency} disabled={running} /></Field>
            </div>
            <RadioGroup legend="Calls no saved response can answer" options={modes} bind:value={form.forward} row boxed disabled={running} />
            <div class="checks">
              <Toggle checked={form.sequence} disabled={running} onchange={(on) => (form.sequence = on)} title="When one request has several saved responses, answer the first call with the first, the second call with the second, and so on, instead of always the same one.">Answer repeated calls with the saved responses in turn</Toggle>
              <Toggle checked={form.strict} disabled={running || !!form.forward} onchange={(on) => (form.strict = on)} title="A call that breaks the API description (an unknown path or method, a bad parameter, an invalid body) is answered with a 400 and a problem document, instead of a 404, a 405 or the saved answer. It needs forwarding to be off.">Strict: refuse calls that break the API description</Toggle>
              <Toggle checked={form.cors} disabled={running} onchange={(on) => (form.cors = on)}>Allow browsers (CORS)</Toggle>
            </div>
          </div>
        {:else if tab === 'faults'}
          <div class="card" style:--edge="var(--c-amber)">
            <h3>Make it misbehave on purpose</h3>
            <p class="muted small">To try retries, timeouts and error handling.</p>
            {#if !gate.enabled}<p class="banner warn" role="note">{gate.reason}</p>{/if}
            <fieldset class="faults grid2" aria-label="Faults" disabled={running || !gate.enabled}>
              <Field label="Answer with an error (% of calls)"><TextInput mono bind:value={form.faultErrorPercent} placeholder="0" inputmode="decimal" /></Field>
              <Field label="Error status (default 503)"><TextInput mono bind:value={form.faultStatus} placeholder="503" inputmode="numeric" /></Field>
              <Field label="Drop the connection (% of calls)"><TextInput mono bind:value={form.faultDropPercent} placeholder="0" inputmode="decimal" /></Field>
              <Field label="Extra random delay up to"><TextInput mono bind:value={form.faultJitter} placeholder="e.g. 300ms" /></Field>
              <Field label="Cut the body off half way (% of calls)"><TextInput mono bind:value={form.faultCutPercent} placeholder="0" inputmode="decimal" /></Field>
              <Field label="Send bodies slowly (bytes a second)"><TextInput mono bind:value={form.faultBodyRate} placeholder="e.g. 2000" inputmode="numeric" /></Field>
            </fieldset>
            <p class="muted small">A request can override this for one call with the header <code>X-Flowi-Fault</code>: <code>none</code>, <code>drop</code>, <code>cut</code>, <code>slow:2000</code>, <code>error</code> or <code>error:418</code>. Answers made this way show <code>fault</code> in the Matched column. Faults apply only to calls that match a saved request, and not while forwarding.</p>
          </div>
        {:else}
          <div class="card">
            <p class="muted small">To make requests from calls to an API, use <Button variant="link" small onclick={() => app.openScreen('screen:record', 'Record')}>the Record page</Button>.</p>
            <details use:folding class="where" class:off={!form.forward} open>
              <summary>Limit or redirect where calls go (optional){#if !form.forward} — pass through to use these{/if}</summary>
              <fieldset class="inner" disabled={running || !form.forward}>
                <Field label="Send everything to this one API (leave empty to use each request's own API)"><TextInput mono bind:value={form.forwardTo} disabled={running || !form.forward} placeholder="https://api.example.test" /></Field>
                <Field label="Only forward to these APIs (comma separated base URLs; leave empty to allow any)"><TextInput mono bind:value={form.forwardOnly} disabled={running || !form.forward || !!form.forwardTo.trim()} placeholder="https://api.example.test, https://other.example.test" /></Field>
                <Field label="Save requests of new calls in (pass through and save, with one API set above)">
                  <Select bind:value={form.recordTo} disabled={running || form.forward !== 'save'}>{#each view.targets as t}<option value={t.id}>{t.label}</option>{/each}</Select>
                </Field>
                <Field label="Folder in that collection (default: recorded; a path like api/recorded)">
                  <TextInput mono bind:value={form.recordFolder} disabled={running || form.forward !== 'save'} placeholder="recorded" />
                </Field>
              </fieldset>
            </details>
            <Field label="Also write every call the replayer handles to a HAR file (in order, credentials masked; Import → HAR turns it into a flow)">
              <TextInput mono bind:value={form.recordHar} disabled={running} placeholder="/path/to/session.har (optional)" />
            </Field>
          </div>
        {/if}
        <div class="card preview" style:--edge="var(--c-teal)" aria-label="What the replayer will do" role="region">
          <h4>What it will do</h4>
          <ul>{#each preview as l}<li class={l.tone}>{l.text}</li>{/each}</ul>
        </div>
        <!-- The examples it can serve are part of setting it up, so they stay under the settings; the calls it answers are the right-hand column. -->
        <ExamplesFeed />
      </div>
      <div class="col logcol">
        {#if view.recorded.count > 0}
          {@const list = recordedList(view.recorded)}
          <div class="card" style:--edge="var(--c-green)" role="status">
            <b>{recordedHeadline(view.recorded)}</b>
            <ul class="recorded">{#each list.shown as r (r)}<li><code>{r}</code></li>{/each}{#if list.more}<li class="muted">and {list.more} more</li>{/if}</ul>
            <p class="muted small">They are saved in the collection's requests folder. Find them in the sidebar under that folder.</p>
          </div>
        {/if}
        <div class="card"><TrafficLog rows={view.traffic} addr={view.addr} /></div>
      </div>
    </div>
  </ToolPage>
{/if}

<style>
  .now { position: sticky; top: 0; z-index: var(--z-lift); align-items: center; }
  .state { display: block; font-weight: var(--fw-strong); }
  .cols { display: flex; flex-direction: column; gap: calc(var(--sp-3) + var(--sp-0-5)); }
  /* While it runs, the calls it answers are beside the settings (and the examples under them), not below. */
  .cols.running { flex-direction: row; align-items: flex-start; }
  .running .formcol { flex: none; width: 440px; }
  .running .logcol { flex: 1; }
  .faults { border: 0; padding: 0; margin: 0; min-width: 0; }
  .running .faults { grid-template-columns: minmax(0, 1fr); }
  .running .grid2 { grid-template-columns: minmax(0, 1fr); }
  .where.off { opacity: 0.6; }
  .inner { border: 0; padding: 0; margin: 0; min-width: 0; display: flex; flex-direction: column; gap: var(--sp-2-5); }
  .where summary { margin-bottom: var(--sp-2); }
  .checks { display: flex; gap: var(--sp-3) var(--sp-5); flex-wrap: wrap; }
  .recorded { margin: 0; padding-left: calc(var(--sp-4) + var(--sp-0-5)); font: var(--fs-sm) var(--mono); }
  .preview ul { margin: 0; padding-left: calc(var(--sp-4) + var(--sp-0-5)); display: flex; flex-direction: column; gap: var(--sp-1); font-size: var(--fs-sm); }
  .preview .ok { color: var(--ok); }
  .preview .warn { color: var(--muted); }
  .preview .bad { color: var(--fail-text); }
  /* Too narrow for two columns: the calls go on top, at the full width, and the settings under them. */
  @container (max-width: 820px) {
    .cols.running { flex-direction: column; align-items: stretch; }
    .running .formcol { width: auto; }
    .running .logcol { order: -1; }
  }
</style>
