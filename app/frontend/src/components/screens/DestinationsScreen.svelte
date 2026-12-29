<script lang="ts">
  // Where the report of a run goes: a Slack channel, an incident service, a webhook, a saved request. A destination is named
  // once here, in the collection's flowi.yaml, and a Report step of a flow names it. The address or key is a reference to a
  // secret ({{secret.slack_hook}}), so the file the collection is shared by holds no credential.
  import { onMount } from 'svelte'
  import { live } from '$lib/app/live'
  import { DestinationsService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import {
    destinationDraft, draftChanged, draftToRow, fieldsOf, newRow, testText, validName, withKind, withoutRow, withRow,
    type DestinationDraft,
  } from '$lib/collection/destinations'
  import Button from '../ui/Button.svelte'
  import Dropdown from '../ui/Dropdown.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Field from '../ui/Field.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import type { Destination, DestinationScope, DestinationsView } from '$lib/app/types'

  let view = $state<DestinationsView>({ scopes: [], kinds: [], severities: [] })
  onMount(() => live<DestinationsView>('destinations', () => DestinationsService.State(), (v) => (view = v)))

  const kindLabel = (kind: string) => view.kinds.find((k) => k.kind === kind)?.label ?? kind
  const kindOptions = $derived(view.kinds.map((k) => ({ value: k.kind, label: k.label })))

  // The new one: which collection, what kind, and what a Report step calls it.
  let scope = $state('')
  let kind = $state('slack')
  let name = $state('')
  const into = $derived(view.scopes.some((s) => s.scope === scope) ? scope : (view.scopes[0]?.scope ?? ''))
  const scopeOptions = $derived(view.scopes.map((s) => ({ value: s.scope, label: s.label })))
  const target = $derived(view.scopes.find((s) => s.scope === into))

  // Writes a collection's rows. A flowi.yaml with comments asks first: writing it again drops them.
  async function write(s: DestinationScope, rows: Destination[], done?: string): Promise<boolean> {
    const send = async (drop: boolean): Promise<boolean> => {
      try {
        const confirm = await DestinationsService.Save(s.scope, rows, drop)
        if (confirm) {
          ui.confirm('Rewrite files with comments?', 'flowi.yaml has comments. Writing it drops them.', () => void send(true), 'Rewrite')
          return false
        }
        if (done) ui.toast(done)
        // The mock backend and a failed reload send no event, so the screen asks again.
        view = await DestinationsService.State()
        return true
      } catch (e) {
        ui.toast(String((e as Error)?.message ?? e).replace(/^Error: /, ''), 'error')
        return false
      }
    }
    return send(false)
  }

  async function add() {
    if (!target || !validName(name)) return
    const row = newRow(name, kind)
    if (target.destinations.some((d) => d.name === row.name)) return void ui.toast(`There is already a destination called ${row.name} here.`, 'error')
    if (await write(target, [...target.destinations, row], `Added ${row.name}`)) {
      name = ''
      const made = view.scopes.find((s) => s.scope === target.scope)?.destinations.find((d) => d.name === row.name)
      if (made) open(target, made)
    }
  }

  // The one being edited, and what the form holds until Save.
  let opened = $state<{ scope: string; name: string } | null>(null)
  let draft = $state<DestinationDraft>(destinationDraft({ name: '', description: '', kind: 'slack', url: '', key: '', request: '', severity: '', uses: [], note: '' }))
  const current = $derived(opened ? view.scopes.find((s) => s.scope === opened!.scope)?.destinations.find((d) => d.name === opened!.name) : undefined)
  const dirty = $derived(!!current && draftChanged(current, draft, view.kinds))
  const fields = $derived(fieldsOf(view.kinds, draft.kind))
  const kindHint = $derived(view.kinds.find((k) => k.kind === draft.kind)?.hint ?? '')

  function open(s: DestinationScope, d: Destination) {
    opened = { scope: s.scope, name: d.name }
    draft = destinationDraft(d)
  }

  // Closing the form, or opening another destination's, asks first when the form holds edits that are not saved.
  function edit(s: DestinationScope, d: Destination) {
    const same = opened?.scope === s.scope && opened.name === d.name
    const go = () => (same ? void (opened = null) : open(s, d))
    if (!current || !dirty) return go()
    const leaving = view.scopes.find((x) => x.scope === opened!.scope)
    ui.unsaved('Unsaved changes', `${current.name} has changes that are not saved.`, async () => (!!leaving && (await save(leaving, current)) && go()), go, { save: 'Save', discard: 'Discard' })
  }

  async function save(s: DestinationScope, d: Destination): Promise<boolean> {
    return write(s, withRow(s.destinations, d.name, draftToRow(d, draft, view.kinds)), `Saved ${d.name}`)
  }

  async function saveAndClose(s: DestinationScope, d: Destination) {
    if (await save(s, d)) opened = null
  }

  function remove(s: DestinationScope, d: Destination) {
    const used = d.uses.length
      ? ` ${d.uses.length === 1 ? 'One flow reports' : `${d.uses.length} flows report`} to it (${d.uses.join(', ')}). Those steps fail until they name another destination.`
      : ' No flow reports to it.'
    ui.confirm('Delete destination', `Delete the destination ${d.name}?${used}`, () => {
      if (opened?.scope === s.scope && opened.name === d.name) opened = null
      void write(s, withoutRow(s.destinations, d.name), `Deleted ${d.name}`)
    })
  }

  // Test sends one sample message. It tests what is saved, so a form with edits asks to be saved first.
  let tests = $state<Record<string, { busy: boolean; sent: boolean; text: string }>>({})
  const testKey = (s: DestinationScope, d: Destination) => `${s.scope}/${d.name}`

  async function test(s: DestinationScope, d: Destination) {
    const key = testKey(s, d)
    if (tests[key]?.busy) return
    tests[key] = { busy: true, sent: false, text: 'Sending a test message…' }
    try {
      const got = await DestinationsService.Test(s.scope, d.name)
      tests[key] = { busy: false, sent: got.sent, text: testText(d.name, got) }
    } catch (e) {
      tests[key] = { busy: false, sent: false, text: String((e as Error)?.message ?? e).replace(/^Error: /, '') }
    }
  }

  const total = $derived(view.scopes.reduce((n, s) => n + s.destinations.length, 0))
  const requestOptions = (s: DestinationScope, current: string) => [
    { value: '', label: 'Pick a request' },
    ...[...new Set([...s.requests, current].filter(Boolean))].map((r) => ({ value: r, label: r })),
  ]
</script>

<div class="page shell-page">
  <p class="note">
    A destination is a place the report of a run goes: Slack, Teams, Discord, PagerDuty, Opsgenie, a webhook, or a saved request (a database row, an SNS or SQS message).
    Add a <strong>Report</strong> step to a flow and pick one. Keep the address or key in Secrets and write <code>{'{{secret.NAME}}'}</code> here, so the collection you share holds no credential.
  </p>

  <div class="new">
    <Dropdown title="Collection" options={scopeOptions} value={into} onpick={(v) => (scope = v)} />
    <Dropdown title="Kind" options={kindOptions} value={kind} onpick={(v) => (kind = v)} />
    <div class="grow"><Field label="Name"><TextInput placeholder="team-chat" value={name} ontext={(t) => (name = t)} onenter={add} /></Field></div>
    <Button variant="primary" disabled={!validName(name) || !into} onclick={add}>Add destination</Button>
  </div>

  {#if !total}
    <EmptyState icon="bell" title="No destinations yet" hint="Name a place a run's report can go, above." compact />
  {/if}
  {#each view.scopes as s (s.scope)}
    {#if s.destinations.length}
      <h3 class="scope">{s.label}</h3>
      {#each s.destinations as d (d.name)}
        {@const isOpen = opened?.scope === s.scope && opened.name === d.name}
        {@const result = tests[testKey(s, d)]}
        <div class="shell-card">
          <div class="shell-top">
            <strong>{d.name}</strong>
            <span class="kind">{kindLabel(d.kind)}</span>
            <span class="muted">{d.uses.length ? `Used by ${d.uses.length} ${d.uses.length === 1 ? 'step' : 'steps'}` : 'Not used yet'}</span>
            <span class="shell-spacer"></span>
            <Button disabled={result?.busy} aria-busy={result?.busy} onclick={() => test(s, d)}>Test</Button>
            <Button aria-expanded={isOpen} onclick={() => edit(s, d)}>{isOpen ? 'Close' : 'Edit'}</Button>
            <Button variant="danger" onclick={() => remove(s, d)}>Delete…</Button>
          </div>
          {#if d.description && !isOpen}<p class="muted">{d.description}</p>{/if}
          {#if d.note}<p class="warn" role="note">{d.note}</p>{/if}
          {#if result}<p class="result" class:ok={result.sent} class:bad={!result.busy && !result.sent} role="status">{result.text}</p>{/if}
          {#if isOpen}
            <div class="form">
              <div class="typebar">
                <span class="label">Kind</span>
                <Dropdown title="Kind" options={kindOptions} value={draft.kind} onpick={(v) => (draft = withKind(draft, v))} />
              </div>
              {#if kindHint}<p class="muted">{kindHint}</p>{/if}
              {#if fields.includes('key')}
                <Field label={draft.kind === 'pagerduty' ? 'Routing key' : 'API key'}>
                  <TextInput mono placeholder={'{{secret.pagerduty_key}}'} value={draft.key} ontext={(t) => (draft.key = t)} />
                </Field>
              {/if}
              {#if fields.includes('url')}
                <Field label={draft.kind === 'pagerduty' || draft.kind === 'opsgenie' ? 'Endpoint (leave empty for the service’s own)' : 'Address'}>
                  <TextInput mono placeholder={'{{secret.slack_hook}}'} value={draft.url} ontext={(t) => (draft.url = t)} />
                </Field>
              {/if}
              {#if fields.includes('request')}
                <div class="typebar">
                  <span class="label">Request to send</span>
                  <Dropdown title="Request" options={requestOptions(s, draft.request)} value={draft.request} onpick={(v) => (draft.request = v)} />
                </div>
              {/if}
              {#if fields.includes('severity')}
                <div class="typebar">
                  <span class="label">Severity of a failure</span>
                  <Dropdown title="Severity" options={[{ value: '', label: 'error (default)' }, ...view.severities.map((v) => ({ value: v, label: v }))]} value={draft.severity} onpick={(v) => (draft.severity = v)} />
                </div>
              {/if}
              <Field label="Description"><TextInput value={draft.description} ontext={(t) => (draft.description = t)} /></Field>
              {#if d.uses.length}<p class="muted">Used by {d.uses.join(', ')}.</p>{/if}
              <div class="actions"><Button variant="primary" onclick={() => saveAndClose(s, d)}>Save</Button>{#if dirty}<span class="muted" role="status">Unsaved changes. Test sends what is saved.</span>{/if}</div>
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
  .kind { color: var(--muted); font-size: var(--fs-sm); }
  .form { display: flex; flex-direction: column; gap: var(--sp-2); padding: var(--sp-2-5) 0 var(--sp-1); }
  .actions { display: flex; align-items: center; gap: var(--sp-2-5); }
  .typebar { display: flex; flex-direction: column; align-items: flex-start; gap: var(--sp-1); }
  .label { color: var(--muted); font-size: var(--fs-sm); }
  .warn { color: var(--warn-text); font-size: var(--fs-sm); margin: var(--sp-1) 0 0; }
  .result { font-size: var(--fs-sm); margin: var(--sp-1) 0 0; color: var(--muted); }
  .result.ok { color: var(--ok-text); }
  .result.bad { color: var(--fail-text); }
  code { font: var(--fs-sm) var(--mono); }
</style>
