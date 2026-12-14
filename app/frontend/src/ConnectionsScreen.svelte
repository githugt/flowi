<script lang="ts">
  // The services a request starts its address with: a name for https://api.example.com, for a message broker, for a database.
  // A request that uses one holds the address as text, so its file works anywhere, and notes the name. Change the connection
  // here and the start of the address changes in every request that uses it; a request whose address was typed over is not
  // tied to it. A collection's own connections are kept in its flowi.yaml; the ones for every collection live in this
  // workspace's file.
  import { onMount } from 'svelte'
  import { live } from './lib/live'
  import { reported } from './lib/reported'
  import { ConnectionsService } from '../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from './lib/ui.svelte'
  import { connectionDraft, draftChanged, draftToRow, newRow, withRow, withoutRow, type ConnectionDraft } from './lib/connections'
  import Button from './Button.svelte'
  import Dropdown from './Dropdown.svelte'
  import EmptyState from './EmptyState.svelte'
  import Field from './Field.svelte'
  import TextInput from './TextInput.svelte'
  import type { ConnectionScope, ConnectionsView, NamedConnection } from './lib/types'

  let view = $state<ConnectionsView>({ scopes: [] })
  onMount(() => live<ConnectionsView>('connections', () => ConnectionsService.State(), (v) => (view = v)))

  // The new one: where it goes, what requests call it, and the address it stands for.
  let scope = $state('')
  let name = $state('')
  let url = $state('')
  const into = $derived(view.scopes.some((s) => s.scope === scope) ? scope : (view.scopes[0]?.scope ?? ''))
  const scopeOptions = $derived(view.scopes.map((s) => ({ value: s.scope, label: s.scope === 'workspace' ? 'Every collection' : s.label })))
  const target = $derived(view.scopes.find((s) => s.scope === into))

  // Writes a scope's rows. A flowi.yaml with comments asks first: writing it again drops them.
  async function write(s: ConnectionScope, rows: NamedConnection[], done?: string): Promise<boolean> {
    const send = async (drop: boolean): Promise<boolean> => {
      try {
        const confirm = (await ConnectionsService.Save(s.scope, rows, drop)) as unknown as boolean
        if (confirm) {
          ui.confirm('Rewrite files with comments?', 'A file this change writes has comments (flowi.yaml, or a request that uses the connection). Writing it drops them.', () => void send(true), 'Rewrite')
          return false
        }
        if (done) ui.toast(done)
        // The mock backend and a failed reload send no event, so the screen asks again.
        view = (await ConnectionsService.State()) as unknown as ConnectionsView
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
    if (await write(target, [...target.connections, row], `Added ${row.name}`)) {
      name = ''
      url = ''
      const made = view.scopes.find((s) => s.scope === target.scope)?.connections.find((c) => c.name === row.name)
      if (made) open(target, made)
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

  const total = $derived(view.scopes.reduce((n, s) => n + s.connections.length, 0))
</script>

<div class="page shell-page">
  <p class="note">
    A connection gives a service a name. In a request, pick it while the address box is empty: its address is written into the request, and the request notes the name. The file keeps the address, so it works on a machine that has no such connection.
    Change the connection here and the start of the address changes in every request that uses it (<code>{'{{env.base_url}}'}</code> and the like are kept as written); a request whose address you typed over is left alone. The address cannot hold a secret: sign in with an authentication.
  </p>

  <div class="new">
    <Dropdown title="Where" options={scopeOptions} value={into} onpick={(v) => (scope = v)} />
    <div class="small"><Field label="Name"><TextInput placeholder="shop" value={name} ontext={(t) => (name = t)} onenter={add} /></Field></div>
    <div class="grow"><Field label="Address"><TextInput mono placeholder={'https://api.example.com, {{env.base_url}} or postgres://localhost:5432/db'} value={url} ontext={(t) => (url = t)} onenter={add} /></Field></div>
    <Button variant="primary" disabled={!name.trim() || !url.trim() || !into} onclick={add}>Add connection</Button>
  </div>

  {#if !total}
    <EmptyState icon="globe" title="No connections yet" hint="Name the address your requests start with, above." compact />
  {/if}
  {#each view.scopes as s (s.scope)}
    {#if s.connections.length}
      <h3 class="scope">{s.scope === 'workspace' ? 'Every collection' : s.label}</h3>
      {#each s.connections as c (c.name)}
        {@const isOpen = opened?.scope === s.scope && opened.name === c.name}
        <div class="shell-card">
          <div class="shell-top">
            <strong>{c.name}</strong>
            {#if !isOpen}<span class="addr">{c.url}</span>{/if}
            <span class="muted">{c.uses.length ? `Used by ${c.uses.length} ${c.uses.length === 1 ? 'request' : 'requests'}` : 'Not used yet'}</span>
            <span class="shell-spacer"></span>
            <Button aria-expanded={isOpen} onclick={() => edit(s, c)}>{isOpen ? 'Close' : 'Edit'}</Button>
            <Button variant="danger" onclick={() => remove(s, c)}>Delete…</Button>
          </div>
          {#if c.description && !isOpen}<p class="muted">{c.description}</p>{/if}
          {#if isOpen}
            <div class="form">
              <Field label="Address"><TextInput mono value={draft.url} ontext={(t) => (draft.url = t)} /></Field>
              <Field label="Description"><TextInput value={draft.description} ontext={(t) => (draft.description = t)} /></Field>
              <div class="typebar">
                <span class="label">Signs in with (a request that has no authentication of its own)</span>
                <Dropdown title="Authentication" options={[{ value: '', label: 'None' }, ...[...new Set([...s.auths, draft.auth].filter(Boolean))].map((a) => ({ value: a, label: a }))]} value={draft.auth} onpick={(v) => (draft.auth = v)} />
              </div>
              {#if c.uses.length}<p class="muted">Used by {c.uses.join(', ')}.</p>{/if}
              <div class="actions"><Button variant="primary" onclick={() => saveAndClose(s, c)}>Save</Button>{#if dirty}<span class="muted" role="status">Unsaved changes</span>{/if}</div>
            </div>
          {/if}
        </div>
      {/each}
    {/if}
  {/each}
</div>

<style>
  .note, .muted { color: var(--muted); font-size: var(--fs-sm); margin: 0 0 var(--sp-1); }
  .scope { margin: calc(var(--sp-4) + var(--sp-0-5)) 0 var(--sp-1); font-size: var(--fs-md); }
  .new { display: flex; align-items: flex-end; gap: var(--sp-2-5); margin: var(--sp-3) 0; }
  .grow { flex: 1; min-width: 0; }
  .small { width: 150px; flex: none; }
  .addr { font: var(--fs-sm) var(--mono); color: var(--muted); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
  .form { display: flex; flex-direction: column; gap: var(--sp-2); padding: var(--sp-2-5) 0 var(--sp-1); }
  .actions { display: flex; align-items: center; gap: var(--sp-2-5); }
  .typebar { display: flex; flex-direction: column; align-items: flex-start; gap: var(--sp-1); }
  .label { color: var(--muted); font-size: var(--fs-sm); }
  code { font: var(--fs-sm) var(--mono); }
</style>
