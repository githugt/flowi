<script lang="ts">
  // Where the report of a run goes: a Slack channel, an incident service, a webhook, a saved request. A destination is named
  // once here, in the collection's flowi.yaml, and a Report step of a flow names it. The address or key is a reference to a
  // secret ({{secret.slack_hook}}), so the file the collection is shared by holds no credential.
  import { onMount } from 'svelte'
  import { live } from '$lib/app/live'
  import { DestinationsService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import {
    destinationDraft, draftChanged, draftToRow, fieldsOf, headerLines, withField, newRow, testText, validName, withKind, withoutRow, withRow,
    type DestinationDraft,
  } from '$lib/collection/destinations'
  import Button from '../ui/Button.svelte'
  import Dropdown from '../ui/Dropdown.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Icon from '../display/Icon.svelte'
  import Pill from '../display/Pill.svelte'
  import Tile from '../display/Tile.svelte'
  import ToolPage from '../display/ToolPage.svelte'
  import SecretNote from '../ui/SecretNote.svelte'
  import { askSecret } from '$lib/secrets/ask.svelte'
  import type { Destination, DestinationScope, DestinationsView } from '$lib/app/types'

  // The mark and colour of each kind, so Slack and PagerDuty are told apart at a glance.
  const LOOKS: Record<string, { icon: string; tone: string }> = {
    slack: { icon: 'chat', tone: 'var(--c-purple)' },
    teams: { icon: 'chat', tone: 'var(--c-blue)' },
    discord: { icon: 'chat', tone: 'var(--accent)' },
    pagerduty: { icon: 'bolt', tone: 'var(--c-green)' },
    opsgenie: { icon: 'bell', tone: 'var(--c-teal)' },
    webhook: { icon: 'hooks', tone: 'var(--c-pink)' },
    request: { icon: 'send', tone: 'var(--c-amber)' },
  }
  const look = (kind: string) => LOOKS[kind] ?? { icon: 'bell', tone: 'var(--muted)' }
  let view = $state<DestinationsView>({ scopes: [], kinds: [], severities: [] })
  let arrived = $state(false)
  onMount(() => live<DestinationsView>('destinations', () => DestinationsService.State(), (v) => ((view = v), (arrived = true))))

  const kindName = (kind: string) => view.kinds.find((k) => k.kind === kind)?.short ?? kind

  // The collection being looked at: its destinations are listed, and a new one is added to it.
  let picked = $state('')
  const target = $derived(view.scopes.find((s) => s.scope === picked) ?? view.scopes[0])

  // The form: a new destination (editing is '') or the one called editing. It is open to begin with.
  let shown = $state(true)
  let more = $state(false)
  let editing = $state('')
  let name = $state('')
  let draft = $state<DestinationDraft>(destinationDraft(newRow('', 'slack')))
  const current = $derived(editing ? target?.destinations.find((d) => d.name === editing) : undefined)
  const fields = $derived(fieldsOf(view.kinds, draft.kind))
  const hint = $derived(view.kinds.find((k) => k.kind === draft.kind)?.hint ?? '')
  const dirty = $derived(current ? draftChanged(current, draft, view.kinds) : !!(name || draft.url || draft.headers || draft.key || draft.request || draft.description))
  const taken = $derived(!editing && !!target?.destinations.some((d) => d.name === name.trim()))
  const ready = $derived(!!target && (!!current || (validName(name) && !taken)))

  function blank(kind: string) {
    editing = ''
    name = ''
    draft = destinationDraft(newRow('', kind))
  }

  // Leaving a form that holds edits that are not saved asks first. A new one that was only named is let go.
  function leave(go: () => void) {
    if (!current || !dirty) return go()
    ui.unsaved('Unsaved changes', `${current.name} has changes that are not saved.`, async () => (await save(false)) && go(), go, { save: 'Save', discard: 'Discard' })
  }

  // A tile starts a new destination of its kind; while one is being typed it only changes its kind.
  function pickKind(kind: string) {
    if (shown && !editing) return void (draft = withKind(draft, kind))
    leave(() => {
      blank(kind)
      shown = true
    })
  }

  function edit(d: Destination) {
    leave(() => {
      editing = d.name
      name = d.name
      more = !!d.description
      draft = destinationDraft(d)
      shown = true
    })
  }

  function pickScope(scope: string) {
    leave(() => {
      picked = scope
      blank(draft.kind)
    })
  }

  function cancel() {
    blank(draft.kind)
    shown = false
  }

  // Writes a collection's rows. A flowi.yaml with comments asks first: writing it again drops them.
  async function write(s: DestinationScope, rows: Destination[], done: string, then?: () => void): Promise<boolean> {
    const send = async (drop: boolean): Promise<boolean> => {
      try {
        const confirm = await DestinationsService.Save(s.scope, rows, drop)
        if (confirm) {
          ui.confirm('Rewrite files with comments?', 'flowi.yaml has comments. Writing it drops them.', () => void send(true), 'Rewrite')
          return false
        }
        ui.toast(done)
        // The mock backend and a failed reload send no event, so the screen asks again.
        view = await DestinationsService.State()
        then?.()
        return true
      } catch (e) {
        ui.toast(String((e as Error)?.message ?? e).replace(/^Error: /, ''), 'error')
        return false
      }
    }
    return send(false)
  }

  // A credential typed in plain is asked about before it is written: kept as a secret unless the person says
  // otherwise. False when a question was closed without an answer, and then nothing is saved.
  async function settleSecrets(scope: string, row: Destination): Promise<boolean> {
    for (const p of (await DestinationsService.PlainSecrets(scope, draftToRow(row, draft, view.kinds))) ?? []) {
      const choice = await askSecret({ use: p.use, prefix: p.prefix, name: p.suggested, value: p.literal, plainIn: 'flowi.yaml' })
      if (!choice) return false
      if (choice.kind === 'secret') draft = withField(draft, p.id, choice.reference)
      else if (choice.value !== p.literal) draft = withField(draft, p.id, p.prefix + choice.value)
    }
    return true
  }

  async function save(andTest: boolean): Promise<boolean> {
    const s = target
    if (!s || !ready) return false
    const row = current ?? newRow(name, draft.kind)
    if (!(await settleSecrets(s.scope, row))) return false
    const next = draftToRow(row, draft, view.kinds)
    const rows = current ? withRow(s.destinations, row.name, next) : [...s.destinations, next]
    return write(s, rows, `${current ? 'Saved' : 'Added'} ${row.name}`, () => {
      cancel()
      if (andTest) void test(s, row.name)
    })
  }

  function remove() {
    const s = target
    const d = current
    if (!s || !d) return
    const used = d.uses.length
      ? ` ${d.uses.length === 1 ? 'One step reports' : `${d.uses.length} steps report`} to it (${d.uses.join(', ')}). Those steps fail until they name another destination.`
      : ' No flow reports to it.'
    ui.confirm('Delete destination', `Delete the destination ${d.name}?${used}`, () => void write(s, withoutRow(s.destinations, d.name), `Deleted ${d.name}`, cancel))
  }

  // Test sends one sample message. It tests what is saved, so it is not offered for a form with edits.
  let tests = $state<Record<string, { busy: boolean; sent: boolean; text: string }>>({})
  const testKey = (s: DestinationScope, n: string) => `${s.scope}/${n}`

  async function test(s: DestinationScope, n: string) {
    const key = testKey(s, n)
    if (tests[key]?.busy) return
    tests[key] = { busy: true, sent: false, text: 'Sending a test message…' }
    try {
      const got = await DestinationsService.Test(s.scope, n)
      tests[key] = { busy: false, sent: got.sent, text: testText(n, got) }
    } catch (e) {
      tests[key] = { busy: false, sent: false, text: String((e as Error)?.message ?? e).replace(/^Error: /, '') }
    }
  }

  const flowsText = (d: Destination) => (d.flows ? `${d.flows} ${d.flows === 1 ? 'flow reports' : 'flows report'} here` : 'Not used yet')
  const requestOptions = (s: DestinationScope, value: string) => [
    { value: '', label: 'Pick a request' },
    ...[...new Set([...s.requests, value].filter(Boolean))].map((r) => ({ value: r, label: r })),
  ]
</script>

<ToolPage title="Destinations" sub="Where should a run report go?" tone="var(--c-purple)">
  {#snippet actions()}
    {#if view.scopes.length > 1}
      <Dropdown title="Collection" options={view.scopes.map((s) => ({ value: s.scope, label: s.label }))} value={target?.scope ?? ''} onpick={pickScope} />
    {/if}
  {/snippet}

  <div class="kinds" role="group" aria-label="Kind of destination">
    {#each view.kinds as k (k.kind)}
      <button type="button" class="kind" class:sel={shown && draft.kind === k.kind} style:--c={look(k.kind).tone} aria-pressed={shown && draft.kind === k.kind} title={k.hint} onclick={() => pickKind(k.kind)}>
        <Tile icon={look(k.kind).icon} tone={look(k.kind).tone} size={40} />
        <span>{k.short}</span>
      </button>
    {/each}
  </div>

  {#if shown && target}
    <form class="card" style:--edge={look(draft.kind).tone} onsubmit={(e) => { e.preventDefault(); void save(true) }}>
      <div class="row between">
        <h3>{current ? `Edit ${current.name}` : `New ${kindName(draft.kind)} destination`}</h3>
        <Pill tone={current && !dirty ? 'var(--muted)' : 'var(--c-amber)'}>{!current ? 'not saved yet' : dirty ? 'unsaved changes' : 'saved'}</Pill>
      </div>
      <div class="grid2">
        <label>Name<input value={name} placeholder="team-chat" disabled={!!current} title={current ? 'A destination keeps its name: flows call it by it' : undefined} oninput={(e) => (name = e.currentTarget.value)} /></label>
        {#if fields.includes('request')}
          <label>Request to send<Dropdown title="Request" options={requestOptions(target, draft.request)} value={draft.request} onpick={(v) => (draft.request = v)} /></label>
        {:else}
          {@const usesKey = fields.includes('key')}
          <label>{usesKey ? (draft.kind === 'pagerduty' ? 'Routing key' : 'API key') : 'Webhook address'}
            <span class="input">
              <input class="bare mono" value={usesKey ? draft.key : draft.url} placeholder={usesKey ? '{{secret.pagerduty_key}}' : '{{secret.slack_hook}}'} title={hint}
                oninput={(e) => (usesKey ? (draft.key = e.currentTarget.value) : (draft.url = e.currentTarget.value))} />
            </span>
          </label>
        {/if}
      </div>
      {#if !fields.includes('request')}
        {@const id = fields.includes('key') ? 'key' : 'url'}
        <SecretNote value={id === 'key' ? draft.key : draft.url} field={id === 'key' ? 'key' : 'hook'} context={name} plainIn="flowi.yaml" onchange={(v) => (draft = withField(draft, id, v))} />
      {/if}
      {#if fields.includes('headers')}
        <label>Headers (optional, one Name: value per line)<textarea class="mono" rows="2" spellcheck="false" value={draft.headers} placeholder={'Authorization: Bearer {{secret.hook_token}}'} title={'Sent with the post. A token or key is asked about when you save.'} oninput={(e) => (draft.headers = e.currentTarget.value)}></textarea></label>
        {#each headerLines(draft.headers) as h (h.name)}
          <div class="header"><span class="mono">{h.name}</span><SecretNote value={h.value} field={h.name} named context={name} use="Header {h.name}" plainIn="flowi.yaml" onchange={(v) => (draft = withField(draft, `header:${h.name}`, v))} /></div>
        {/each}
      {/if}
      {#if current?.note}<p class="banner bad" role="note">{current.note}</p>{/if}
      {#if taken}<p class="banner bad" role="alert">There is already a destination called {name.trim()} here.</p>{/if}
      {#if !current && name && !validName(name)}<p class="banner bad" role="alert">A name is letters, digits, - and _.</p>{/if}
      {#if more}
        <div class="grid2">
          <label>Description<input value={draft.description} oninput={(e) => (draft.description = e.currentTarget.value)} /></label>
          {#if fields.includes('severity')}
            <label>Severity of a failure<Dropdown title="Severity" options={[{ value: '', label: 'error (default)' }, ...view.severities.map((v) => ({ value: v, label: v }))]} value={draft.severity} onpick={(v) => (draft.severity = v)} /></label>
            <label>Endpoint (leave empty for the service’s own)<input class="mono" value={draft.url} oninput={(e) => (draft.url = e.currentTarget.value)} /></label>
          {/if}
        </div>
      {/if}
      {#if current?.uses.length}<p class="muted small">Used by {current.uses.join(', ')}.</p>{/if}
      <div class="row end">
        <span class="grow row">
          {#if current}<Button type="button" variant="danger" onclick={remove}><Icon name="trash" size="sm" />Delete…</Button>{/if}
          <Button type="button" variant="link" aria-expanded={more} onclick={() => (more = !more)}>{more ? 'Fewer options' : 'More options'}</Button>
        </span>
        <Button type="button" variant="ghost" onclick={cancel}>Cancel</Button>
        <Button type="button" variant="ghost" disabled={!ready} title="Save without sending anything" onclick={() => void save(false)}>Save</Button>
        <Button type="submit" variant="primary" disabled={!ready}><Icon name="send" size="sm" />Save and send a test</Button>
      </div>
    </form>
  {/if}

  <h4>Yours</h4>
  {#if target?.destinations.length}
    <div class="grid3">
      {#each target.destinations as d (d.name)}
        {@const now = tests[testKey(target, d.name)]}
        <article class="card lift" style:--edge={look(d.kind).tone}>
          <div class="row between">
            <Tile icon={d.kind === 'request' ? 'database' : look(d.kind).icon} tone={look(d.kind).tone} size={40} />
            {#if d.lastTest}<Pill tone={d.lastTest.sent ? 'var(--c-green)' : 'var(--fail)'} icon={d.lastTest.sent ? 'check' : 'alert'} title={d.lastTest.problem || undefined}>{d.lastTest.sent ? 'test ok' : 'test failed'}</Pill>
            {:else}<Pill>never tested</Pill>{/if}
          </div>
          <h3>{d.name}</h3>
          <small>{kindName(d.kind)}{d.description ? ` · ${d.description}` : ''}</small>
          {#if d.note}<p class="banner bad" role="note">{d.note}</p>{/if}
          {#if now}<p class="banner" class:ok={now.sent} class:bad={!now.busy && !now.sent} role="status">{now.text}</p>{/if}
          <div class="row between foot">
            <span class="muted small" title={d.uses.join(', ')}>{flowsText(d)}</span>
            <span class="row">
              <Button variant="ghost" disabled={now?.busy} aria-busy={now?.busy} onclick={() => test(target, d.name)}><Icon name="send" size="sm" />Test</Button>
              <Button variant="ghost" onclick={() => edit(d)}>Edit</Button>
            </span>
          </div>
        </article>
      {/each}
    </div>
  {:else if arrived}
    <EmptyState icon="bell" title="No destinations yet" hint="Pick a service above, name it and save. Then add a Report step to a flow and choose it." compact />
  {/if}
</ToolPage>

<style>
  .header { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); font-size: var(--fs-sm); }
  .input { display: flex; align-items: center; gap: var(--sp-2); }
  .input .bare { flex: 1; border: 0; background: none; padding: 0; height: auto; box-shadow: none; }
</style>
