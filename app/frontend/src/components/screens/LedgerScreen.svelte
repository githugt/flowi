<script lang="ts">
  // What flows created and did not remove. A flow registers how to remove a thing with a Clean up step and removes it when the
  // run ends; what a run could not remove, or was told to keep, is listed here by run, and one press sends the removals
  // again, the last made first. Nothing here is stored apart from the runs: removing updates the run's own record.
  import { onMount } from 'svelte'
  import { LedgerService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import { cleanText, runSummary, stateWord, totalLeft } from '$lib/collection/ledger'
  import Button from '../ui/Button.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import type { LedgerRun, LedgerScope, LedgerView } from '$lib/app/types'

  let view = $state<LedgerView>({ scopes: [] })
  let loaded = $state(false)
  let busy = $state<string | null>(null) // the run being removed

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

  async function clean(s: LedgerScope, r: LedgerRun) {
    if (busy) return
    busy = r.run
    try {
      const got = cleanText(await LedgerService.Clean(s.scope, r.flow, r.run))
      ui.toast(got.text, got.ok ? 'info' : 'error')
    } catch (e) {
      ui.toast(String((e as Error)?.message ?? e).replace(/^Error: /, ''), 'error')
    } finally {
      busy = null
      await load()
    }
  }

  function confirmClean(s: LedgerScope, r: LedgerRun) {
    const names = r.entries.filter((e) => e.removable).map((e) => e.label).join(', ')
    ui.confirm('Remove what this run created', `Send the removals for ${names} in ${r.env || 'the default environment'}, the last made first? This changes data on the server.`, () => void clean(s, r), 'Remove')
  }

  const total = $derived(totalLeft(view.scopes))
</script>

<div class="page shell-page">
  <p class="note">
    A <strong>Clean up</strong> step in a flow names the request that removes what an earlier step created, and the run sends it when it ends. What is listed here was kept on purpose (<code>remove_when: never</code>), or its removal failed.
    Remove sends each removal again in the environment the run used. A saved run keeps no secrets and no headers, so an entry that had either cannot be sent now.
  </p>
  <div class="bar"><Button onclick={() => void load()} disabled={!!busy}>Refresh</Button></div>

  {#if loaded && !total && !view.scopes.some((s) => s.error)}
    <EmptyState icon="ledger" title="Nothing left behind" hint="Every run removed what it created, or none has a Clean up step yet." compact />
  {/if}
  {#each view.scopes as s (s.scope)}
    {#if s.runs.length || s.error}
      <h3 class="scope">{s.label}</h3>
      {#if s.error}<p class="warn" role="alert">{s.error}</p>{/if}
      {#each s.runs as r (r.run)}
        <div class="shell-card">
          <div class="shell-top">
            <strong>{r.flowName}</strong>
            <span class="muted">{r.at}{r.env ? ` in ${r.env}` : ''}</span>
            <span class="muted">{runSummary(r)}</span>
            <span class="shell-spacer"></span>
            <Button variant="danger" disabled={!r.removable || !!busy} aria-busy={busy === r.run} onclick={() => confirmClean(s, r)}>{busy === r.run ? 'Removing…' : 'Remove…'}</Button>
          </div>
          <ul class="entries">
            {#each r.entries as e, i (i)}
              <li>
                <span class="label">{e.label}</span>
                <span class="state" class:bad={e.state === 'failed'}>{stateWord(e.state)}</span>
                <code class="what">{e.request}{e.with ? ` (${e.with})` : ''}</code>
                {#if !e.removable}<span class="muted">holds a secret</span>{/if}
                {#if e.detail}<span class="detail">{e.detail}</span>{/if}
              </li>
            {/each}
          </ul>
        </div>
      {/each}
    {/if}
  {/each}
</div>

<style>
  .note, .muted { color: var(--muted); font-size: var(--fs-sm); margin: 0 0 var(--sp-1); }
  .bar { margin: var(--sp-2) 0; }
  .scope { margin: calc(var(--sp-4) + var(--sp-0-5)) 0 var(--sp-1); font-size: var(--fs-md); }
  .entries { list-style: none; margin: var(--sp-2) 0 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1-5); }
  .entries li { display: flex; flex-wrap: wrap; align-items: baseline; gap: var(--sp-2); font-size: var(--fs-sm); }
  .label { font-weight: var(--fw-strong); }
  .state { color: var(--muted); }
  .state.bad, .detail { color: var(--fail-text); }
  .what { font: var(--fs-sm) var(--mono); color: var(--muted); overflow-wrap: anywhere; }
  .warn { color: var(--warn-text); font-size: var(--fs-sm); margin: var(--sp-1) 0 0; }
  code { font: var(--fs-sm) var(--mono); }
</style>
