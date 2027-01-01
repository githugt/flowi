<script lang="ts">
  import Icon from '../display/Icon.svelte'
  import Pill from '../display/Pill.svelte'
  import Tile from '../display/Tile.svelte'
  import ToolPage from '../display/ToolPage.svelte'
  // Where flowi's traces go: the address of the person's own OpenTelemetry collector. This is their data sent to
  // their own server, so it is kept apart from Usage reporting, which says what is sent to the project.
  import { onMount } from 'svelte'
  import { TracingService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { live } from '$lib/app/live'
  import Button from '../ui/Button.svelte'
  import Toggle from '../ui/Toggle.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import { agoText } from '$lib/request/tracing'

  interface TracingView {
    endpoint: string
    headerNames: string[]
    propagate: boolean
    problem?: string
    running: boolean
    sent: number
    failed: number
    dropped: number
    lastError?: string
    lastExport?: string
    test: { state: string; message: string }
  }
  let view = $state<TracingView | null>(null)
  // The form is the person's draft: it is filled once from what is stored, and Go's later changes (the export
  // counts) must not overwrite what they are typing.
  let endpoint = $state('')
  let headers = $state('')
  let propagate = $state(false)
  let filled = false
  let now = $state(Date.now())

  function follow(v: TracingView) {
    view = v
    if (filled) return
    filled = true
    endpoint = v.endpoint
    propagate = v.propagate
  }
  onMount(() => {
    const off = live<TracingView>('tracing', () => TracingService.State(), follow)
    // The counts change while the page is open, without a settings change to announce them.
    const tick = setInterval(() => {
      now = Date.now()
      TracingService.State().then((v) => view && (view = { ...(v as TracingView) }))
    }, 3000)
    return () => (off(), clearInterval(tick))
  })

  const lines = $derived(headers.split('\n').map((l) => l.trim()).filter(Boolean))
  const changed = $derived(!!view && (endpoint.trim() !== view.endpoint || propagate !== view.propagate || lines.length > 0))
  const save = () => TracingService.Save(endpoint, lines, propagate).then(() => (headers = ''))

  // The usual collectors. Picking one fills in the address it listens on by default; Honeycomb also needs a key.
  const COLLECTORS = [
    { name: 'Jaeger', at: 'localhost:4318', url: 'http://localhost:4318', tone: 'var(--c-sky)', header: '' },
    { name: 'Grafana Tempo', at: 'tempo:4318', url: 'http://tempo:4318', tone: 'var(--c-amber)', header: '' },
    { name: 'Honeycomb', at: 'api.honeycomb.io', url: 'https://api.honeycomb.io', tone: 'var(--warn)', header: 'x-honeycomb-team=…' },
    { name: 'Other (OTLP)', at: 'your address', url: '', tone: 'var(--c-purple)', header: '' },
  ]
  let other = $state(false)
  const picked = $derived(COLLECTORS.find((c) => c.url && c.url === endpoint.trim())?.name ?? (endpoint.trim() || other ? 'Other (OTLP)' : ''))
  let needsToken = $state(false)
  function pick(c: (typeof COLLECTORS)[number]) {
    other = !c.url
    endpoint = c.url
    if (c.header) needsToken = true
  }
  const headerHint = $derived(view?.headerNames.length ? 'Leave empty to keep the headers above, or enter new ones to replace them' : `${COLLECTORS.find((c) => c.name === picked)?.header || 'Authorization=Bearer …'}   (one per line)`)

  // A made-up run, to show what a trace looks like before there is one.
  const SAMPLE = [
    { label: 'run: checkout', from: 0, width: 100, tone: 'var(--accent)', took: '3.2 s', depth: 0 },
    { label: 'Log in', from: 0, width: 11, tone: 'var(--c-green)', took: '350 ms', depth: 1 },
    { label: 'Create an order', from: 12, width: 27, tone: 'var(--c-green)', took: '870 ms', depth: 1 },
    { label: 'sign body (hook)', from: 13, width: 4, tone: 'var(--c-purple)', took: '120 ms', depth: 2 },
    { label: 'Pay for an order', from: 40, width: 55, tone: 'var(--fail)', took: '1.8 s · 500', depth: 1 },
    { label: 'Clean up', from: 96, width: 4, tone: 'var(--c-amber)', took: '130 ms', depth: 1 },
  ]
</script>

{#if view}
  <ToolPage title="Tracing" sub="See how long each step took, in your own tools" tone="var(--c-teal)">
    {#snippet actions()}
      <Pill tone={view!.running ? 'var(--c-green)' : 'var(--muted)'} icon={view!.running ? 'check' : undefined}>{view!.running ? 'Sending traces' : 'Off'}</Pill>
    {/snippet}

    <div class="split s12">
      <div class="col">
        <section class="card step">
          <span class="num" aria-hidden="true">1</span>
          <h3>Where do traces go?</h3>
          <div class="grid2" role="group" aria-label="Collector">
            {#each COLLECTORS as c (c.name)}
              <button type="button" class="kind row" class:sel={picked === c.name} aria-pressed={picked === c.name} style:--c={c.tone} onclick={() => pick(c)}>
                <Tile icon="trace" tone={c.tone} size={30} />
                <span><b>{c.name}</b><small>{c.at}</small></span>
              </button>
            {/each}
          </div>
        </section>

        <section class="card step">
          <span class="num" aria-hidden="true">2</span>
          <h3>Address</h3>
          <TextInput bind:value={endpoint} mono placeholder="http://localhost:4318" label="Collector address" />
          <details open={needsToken || view.headerNames.length > 0}>
            <summary>Needs a token? Add headers</summary>
            {#if view.headerNames.length}
              <div class="row wrap have">
                {#each view.headerNames as n}<span class="chip mono">{n} <i>••••</i></span>{/each}
                <Button small variant="ghost" onclick={() => TracingService.ClearHeaders()}>Remove</Button>
              </div>
            {/if}
            <textarea bind:value={headers} rows="2" spellcheck="false" aria-label="New headers" placeholder={headerHint}></textarea>
            <p class="muted small">Values are stored, never shown again.</p>
          </details>
          <div class="join">
            <Toggle checked={propagate} onchange={(v) => (propagate = v)}>Let the APIs I call join the trace</Toggle>
            <small>Adds a <span class="mono">traceparent</span> header to outgoing requests.</small>
          </div>
        </section>

        <section class="card step">
          <span class="num" aria-hidden="true">3</span>
          <h3>Try it</h3>
          <div class="row wrap">
            <Button disabled={!endpoint.trim() || view.test.state === 'testing'} title={endpoint.trim() ? 'Sends one small trace to this address' : 'Enter an address first'} onclick={() => TracingService.Test(endpoint, lines)}><Icon name="send" size="sm" />Send a test trace</Button>
            <Button variant="primary" disabled={!changed} onclick={save}><Icon name="check" size="sm" />{view.endpoint && !endpoint.trim() ? 'Save and switch off' : 'Save and switch on'}</Button>
          </div>
          {#if view.test.state === 'testing'}
            <p class="muted" role="status">Sending…</p>
          {:else if view.test.state === 'ok'}
            <p class="banner ok" role="status"><Icon name="check" size="sm" />{view.test.message}</p>
          {:else if view.test.state === 'failed'}
            <p class="banner bad" role="status"><Icon name="alert" size="sm" />{view.test.message}</p>
          {/if}
          {#if view.running}
            <p class="muted small">{view.sent} sent{view.failed ? ` · ${view.failed} failed` : ''}{view.dropped ? ` · ${view.dropped} dropped` : ''}{view.lastExport ? ` · last ${agoText(view.lastExport, now)}` : ' · none yet; run something'}</p>
          {/if}
          {#if view.running && view.lastError}<p class="banner bad">The last export failed: {view.lastError}</p>{/if}
          {#if view.problem}<p class="banner bad">{view.problem}</p>{/if}
        </section>
      </div>

      <div class="col">
        <section class="card">
          <h4>What you will see</h4>
          <div class="wf" role="img" aria-label="An example trace: a run of 3.2 seconds with its steps as bars on a timeline">
            {#each SAMPLE as row (row.label)}
              <div>
                <span style:padding-left="{row.depth * 14}px">{row.label}</span>
                <div><i style:left="{row.from}%" style:width="{row.width}%" style:background={row.tone}></i></div>
                <em>{row.took}</em>
              </div>
            {/each}
          </div>
        </section>
        <section class="card row">
          <Tile icon="seal" tone="var(--c-green)" size={34} />
          <div><b>Never sent</b><small>request or response bodies, headers, secret values</small></div>
        </section>
      </div>
    </div>
  </ToolPage>
{/if}

<style>
  details textarea { box-sizing: border-box; width: 100%; margin-top: var(--sp-1-5); font: var(--fs-sm) var(--mono); resize: vertical; }
  .have { margin-top: var(--sp-1-5); }
  .chip i { font-style: normal; color: var(--muted); }
  .join { display: flex; flex-direction: column; gap: var(--sp-1); }
</style>
