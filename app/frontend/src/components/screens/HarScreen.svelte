<script lang="ts">
  // A HAR a customer or a colleague sent, read as what happened: each call in order on one timeline, the one that
  // failed opened beside it. Go reads the file and masks its credentials; nothing is written to disk.
  import { onMount } from 'svelte'
  import { HARService, SystemService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import ToolPage from '../display/ToolPage.svelte'
  import Pill from '../display/Pill.svelte'
  import Icon from '../display/Icon.svelte'
  import Button from '../ui/Button.svelte'
  import CopyButton from '../ui/CopyButton.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import SearchField from '../ui/SearchField.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Modal from '../ui/Modal.svelte'
  import { app } from '$lib/app/app.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { errorText } from '$lib/app/errors'
  import Verb from '../display/Verb.svelte'
  import { statusColour } from '$lib/response/statustone'

  interface Row {
    index: number; method: string; status: number; path: string; left: number; width: number
    duration: string; error: boolean; failed: boolean; again?: string; againSame?: boolean
  }
  interface List { open: boolean; summary: string; rows: Row[]; again?: string }
  interface Header { name: string; value: string; masked: boolean }
  interface Detail {
    index: number; method: string; path: string; url: string; status: number; statusText: string
    requestHeaders: Header[]; requestBody: string; responseHeaders: Header[]; responseBody: string
    timing: { name: string; left: number; width: number; text: string }[]; note?: string; again?: string
  }

  const FILTERS = [{ id: 'all', label: 'All' }, { id: 'errors', label: 'Errors' }, { id: 'slow', label: 'Slow' }, { id: 'api', label: 'API only' }]
  const SIDES = [{ id: 'request', label: 'Request' }, { id: 'response', label: 'Response' }, { id: 'timing', label: 'Timing' }]

  let list = $state<List>({ open: false, summary: '', rows: [] })
  let filter = $state('all')
  let query = $state('')
  let detail = $state<Detail | null>(null)
  let side = $state('response')
  let picking = $state(false) // the drop zone is shown over an open file, to open another
  let path = $state('')
  let over = $state(false)
  let running = $state(false)
  let run = $state<{ base: string; authorization: string; writes: boolean; send: number; changing: number } | null>(null)
  let asked = 0

  async function refresh() {
    const n = ++asked
    const v = (await HARService.Rows(filter, query)) as List
    if (n === asked) list = { ...v, rows: v.rows ?? [] }
  }
  async function pick(index: number) {
    try {
      detail = (await HARService.Detail(index)) as Detail
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }
  // What a file opens on: the first call that failed, which is what a HAR is usually sent for.
  async function show(v: List) {
    list = { ...v, rows: v.rows ?? [] }
    picking = false
    filter = 'all'
    query = ''
    side = 'response'
    detail = null
    const first = list.rows.find((r) => r.failed) ?? list.rows.find((r) => r.error) ?? list.rows[0]
    if (first) await pick(first.index)
  }
  async function open(at: string) {
    if (!at.trim()) return
    try {
      await show((await HARService.Open(at)) as List)
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }
  async function choose() {
    try {
      const at = await SystemService.PickFile('Open a HAR file')
      if (at) await open(at)
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }
  async function drop(e: DragEvent) {
    e.preventDefault()
    over = false
    const file = e.dataTransfer?.files?.[0]
    if (!file) return
    try {
      await show((await HARService.OpenText(file.name, await file.text())) as List)
    } catch (err) {
      ui.toast(errorText(err), 'error')
    }
  }
  async function asImport() {
    try {
      await HARService.Import()
      app.openScreen('screen:import', 'Import')
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }
  async function plan(writes: boolean) {
    const p = await HARService.Plan(writes)
    if (run) Object.assign(run, { writes, send: p.send, changing: p.writes })
  }
  async function askRun() {
    run = { base: run?.base ?? '', authorization: '', writes: false, send: 0, changing: 0 }
    await plan(false)
  }
  async function send() {
    if (!run || !run.base.trim() || !run.send) return
    const { base, authorization, writes } = run
    run = null
    running = true
    try {
      await HARService.Run(base, authorization, writes)
      await refresh()
      if (detail) await pick(detail.index)
    } catch (e) {
      ui.toast(errorText(e), 'error')
    } finally {
      running = false
    }
  }

  onMount(() => {
    HARService.State().then((v) => { if ((v as List).open) return show(v as List) })
  })
</script>

<ToolPage title="HAR viewer" sub={list.open ? list.summary : 'See what happened in a HAR file, and try it against your own host'} tone="var(--c-amber)">
  {#snippet actions()}
    {#if list.open}
      <Button onclick={() => ((picking = true), choose())}><Icon name="folder" size="sm" />Open another…</Button>
      <Button onclick={asImport}><Icon name="import" size="sm" />Import as requests</Button>
      {#if running}
        <Button variant="stop" onclick={() => HARService.Stop()}><Icon name="stop" size="sm" />Stop sending</Button>
      {:else}
        <Button variant="primary" onclick={askRun}><Icon name="play" size="sm" />Run against my host…</Button>
      {/if}
    {/if}
  {/snippet}

  {#if !list.open || picking}
    <div class="drop big" class:over role="group" aria-label="Open a HAR file" ondragover={(e) => (e.preventDefault(), (over = true))} ondragleave={() => (over = false)} ondrop={drop}>
      <Icon name="chart" size={28} />
      <div><b>Drop a HAR file here</b><small>Your browser's developer tools save one from the Network tab.</small></div>
      <Button variant="primary" onclick={choose}><Icon name="folder" size="sm" />Choose a file…</Button>
      <div class="row">
        <TextInput bind:value={path} mono placeholder="or type its path" label="Path of the HAR file" onenter={() => open(path)} style="width: 320px" />
        <Button disabled={!path.trim()} onclick={() => open(path)}>Open</Button>
        {#if list.open}<Button variant="ghost" onclick={() => (picking = false)}>Cancel</Button>{/if}
      </div>
    </div>
  {:else}
    <div class="row wrap">
      <Segmented items={FILTERS} value={filter} label="Which calls" onpick={(id) => ((filter = id), refresh())} />
      <span class="find" oninput={refresh}><SearchField bind:value={query} small placeholder="Find in URLs, headers, bodies" label="Find in URLs, headers, bodies" style="width: 240px" /></span>
      <span class="grow"></span>
      <span class="muted small">Authorization and cookies are masked</span>
    </div>
    {#if running}<p class="banner info" role="status">Sending the calls, one after another…</p>{:else if list.again}<p class="banner info" role="status">{list.again}</p>{/if}

    <div class="card flush calls" class:rerun={!!list.again}>
      {#each list.rows as r (r.index)}
        <button type="button" class="call" class:bad={r.failed} class:sel={detail?.index === r.index} aria-pressed={detail?.index === r.index} onclick={() => pick(r.index)}>
          <span><Verb verb={r.method} /></span>
          <span><Pill tone={statusColour(r.status)}>{r.status || '—'}</Pill></span>
          {#if list.again}<span>{#if r.again}<Pill tone={r.againSame ? 'var(--muted)' : 'var(--c-amber)'} title="What your host answered">{r.again}</Pill>{:else}<span class="muted small">not sent</span>{/if}</span>{/if}
          <span class="mono path" title={r.path}>{r.path}</span>
          <span class="lane" aria-hidden="true"><i style:left="{r.left}%" style:width="{r.width}%" class:red={r.error}></i></span>
          <span class="num">{r.duration}</span>
        </button>
      {:else}
        <p class="muted none">No call matches.</p>
      {/each}
    </div>

    {#if detail}
      <section class="card" style:--edge={detail.status >= 500 || !detail.status ? 'var(--fail)' : 'var(--accent)'} aria-label="The picked call">
        <div class="row">
          <Verb verb={detail.method} />
          <span class="mono path" title={detail.url}>{detail.path}</span>
          <Pill tone={statusColour(detail.status)} title={detail.statusText}>{detail.status || 'no answer'}</Pill>
          <span class="grow"></span>
          <Segmented items={SIDES} value={side} label="Which side of the call" onpick={(id) => (side = id)} />
        </div>
        {#if side === 'timing'}
          {#if detail.timing.length}
            <div class="wf">
              {#each detail.timing as p (p.name)}
                <div><span>{p.name}</span><div><i style:left="{p.left}%" style:width="{p.width}%" style:--c="var(--c-amber)"></i></div><em>{p.text}</em></div>
              {/each}
            </div>
          {:else}
            <p class="muted">The file does not say where the time went.</p>
          {/if}
        {:else}
          {@const headers = side === 'request' ? detail.requestHeaders : detail.responseHeaders}
          {@const body = side === 'request' ? detail.requestBody : detail.responseBody}
          {#if side === 'request'}<div class="mono addr" title={detail.url}>{detail.url}</div>{/if}
          {#if body}
            <div class="bodybox">
              <pre class="code mono">{body}</pre>
              <span class="copy"><CopyButton small variant="ghost" text={body} what="the body" /></span>
            </div>
          {:else}
            <p class="muted small">No body.</p>
          {/if}
          <details open={!body}>
            <summary>Headers ({headers.length})</summary>
            <dl class="mono">{#each headers as h, i (i)}<dt>{h.name}</dt><dd class:muted={h.masked}>{h.value}</dd>{/each}</dl>
          </details>
        {/if}
        {#if detail.note}<small>{detail.note}</small>{/if}
        {#if detail.again}<small>Your host answered: {detail.again}</small>{/if}
      </section>
    {/if}
  {/if}
</ToolPage>

{#if run}
  <Modal title="Send these calls to your host" onclose={() => (run = null)} onsubmit={(e) => (e.preventDefault(), send())} width={480}>
    <div class="form">
      <label>Address to send to
        <TextInput bind:value={run.base} mono placeholder="http://localhost:8080" label="Address to send to" />
      </label>
      <label>Authorization to send instead (optional)
        <TextInput bind:value={run.authorization} type="password" mono placeholder="Bearer …" label="Authorization to send instead" />
      </label>
      <p class="hint">The recorded credentials are masked and never sent. A page's scripts and pictures are left out.</p>
      {#if run.changing}
        <Checkbox checked={run.writes} onchange={plan}>Also the {run.changing} {run.changing === 1 ? 'call that changes' : 'calls that change'} data (POST, PUT, PATCH, DELETE)</Checkbox>
      {/if}
    </div>
    {#snippet actions()}
      <Button onclick={() => (run = null)}>Cancel</Button>
      <Button variant="primary" type="submit" disabled={!run!.base.trim() || !run!.send}>Send {run!.send} {run!.send === 1 ? 'call' : 'calls'}</Button>
    {/snippet}
  </Modal>
{/if}

<style>
  .drop.big { color: var(--muted); }
  .drop b { color: var(--text); display: block; }
  .call { display: grid; grid-template-columns: 64px 56px minmax(0, 1.2fr) minmax(0, 1fr) 54px; gap: var(--sp-3); align-items: center; width: 100%; padding: var(--sp-2) calc(var(--sp-3) + var(--sp-0-5)); background: none; border: 0; border-top: 1px solid var(--line); border-radius: 0; color: var(--text); font: inherit; text-align: left; cursor: pointer; }
  .call:first-child { border-top: 0; }
  .rerun .call { grid-template-columns: 64px 56px 72px minmax(0, 1.2fr) minmax(0, 1fr) 54px; }
  .call:hover { background: var(--tint-hover); }
  .call.bad { background: color-mix(in srgb, var(--fail) 10%, transparent); }
  .call.sel { box-shadow: inset 3px 0 0 var(--accent); background: var(--tint-sel); }
  .call.bad.sel { box-shadow: inset 3px 0 0 var(--fail); background: color-mix(in srgb, var(--fail) 16%, transparent); }
  .path { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
  .lane { position: relative; height: 30px; border-radius: var(--r-md); background: var(--chrome); }
  .lane i { position: absolute; top: 6px; height: 18px; border-radius: var(--r-sm); background: var(--c-blue); }
  .lane i.red { background: var(--c-red); }
  .num { text-align: right; }
  .none { padding: var(--sp-4); }
  .bodybox { position: relative; }
  .bodybox pre { max-height: 280px; overflow: auto; overflow-wrap: anywhere; }
  .copy { position: absolute; top: var(--sp-1); right: var(--sp-1); }
  dl { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: var(--sp-0-5) var(--sp-3); margin: var(--sp-2) 0 0; }
  dt { color: var(--muted); }
  dd { margin: 0; overflow-wrap: anywhere; }
  .form { display: flex; flex-direction: column; gap: var(--sp-3); }
  .form label { display: flex; flex-direction: column; gap: var(--sp-1); color: var(--muted); font-size: var(--fs-sm); }
  .hint { color: var(--muted); font-size: var(--fs-sm); margin: 0; }
</style>
