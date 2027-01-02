<script module lang="ts">
  // What was picked and what was found, kept while the app runs.
  interface Cell { check: string; verdict: string; why: string; title: string; sent: string; got: string; canKeep: boolean }
  interface Row { problem: string; cells: Cell[] }
  const kept = {
    collection: '', env: '', other: '',
    off: {} as Record<string, boolean>,
    ticked: {} as Record<string, boolean>,
    rows: {} as Record<string, Row>,
    ran: '', // what the rows were found with
  }
</script>

<script lang="ts">
  // Try the usual mistakes of an API against saved requests: a row per request, a column per check, and for what is
  // open, the request that was sent and what came back. Go sends and judges.
  import { onMount, onDestroy } from 'svelte'
  import { SecurityService, WebhookService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import ToolPage from '../display/ToolPage.svelte'
  import Pill from '../display/Pill.svelte'
  import Icon from '../display/Icon.svelte'
  import Verb from '../display/Verb.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Button from '../ui/Button.svelte'
  import CopyButton from '../ui/CopyButton.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import Select from '../ui/Select.svelte'
  import Dropdown from '../ui/Dropdown.svelte'
  import { app } from '$lib/app/app.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { errorText } from '$lib/app/errors'

  interface Check { id: string; label: string; column: string; calls: number }
  interface Request { id: string; method: string; path: string; address: string; writes: boolean }
  interface Collection { id: string; name: string; envs: string[]; protected: string[]; requests: Request[] }

  let checks = $state<Check[]>([])
  let collections = $state<Collection[] | null>(null)
  let collectionId = $state(kept.collection)
  let env = $state(kept.env)
  let other = $state(kept.other)
  let off = $state<Record<string, boolean>>(kept.off)
  let ticked = $state<Record<string, boolean>>(kept.ticked)
  let rows = $state<Record<string, Row>>(kept.rows)
  let ran = $state(kept.ran)
  let secrets = $state<string[]>([])
  let choosing = $state(false)
  let running = $state('') // the request being checked
  let stopped = false
  let failed = $state('')
  let open = $state<{ request: string; check: string } | null>(null)
  let report = $state('')

  const collection = $derived(collections?.find((c) => c.id === collectionId) ?? null)
  const wanted = $derived(checks.filter((c) => !off[c.id]))
  const picked = $derived((collection?.requests ?? []).filter((r) => ticked[r.id] ?? !r.writes))
  // Requests that call the same path with the same method look alike, so those say their names too.
  const twins = $derived.by(() => {
    const all = picked.map((r) => `${r.method} ${r.address}`)
    return new Set(all.filter((x, i) => all.indexOf(x) !== i))
  })
  const leftOut = $derived((collection?.requests.length ?? 0) - picked.length)
  const calls = $derived(picked.length * (1 + wanted.reduce((n, c) => n + c.calls, 0)))
  const twice = $derived(wanted.some((c) => c.calls > 1))
  const asked = $derived(wanted.some((c) => c.id === 'other'))
  const blocked = $derived(!!collection && !collection.envs.length && collection.protected.length > 0)
  const columns = $derived(checks.filter((c) => wanted.includes(c)))
  const shown = $derived.by(() => {
    if (!open) return null
    const request = collection?.requests.find((r) => r.id === open?.request)
    const cell = rows[open.request]?.cells.find((c) => c.check === open?.check)
    return request && cell?.title ? { request, cell } : null
  })

  $effect(() => {
    Object.assign(kept, { collection: collectionId, env, other, off: $state.snapshot(off), ticked: $state.snapshot(ticked), rows: $state.snapshot(rows), ran })
  })

  $effect(() => {
    const e = env
    secrets = []
    if (e) void WebhookService.Secrets(e).then((names) => e === env && (secrets = names ?? []), () => {})
  })

  $effect(() => {
    const s = shown
    report = ''
    if (s) void SecurityService.Report(s.request.id, s.cell.check, `${s.request.method} ${s.request.address}`, s.cell.why).then((text) => shown === s && (report = text), () => {})
  })

  function envFor(c: Collection, before: string) {
    return [before, app.tree?.selected ?? ''].find((e) => e && c.envs.includes(e)) ?? c.envs[0] ?? ''
  }

  function choose(id: string) {
    const c = collections?.find((x) => x.id === id)
    if (!c) return
    if (id !== collectionId) {
      rows = {}
      open = null
    }
    collectionId = id
    env = envFor(c, env)
  }

  function switchEnv(name: string) {
    env = name
    rows = {}
    open = null
  }

  // Requests that change data are asked about before any is sent.
  function start() {
    const n = picked.filter((r) => r.writes).length
    if (!n) return void run()
    ui.confirm(
      'Check requests that change data?',
      `${n === 1 ? 'One request' : `${n} requests`} will be sent to ${env || 'the server'} several times, some with another identity. Each time it may change data there.`,
      () => void run(),
      'Send them',
      true,
    )
  }

  async function run() {
    const c = collection
    if (!c || running) return
    stopped = false
    failed = ''
    rows = {}
    open = null
    ran = env
    const ask = { collection: c.id, env, checks: wanted.map((x) => x.id), other, writes: picked.some((r) => r.writes) }
    for (const r of picked) {
      if (stopped) break
      running = r.id
      try {
        const row = (await SecurityService.Check(ask, r.id)) as unknown as Row
        if (collectionId !== c.id || env !== ask.env) break
        rows = { ...rows, [r.id]: row }
        const bad = row.cells.find((x) => x.verdict === 'open' && x.title)
        if (bad && !open) open = { request: r.id, check: bad.check }
      } catch (e) {
        // The same would happen to the rest: say it once and stop.
        failed = errorText(e)
        break
      }
    }
    running = ''
  }

  async function keep() {
    if (!shown) return
    try {
      await SecurityService.Keep(shown.request.id, shown.cell.check)
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }

  onMount(() => {
    void (async () => {
      checks = ((await SecurityService.Checks()) ?? []) as unknown as Check[]
      collections = ((await SecurityService.Collections()) ?? []) as unknown as Collection[]
      const c = collections.find((x) => x.id === collectionId) ?? collections.find((x) => x.name === app.activeCollectionLabel) ?? collections[0]
      if (c) choose(c.id)
    })()
  })

  onDestroy(() => (stopped = true))
</script>

<ToolPage title="Security check" sub="Only against APIs you may test" tone="var(--c-red)">
  {#snippet actions()}
    {#if collection && collections}
      {#if collections.length > 1}
        <Select label="Collection" value={collectionId} disabled={!!running} onchange={(e) => choose(e.currentTarget.value)}>
          {#each collections as c (c.id)}<option value={c.id}>{c.name}</option>{/each}
        </Select>
      {/if}
      {#if collection.envs.length}
        <Segmented label="Environment" items={collection.envs.map((e) => ({ id: e, label: e }))} value={env} onpick={switchEnv} />
      {/if}
      {#if running}
        <Button variant="danger" onclick={() => (stopped = true)}><Icon name="stop" size="sm" /> Stop</Button>
      {:else}
        <Button variant="primary" disabled={!picked.length || !wanted.length || blocked} onclick={start}>
          <Icon name="play" size="sm" /> Run {twice ? 'up to ' : ''}{calls} {calls === 1 ? 'call' : 'calls'}
        </Button>
      {/if}
    {/if}
  {/snippet}

  {#if collections && !collections.length}
    <EmptyState icon="shield" title="Nothing to check yet" hint="Open a collection that has HTTP requests." />
  {:else if collection}
    <div class="row wrap" role="group" aria-label="Checks">
      {#each checks as c (c.id)}
        <span class="pick"><Checkbox checked={!off[c.id]} disabled={!!running} onchange={(on) => (off = { ...off, [c.id]: !on })}>{c.label}</Checkbox></span>
      {/each}
    </div>
    {#if asked}
      <div class="row wrap">
        <span class="muted small">The other user's token is in</span>
        {#if secrets.length}
          <Dropdown title="Other user's token" label="Choose a secret…" options={secrets.map((s) => ({ value: s, label: s }))} value={other} onpick={(v) => (other = v)} />
        {:else}
          <span class="muted small">no secret of {env || 'this environment'} yet.</span>
          <Button variant="link" onclick={() => app.openScreen('screen:secrets', 'Secrets')}>Add one</Button>
        {/if}
      </div>
    {/if}
    {#if blocked}
      <div class="banner warn" role="status"><Icon name="lock" size="sm" />Every environment of this collection is protected, and a check does not run there.</div>
    {/if}
    <div class="banner info">
      <Icon name="alert" size="sm" />
      <span class="grow">
        Calls that change data (POST, PUT, DELETE) are left out unless you tick them.
        {leftOut} of {collection.requests.length} {collection.requests.length === 1 ? 'request' : 'requests'} {leftOut === 1 ? 'is' : 'are'} left out.
        {#if collection.protected.length}{collection.protected.join(', ')} {collection.protected.length === 1 ? 'is' : 'are'} protected and not offered.{/if}
      </span>
      <Button small pressed={choosing} onclick={() => (choosing = !choosing)}>Choose requests</Button>
    </div>
    {#if choosing}
      <div class="card list scroller">
        {#each collection.requests as r (r.id)}
          <Checkbox checked={ticked[r.id] ?? !r.writes} disabled={!!running} onchange={(on) => (ticked = { ...ticked, [r.id]: on })}>
            <span class="row"><Verb verb={r.method} /><span class="mono">{r.address}</span><span class="muted small">{r.path}</span></span>
          </Checkbox>
        {/each}
      </div>
    {/if}
    {#if failed}<div class="banner bad" role="alert"><Icon name="alert" size="sm" />{failed}</div>{/if}

    {#if picked.length && wanted.length}
      <div class="card flush wide">
        <table class="matrix" aria-label="What each check found">
          <thead>
            <tr><th scope="col">Request</th>{#each columns as c (c.id)}<th scope="col">{c.column}</th>{/each}</tr>
          </thead>
          <tbody>
            {#each picked as r (r.id)}
              {@const row = rows[r.id]}
              <tr>
                <td><span class="row" title={r.path}><Verb verb={r.method} /><span class="mono">{r.address}</span>{#if twins.has(`${r.method} ${r.address}`)}<span class="muted small">{r.path}</span>{/if}</span></td>
                {#if row?.problem}
                  <td colspan={columns.length} class="muted">{row.problem}</td>
                {:else}
                  {#each columns as c (c.id)}
                    {@const cell = row?.cells.find((x) => x.check === c.id)}
                    <td>
                      {#if !cell}
                        <span class="muted">{running === r.id ? '…' : '–'}</span>
                      {:else if cell.title}
                        <button type="button" class="cell" class:no={cell.verdict === 'open'} class:weak={cell.verdict === 'weak'} title={cell.why} aria-label={`${cell.verdict}: ${r.address}, ${c.column}`} aria-pressed={open?.request === r.id && open?.check === c.id} onclick={() => (open = { request: r.id, check: c.id })}>{cell.verdict}</button>
                      {:else if cell.verdict === 'held'}
                        <span class="held" title={cell.why}>held</span>
                      {:else}
                        <span class="muted small" title={cell.why}>{cell.verdict}</span>
                      {/if}
                    </td>
                  {/each}
                {/if}
              </tr>
            {/each}
          </tbody>
        </table>
      </div>
    {/if}

    {#if shown}
      <div class="card" style:--edge={shown.cell.verdict === 'open' ? 'var(--c-red)' : 'var(--c-amber)'}>
        <div class="row wrap">
          <Pill tone={shown.cell.verdict === 'open' ? 'var(--c-red)' : 'var(--c-amber)'}>{shown.cell.verdict}</Pill>
          <b>{shown.request.method} {shown.request.address}: {shown.cell.title}</b>
        </div>
        <p class="muted small">{shown.cell.why}{ran ? ` Checked against ${ran}.` : ''}</p>
        <div class="split s2">
          <pre class="code mono" aria-label="Sent">{shown.cell.sent}</pre>
          <pre class="code mono" aria-label="Received">{shown.cell.got}</pre>
        </div>
        <div class="row wrap">
          <CopyButton text={report} what="the finding" label="Copy for a bug report" />
          {#if shown.cell.canKeep}<Button onclick={keep}><Icon name="plus" size="sm" /> Keep as a test</Button>{/if}
        </div>
      </div>
    {/if}
  {/if}
</ToolPage>

<style>
  .pick { display: inline-flex; padding: var(--sp-1) var(--sp-3); border: 1px solid var(--line); border-radius: var(--r-pill); }
  .list { max-height: 40vh; overflow: auto; }
  .card.wide { overflow-x: auto; }
  table { width: 100%; border-collapse: collapse; }
  .held { display: inline-flex; align-items: center; justify-content: center; min-width: 86px; height: 28px; border-radius: var(--r-md); background: color-mix(in srgb, var(--c-green) 18%, transparent); font-size: var(--fs-sm); }
  :global(:root .tk button.cell.weak) { background: color-mix(in srgb, var(--c-amber) 22%, transparent); }
  button.cell[aria-pressed='true'] { outline: 2px solid var(--accent); outline-offset: 2px; }
  pre.code { overflow: auto; max-height: 40vh; overflow-wrap: anywhere; }
</style>
