<script lang="ts">
  // The services a request starts its address with: a name for https://api.example.com, for a message broker, for a database.
  // A request that uses one holds the address as text, so its file works anywhere, and notes the name. Change the connection
  // here and the start of the address changes in every request that uses it; a request whose address was typed over is not
  // tied to it. A collection's own connections are kept in its flowi.yaml; the ones for every collection live in this
  // workspace's file.
  import { onMount } from 'svelte'
  import { live } from '$lib/app/live'
  import { debounced } from '$lib/app/debounce'
  import { ConnectionsService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import { connectionDraft, draftChanged, draftToRow, newRow, withRow, withoutRow, type ConnectionDraft } from '$lib/request/connections'
  import Button from '../ui/Button.svelte'
  import Dropdown from '../ui/Dropdown.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Icon from '../display/Icon.svelte'
  import Pill from '../display/Pill.svelte'
  import Tile from '../display/Tile.svelte'
  import ToolPage from '../display/ToolPage.svelte'
  import type { ConnectionScope, ConnectionsView, NamedConnection } from '$lib/app/types'

  // The mark and colour of each protocol, so a database is never mistaken for an API.
  const LOOKS: Record<string, { icon: string; tone: string }> = {
    http: { icon: 'globe', tone: 'var(--c-green)' },
    ws: { icon: 'globe', tone: 'var(--c-sky)' },
    grpc: { icon: 'bolt', tone: 'var(--c-purple)' },
    postgres: { icon: 'database', tone: 'var(--c-blue)' },
    mysql: { icon: 'database', tone: 'var(--c-amber)' },
    mongodb: { icon: 'database', tone: 'var(--c-green)' },
    sqlite: { icon: 'database', tone: 'var(--c-sky)' },
    redis: { icon: 'layers', tone: 'var(--fail)' },
    nats: { icon: 'bolt', tone: 'var(--c-teal)' },
    mqtt: { icon: 'bolt', tone: 'var(--c-pink)' },
    amqp: { icon: 'bolt', tone: 'var(--c-amber)' },
    kafka: { icon: 'bolt', tone: 'var(--c-purple)' },
  }
  const look = (kind: string) => LOOKS[kind] ?? { icon: 'globe', tone: 'var(--muted)' }
  const REACH: Record<string, { word: string; tone: string; icon?: string }> = {
    up: { word: 'reachable', tone: 'var(--c-green)', icon: 'check' },
    down: { word: 'no answer', tone: 'var(--fail)', icon: 'alert' },
    unknown: { word: 'not tried', tone: 'var(--muted)' },
  }

  let view = $state<ConnectionsView>({ scopes: [] })
  let arrived = $state(false)
  onMount(() => live<ConnectionsView>('connections', () => ConnectionsService.State(), (v) => ((view = v), (arrived = true))))

  // The new one: the address is pasted first; its protocol is read from it and a name suggested.
  let scope = $state('')
  let url = $state('')
  let typedName = $state<string | null>(null) // null until the name is typed: the suggestion stands
  let guess = $state({ kind: '', protocol: '', name: '' })
  const name = $derived(typedName ?? guess.name)
  const askGuess = debounced(async (address: string) => {
    const got = await ConnectionsService.Guess(address)
    if (address === url) guess = got
  }, 150)
  function typeAddress(address: string) {
    url = address
    if (address.trim()) askGuess(address)
    else guess = { kind: '', protocol: '', name: '' }
  }
  const into = $derived(view.scopes.some((s) => s.scope === scope) ? scope : (view.scopes[0]?.scope ?? ''))
  const scopeName = (s: ConnectionScope) => (s.scope === 'workspace' ? 'Every collection' : s.label)
  const scopeOptions = $derived(view.scopes.map((s) => ({ value: s.scope, label: scopeName(s) })))
  const target = $derived(view.scopes.find((s) => s.scope === into))

  const cards = $derived(view.scopes.flatMap((s) => s.connections.map((c) => ({ s, c }))))
  const manyPlaces = $derived(view.scopes.filter((s) => s.connections.length).length > 1)

  // Writes a scope's rows. A flowi.yaml with comments asks first: writing it again drops them.
  async function write(s: ConnectionScope, rows: NamedConnection[], done?: string): Promise<boolean> {
    const send = async (drop: boolean): Promise<boolean> => {
      try {
        const confirm = (await ConnectionsService.Save(s.scope, rows, drop))
        if (confirm) {
          ui.confirm('Rewrite files with comments?', 'A file this change writes has comments (flowi.yaml, or a request that uses the connection). Writing it drops them.', () => void send(true), 'Rewrite')
          return false
        }
        if (done) ui.toast(done)
        // The mock backend and a failed reload send no event, so the screen asks again.
        view = (await ConnectionsService.State())
        return true
      } catch (e) {
        ui.toast(String((e as Error)?.message ?? e).replace(/^Error: /, ''), 'error')
        return false
      }
    }
    return send(false)
  }

  async function add() {
    if (!target || !name.trim() || !url.trim()) return
    const row = newRow(name, url)
    if (target.connections.some((c) => c.name === row.name)) return void ui.toast(`There is already a connection called ${row.name} here.`, 'error')
    const s = target
    if (await write(s, [...s.connections, row], `Added ${row.name}`)) {
      typeAddress('')
      typedName = null
      const made = view.scopes.find((x) => x.scope === s.scope)?.connections.find((c) => c.name === row.name)
      if (made) open(s, made)
    }
  }

  // The one being edited, and what the form holds until Save.
  let opened = $state<{ scope: string; name: string } | null>(null)
  let draft = $state<ConnectionDraft>({ description: '', url: '', auth: '' })
  const current = $derived(opened ? view.scopes.find((s) => s.scope === opened!.scope)?.connections.find((c) => c.name === opened!.name) : undefined)
  const dirty = $derived(!!current && draftChanged(current, draft))

  function open(s: ConnectionScope, c: NamedConnection) {
    opened = { scope: s.scope, name: c.name }
    draft = connectionDraft(c)
  }

  // Closing the form, or opening another connection's, asks first when the form holds edits that are not saved.
  function edit(s: ConnectionScope, c: NamedConnection) {
    const same = opened?.scope === s.scope && opened.name === c.name
    const go = () => (same ? void (opened = null) : open(s, c))
    if (!current || !dirty) return go()
    const leaving = view.scopes.find((x) => x.scope === opened!.scope)
    ui.unsaved('Unsaved changes', `${current.name} has changes that are not saved.`, async () => (!!leaving && (await save(leaving, current)) && go()), go, { save: 'Save', discard: 'Discard' })
  }

  async function save(s: ConnectionScope, c: NamedConnection): Promise<boolean> {
    return write(s, withRow(s.connections, c.name, draftToRow(c, draft)), `Saved ${c.name}`)
  }

  async function saveAndClose(s: ConnectionScope, c: NamedConnection) {
    if (await save(s, c)) opened = null
  }

  function remove(s: ConnectionScope, c: NamedConnection) {
    const used = c.uses.length
      ? ` ${c.uses.length === 1 ? 'One request uses' : `${c.uses.length} requests use`} it (${c.uses.join(', ')}). Their addresses stay as they are; they are just no longer tied to it.`
      : ' No request uses it.'
    ui.confirm('Delete connection', `Delete the connection ${c.name}?${used}`, () => {
      if (opened?.scope === s.scope && opened.name === c.name) opened = null
      void write(s, withoutRow(s.connections, c.name), `Deleted ${c.name}`)
    })
  }

  // Whether each service answers, as of the last Check all. An address changed since is not marked.
  let reached = $state<Record<string, { url: string; state: string; detail: string }>>({})
  let checking = $state(false)
  const reachKey = (scope: string, name: string) => `${scope}/${name}`
  async function checkAll() {
    checking = true
    const urls = new Map(cards.map(({ s, c }) => [reachKey(s.scope, c.name), c.url]))
    try {
      const got = await ConnectionsService.Check()
      reached = Object.fromEntries(got.map((r) => [reachKey(r.scope, r.name), { url: urls.get(reachKey(r.scope, r.name)) ?? '', state: r.state, detail: r.detail }]))
    } catch (e) {
      ui.toast(String((e as Error)?.message ?? e).replace(/^Error: /, ''), 'error')
    } finally {
      checking = false
    }
  }

  const usesText = (c: NamedConnection) => (c.uses.length ? `${c.uses.length} ${c.uses.length === 1 ? 'request' : 'requests'}` : 'not used yet')
</script>

<ToolPage title="Connections" sub="Name a service once" tone="var(--c-purple)">
  {#snippet actions()}
    <Button variant="ghost" disabled={!cards.length || checking} aria-busy={checking} title="Opens a connection to each host and port and closes it. Nothing is sent; a proxy is not used." onclick={() => void checkAll()}><Icon name="undo" size="sm" />{checking ? 'Checking…' : 'Check all'}</Button>
  {/snippet}

  <form class="omni" onsubmit={(e) => { e.preventDefault(); void add() }}>
    <Icon name="plus" size="md" />
    <input class="address" aria-label="Address" value={url} placeholder="Paste an address: https://…  postgres://…  nats://…" oninput={(e) => typeAddress(e.currentTarget.value)} />
    {#if url.trim()}
      {#if guess.kind}<Pill tone={look(guess.kind).tone} icon={look(guess.kind).icon}>detects {guess.protocol}</Pill>{/if}
      <input class="name" aria-label="Name" value={name} placeholder="name" oninput={(e) => (typedName = e.currentTarget.value)} />
      {#if view.scopes.length > 1}<Dropdown title="Where" options={scopeOptions} value={into} onpick={(v) => (scope = v)} />{/if}
    {/if}
    <Button type="submit" variant="primary" disabled={!name.trim() || !url.trim() || !into}>Add</Button>
  </form>

  {#if arrived && !cards.length}
    <EmptyState icon="globe" title="No connections yet" hint="Paste the address your requests start with, above. A request then picks it while its address box is empty, and changing it here changes it in every one." compact />
  {/if}
  <div class="grid2">
    {#each cards as { s, c } (reachKey(s.scope, c.name))}
      {@const isOpen = opened?.scope === s.scope && opened.name === c.name}
      {@const got = reached[reachKey(s.scope, c.name)]}
      {@const reach = got && got.url === c.url ? got : undefined}
      <article class="card lift" class:wide={isOpen} style:--edge={look(c.kind).tone}>
        <div class="row between">
          <div class="row">
            <Tile icon={look(c.kind).icon} tone={look(c.kind).tone} size={40} />
            <div title={c.description || undefined}>
              <h3>{c.name}</h3>
              <small>{c.protocol}{manyPlaces ? ` · ${scopeName(s)}` : ''}</small>
            </div>
          </div>
          {#if reach}<Pill tone={REACH[reach.state].tone} icon={REACH[reach.state].icon} title={reach.detail}>{REACH[reach.state].word}</Pill>{/if}
        </div>
        {#if isOpen}
          <div class="grid2">
            <label>Address<input class="mono" value={draft.url} oninput={(e) => (draft.url = e.currentTarget.value)} /></label>
            <label>Description<input value={draft.description} oninput={(e) => (draft.description = e.currentTarget.value)} /></label>
          </div>
          <label>Signs in with (a request that has no authentication of its own)
            <Dropdown title="Authentication" options={[{ value: '', label: 'None' }, ...[...new Set([...s.auths, draft.auth].filter(Boolean))].map((a) => ({ value: a, label: a }))]} value={draft.auth} onpick={(v) => (draft.auth = v)} />
          </label>
          {#if c.uses.length}<p class="banner info">Changing the address rewrites the start of it in {c.uses.join(', ')}. An address typed over by hand is left alone.</p>{/if}
          <div class="row">
            <Button variant="primary" onclick={() => saveAndClose(s, c)}>Save</Button>
            {#if dirty}<span class="muted small" role="status">Unsaved changes</span>{/if}
            <span class="grow"></span>
            <Button variant="danger" onclick={() => remove(s, c)}><Icon name="trash" size="sm" />Delete…</Button>
          </div>
        {:else}
          <div class="addr mono" title={c.url}>{c.url}</div>
        {/if}
        <div class="used">
          <span class="bar"><i style:width="{Math.min(100, c.uses.length * 8)}%" style:background={look(c.kind).tone}></i></span>
          <span class="muted small" title={c.uses.join(', ')}>{usesText(c)}</span>
          <Button variant="ghost" aria-expanded={isOpen} onclick={() => edit(s, c)}>{isOpen ? 'Close' : 'Edit'}</Button>
        </div>
      </article>
    {/each}
  </div>
</ToolPage>

<style>
  .wide { grid-column: 1 / -1; }
  .omni .name { flex: 0 1 160px; }
</style>
