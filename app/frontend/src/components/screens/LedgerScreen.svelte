<script lang="ts">
  // What flows created and did not remove. A flow registers how to remove a thing with a Clean up step and removes it when the
  // run ends; what a run could not remove, or was told to keep, is listed here, and the ticked ones are sent again, the last
  // made first. Nothing here is stored apart from the runs: removing updates the run's own record.
  import { onMount } from 'svelte'
  import { SvelteMap } from 'svelte/reactivity'
  import { LedgerService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import { copy } from '$lib/ui/clip'
  import { cleanText, cleanSum, entryKind, KINDS, CLEAN_UP_STEP, type LedgerKind } from '$lib/collection/ledger'
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import Icon from '../display/Icon.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import Pill from '../display/Pill.svelte'
  import Explainer from '../display/Explainer.svelte'
  import Tile from '../display/Tile.svelte'
  import ToolPage from '../display/ToolPage.svelte'
  import type { LedgerEntry, LedgerRun, LedgerScope, LedgerView } from '$lib/app/types'

  // How things get here, said once in four steps.
  const STEPS = [
    { icon: 'plus', tone: 'var(--c-green)', title: 'A flow creates', text: 'an order, a user…' },
    { icon: 'undo', tone: 'var(--c-blue)', title: 'Clean up step', text: 'says how to remove it' },
    { icon: 'play', tone: 'var(--c-purple)', title: 'Run ends', text: 'removals are sent' },
    { icon: 'ledger', tone: 'var(--c-amber)', title: 'What is left', text: 'is listed here' },
  ]

  let view = $state<LedgerView>({ scopes: [] })
  let loaded = $state(false)
  let busy = $state(false)
  let filter = $state('all')
  // What the person ticked or unticked. Until then only a removal that failed starts ticked: what a run kept on purpose
  // is removed only when someone asks for it.
  const choice = new SvelteMap<string, boolean>()

  async function load() {
    try {
      view = await LedgerService.State()
    } catch (e) {
      ui.toast(String((e as Error)?.message ?? e).replace(/^Error: /, ''), 'error')
    }
    loaded = true
  }
  // Runs finish while the screen is open and send no event, so it reads again when it opens and after each removal.
  onMount(() => void load())

  type Row = { scope: LedgerScope; run: LedgerRun; entry: LedgerEntry; key: string; kind: LedgerKind }
  const all = $derived(
    view.scopes.flatMap((scope) => scope.runs.flatMap((run) => run.entries.map((entry): Row => ({ scope, run, entry, key: `${scope.scope}/${run.run}/${entry.index}`, kind: entryKind(entry) })))),
  )
  const count = (k: LedgerKind) => all.filter((r) => r.kind === k).length
  const filters = $derived([
    { id: 'all', label: `All ${all.length}` },
    { id: 'failed', label: `Failed ${count('failed')}` },
    { id: 'kept', label: `Kept ${count('kept')}` },
  ])
  const shown = $derived(filter === 'all' ? all : all.filter((r) => r.kind === filter))
  const isTicked = (r: Row) => r.entry.removable && (choice.get(r.key) ?? r.kind === 'failed')
  // Only what is on screen is removed, so a filter never hides something that is about to be sent.
  const picked = $derived(shown.filter(isTicked))
  const envs = (rows: Row[]) => [...new Set(rows.map((r) => r.run.env || 'the default environment'))].join(' and ')
  const manyScopes = $derived(view.scopes.filter((s) => s.runs.length).length > 1)

  async function clean(rows: Row[]) {
    if (busy) return
    busy = true
    const runs = new Map<string, Row[]>()
    for (const r of rows) runs.set(`${r.scope.scope}/${r.run.run}`, [...(runs.get(`${r.scope.scope}/${r.run.run}`) ?? []), r])
    try {
      const results = []
      for (const group of runs.values()) {
        const { scope, run } = group[0]
        results.push(await LedgerService.Clean(scope.scope, run.flow, run.run, group.map((r) => r.entry.index)))
      }
      const got = cleanText(cleanSum(results))
      ui.toast(got.text, got.ok ? 'info' : 'error')
    } catch (e) {
      ui.toast(String((e as Error)?.message ?? e).replace(/^Error: /, ''), 'error')
    } finally {
      busy = false
      await load()
    }
  }

  function confirmClean() {
    const rows = picked
    const names = rows.map((r) => r.entry.label).join(', ')
    const kept = rows.filter((r) => r.kind === 'kept').length
    const warn = kept ? ` ${kept} of them ${kept === 1 ? 'was' : 'were'} kept on purpose.` : ''
    ui.confirm('Remove test data', `Send the removals for ${names} in ${envs(rows)}, the last made first?${warn} This changes data on the server.`, () => void clean(rows), 'Remove')
  }

  const rowIcon = { failed: 'alert', kept: 'ledger', stuck: 'key' } as const
  const what = (e: LedgerEntry) => `${e.request}${e.with ? ` (${e.with})` : ''}`
  const line = (r: Row) => (r.kind === 'stuck' ? 'its removal needs a secret or a header, which a saved run does not keep' : r.entry.detail || what(r.entry))
</script>

<ToolPage title="Ledger" sub="Test data still left behind" tone="var(--c-blue)">
  {#snippet actions()}
    {#if all.length}<Segmented label="Show" items={filters} value={filter} onpick={(v) => (filter = v)} />{/if}
    <Button variant="ghost" onclick={() => void load()} disabled={busy}><Icon name="undo" size="sm" />Refresh</Button>
  {/snippet}

  {#if loaded}
    <Explainer name="ledger-how" title="How the ledger works" empty={!all.length}>
      <div class="steps">
        {#each STEPS as s (s.title)}
          <div><Tile icon={s.icon} tone={s.tone} size={32} /><b>{s.title}</b><small>{s.text}</small></div>
        {/each}
      </div>
    </Explainer>
  {/if}

  {#each view.scopes.filter((s) => s.error) as s (s.scope)}
    <p class="banner bad" role="alert">{s.label}: {s.error}</p>
  {/each}

  {#if shown.length}
    <div class="card flush">
      {#each shown as r (r.key)}
        <div class="line" class:hot={r.kind === 'failed'}>
          <Checkbox label={`Remove ${r.entry.label}`} disabled={!r.entry.removable} checked={isTicked(r)} onchange={(on) => choice.set(r.key, on)} />
          <Tile icon={rowIcon[r.kind]} tone={KINDS[r.kind].tone} size={32} />
          <span class="grow">
            <b>{r.entry.label}</b>
            <small class="mono" title={what(r.entry)}>{line(r)}</small>
          </span>
          <span class="muted" title={r.run.at}>{manyScopes ? `${r.scope.label} · ` : ''}{r.run.flowName} · {r.run.ago}</span>
          <Pill tone={KINDS[r.kind].tone}>{KINDS[r.kind].word}</Pill>
        </div>
      {/each}
    </div>
    <div class="floatbar">
      <span><b>{picked.length}</b> selected{#if picked.length}{' '}· sent to <b>{envs(picked)}</b>{/if}</span>
      <Button variant="stop" disabled={!picked.length || busy} aria-busy={busy} onclick={confirmClean}><Icon name="trash" size="sm" />{busy ? 'Removing…' : `Remove ${picked.length}`}</Button>
    </div>
  {:else if loaded && !view.scopes.some((s) => s.error)}
    <div class="card none">
      <Tile icon="check" tone="var(--c-green)" size={40} />
      <h3>{all.length ? 'Nothing under this filter' : 'Nothing left behind'}</h3>
      {#if !all.length}
        <p class="muted">Every run removed what it created, or no flow has a Clean up step yet.</p>
        <Button variant="ghost" onclick={() => void copy(CLEAN_UP_STEP, 'a Clean up step')}>Copy a Clean up step</Button>
      {/if}
    </div>
  {/if}
</ToolPage>

<style>
  .none { display: flex; flex-direction: column; align-items: center; gap: var(--sp-2); text-align: center; }
</style>
