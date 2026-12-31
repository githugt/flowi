<script lang="ts">
  import Status from '../display/Status.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Skeleton from '../display/Skeleton.svelte'
  import Icon from '../display/Icon.svelte'
  import Pill from '../display/Pill.svelte'
  import Tile from '../display/Tile.svelte'
  import ToolPage from '../display/ToolPage.svelte'
  import { reported } from '$lib/app/reported'
  import TextInput from '../ui/TextInput.svelte'
  import HiddenChars from '../ui/HiddenChars.svelte'
  import Button from '../ui/Button.svelte'
  import Dropdown from '../ui/Dropdown.svelte'
  import { onMount, onDestroy } from 'svelte'
  import { errorText } from '$lib/app/errors'
  import { live } from '$lib/app/live'
  import { ui } from '$lib/app/ui.svelte'
  import { Clipboard } from '@wailsio/runtime'
  import { helpUrl } from '$lib/app/helplinks'
  import { LOADING, READY, failed, mayShowEmpty, type LoadState } from '$lib/app/loadstate'
  import { copyAndClear } from '$lib/ui/clipclear'
  import { revealsNote } from '$lib/settings/revealsnote'
  import { PassphraseService, SecretsService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { SecretsView } from '$lib/app/types'
  import { app } from '$lib/app/app.svelte'
  import { usedByText } from '$lib/settings/secretlist'
  import { vaultChip } from '$lib/settings/vaultchip'
  import { envSwatch } from '$lib/env/envcolours'

  let view = $state<SecretsView>({ vault: { exists: false, unlocked: false, prompts: false, autoLockSeconds: 0, locksInSeconds: 0 }, secrets: [], environments: [], rows: [], declarable: [], reveals: 0 })
  let load = $state<LoadState>(LOADING)

  // The user turns to secrets: a passphrase they cancelled may be asked again, before the state is read.
  // A failed load is told, with Try again, instead of showing an empty grid.
  let stopLive = () => {}
  function start() {
    load = LOADING
    stopLive()
    stopLive = live<SecretsView>('secrets', async () => (await PassphraseService.Unlock(), SecretsService.State()), (v) => ((view = v), (load = READY)), (e) => (load = failed(e)))
  }
  onMount(() => {
    start()
    return () => stopLive()
  })

  // The cell the card under the grid is about. Without a choice it is the first stored value, else the first gap.
  type Pick = { env: string; name: string }
  let chosen = $state<Pick | null>(null)
  const cells = $derived(view.rows.flatMap((r) => r.cells.map((state, i) => ({ env: view.environments[i]?.name ?? '', name: r.name, state, usedBy: r.usedBy })).filter((c) => c.state)))
  const picked = $derived(cells.find((c) => c.env === chosen?.env && c.name === chosen?.name) ?? cells.find((c) => c.state === 'stored') ?? cells[0])
  const is = (env: string, name: string) => picked?.env === env && picked.name === name

  // What is being typed for the picked cell. It goes when another cell is picked.
  let value = $state('')
  let replacing = $state(false)
  function pick(env: string, name: string) {
    hide()
    chosen = { env, name }
    value = ''
    replacing = false
    revealError = ''
  }

  // One secret at a time is shown, only for a moment: it is hidden again after REVEAL_MS, when the window loses
  // focus or hides, and when this page goes. The value lives in this variable and nowhere else.
  const REVEAL_MS = 15_000
  let shown = $state<{ id: string; value: string } | null>(null)
  let revealError = $state('')
  let hideTimer: ReturnType<typeof setTimeout> | undefined
  const key = (env: string, name: string) => `${env}\u0000${name}`

  function hide() {
    clearTimeout(hideTimer)
    shown = null
  }

  async function reveal(env: string, name: string) {
    revealError = ''
    try {
      await PassphraseService.Unlock()
      const got = await SecretsService.Reveal(env, name)
      shown = { id: key(env, name), value: got }
      view.reveals++
      clearTimeout(hideTimer)
      hideTimer = setTimeout(hide, REVEAL_MS)
    } catch (e) {
      hide()
      revealError = errorText(e)
    }
  }

  // Removing a stored value cannot be undone: the vault keeps no copy.
  function remove(env: string, name: string) {
    // Before: a refusal from the vault was dropped, so the row stayed as it was with no word why.
    ui.confirm('Remove secret value', `Remove the stored value of "${name}" in ${env}? It cannot be recovered; you would have to enter it again.`, () => void reported(SecretsService.Unset(env, name), ui.toast, `Removed ${name} from ${env}`), 'Remove')
  }

  // Copied for 30 seconds: the clipboard is cleared then, unless something else was copied since.
  let cancelClear: (() => void) | undefined
  async function copySecret() {
    if (!shown) return
    cancelClear?.()
    cancelClear = await copyAndClear(shown.value, {
      write: (t) => Clipboard.SetText(t),
      read: () => Clipboard.Text(),
      later: (fn, ms) => {
        const id = setTimeout(fn, ms)
        return () => clearTimeout(id)
      },
    })
    ui.toast('Copied. The clipboard is cleared in 30 seconds.')
  }

  async function store(env: string, name: string) {
    if (!value) return
    // The typed value stays in the box when the vault refuses it.
    if (await reported((async () => { await PassphraseService.Unlock(); await SecretsService.Set(env, name, value) })(), ui.toast, `Stored ${name} in ${env}`)) {
      value = ''
      replacing = false
    }
  }

  // A new secret: declared in the environment's file and given its value in one step.
  let adding = $state(false)
  let fresh = $state({ name: '', env: '', value: '' })
  const freshEnv = $derived(fresh.env || view.declarable[0] || '')
  async function addSecret() {
    const { name, value: v } = fresh
    if (!name || !v || !freshEnv) return
    try {
      await PassphraseService.Unlock()
      const problem = await SecretsService.Declare(freshEnv, name, v)
      if (problem) return ui.toast(problem, 'error')
      ui.toast(`Stored ${name} in ${freshEnv}`)
      chosen = { env: freshEnv, name }
      fresh = { name: '', env: '', value: '' }
      adding = false
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
  }

  const hideWhenAway = () => document.visibilityState === 'hidden' && hide()
  onDestroy(hide)

  let onlyMissing = $state(false)
  const chip = $derived(vaultChip(view.vault))
  const missingCount = $derived(view.secrets.filter((s) => s.state === 'missing').length)
  const rows = $derived(onlyMissing && missingCount ? view.rows.filter((r) => r.cells.includes('missing')) : view.rows)
  // The secret whose users are all listed; the others show two.
  let usersOf = $state('')
  const openUse = (u: SecretsView['rows'][number]['usedBy'][number]) => {
    const n = u.node ? app.find(u.node) : undefined
    if (n) void app.open(n)
    else ui.toast('That file is not in the open collections.', 'error')
  }
  const TONES: Record<string, 'warn' | 'info'> = { missing: 'warn', overridden: 'info' }
</script>

<svelte:window onblur={hide} />
<svelte:document onvisibilitychange={hideWhenAway} />

<ToolPage title="Secrets" sub="Stored encrypted on this machine. Never in your files." tone="var(--c-amber)">
  {#snippet actions()}
    {#if missingCount}
      <Button variant="link" aria-pressed={onlyMissing} title={onlyMissing ? 'Show every secret' : 'Show only the secrets with a gap'} onclick={() => (onlyMissing = !onlyMissing)}>
        <Pill tone="var(--fail)" icon="alert">{missingCount} missing</Pill>
      </Button>
    {/if}
    <Button variant="primary" disabled={!view.declarable.length} aria-expanded={adding} onclick={() => (adding = !adding)}><Icon name="plus" size="sm" />New secret</Button>
  {/snippet}

  {#if view.error}<p class="banner bad" role="alert">{view.error}</p>{/if}

  {#if adding}
    <form class="card" style:--edge="var(--c-amber)" onsubmit={(e) => { e.preventDefault(); void addSecret() }}>
      <h3>New secret</h3>
      <div class="grid3">
        <label>Name<input class="mono" value={fresh.name} placeholder="api_key" oninput={(e) => (fresh.name = e.currentTarget.value)} /></label>
        <label>Environment<Dropdown title="Environment" options={view.declarable.map((e) => ({ value: e, label: e }))} value={freshEnv} onpick={(v) => (fresh.env = v)} /></label>
        <label>Value<input type="password" autocomplete="off" value={fresh.value} oninput={(e) => (fresh.value = e.currentTarget.value)} /></label>
      </div>
      <div class="row end">
        <Button type="button" variant="ghost" onclick={() => ((adding = false), (fresh = { name: '', env: '', value: '' }))}>Cancel</Button>
        <Button type="submit" variant="primary" disabled={!fresh.name || !fresh.value}>Store</Button>
      </div>
    </form>
  {/if}

  {#if load.status === 'error'}
    <p class="banner bad" role="alert">Could not load the secrets: {load.error} <Button small onclick={start}>Try again</Button></p>
  {:else if load.status === 'loading'}
    <!-- Before: the list popped in whole once the vault had answered, with the page blank (or waiting on the passphrase) until then. -->
    <Skeleton rows={4} label="Reading the secrets" />
  {:else if mayShowEmpty(load, view.secrets.length)}
    <EmptyState icon="auth" learn={helpUrl('docs')} title="No secret is declared yet" hint={'Press New secret, or open an environment in the sidebar, add a variable and tick Secret. A request reads it as {{secret.db_password}}.'} compact />
  {:else}
    <div class="card flush">
      <table class="matrix">
        <thead>
          <tr>
            <th scope="col">Name</th>
            {#each view.environments as e (e.name)}<th scope="col"><span class="dot" style:background={envSwatch(e.colour)}></span> {e.name}</th>{/each}
            <th scope="col">Used by</th>
          </tr>
        </thead>
        <tbody>
          {#each rows as r (r.name)}
            <tr>
              <td class="mono"><b>{r.name}</b></td>
              {#each r.cells as state, i (view.environments[i]?.name)}
                {@const env = view.environments[i]?.name ?? ''}
                <td>
                  {#if !state}
                    <span class="cell na">not needed</span>
                  {:else}
                    <button type="button" class="cell" class:ok={state !== 'missing'} class:no={state === 'missing'} class:sel={is(env, r.name)} aria-label="{r.name} in {env}: {state}" aria-pressed={is(env, r.name)} onclick={() => pick(env, r.name)}>
                      {#if state === 'missing'}<Icon name="plus" size="xs" /> set{:else if state === 'overridden'}from env{:else}••••••{/if}
                    </button>
                  {/if}
                </td>
              {/each}
              <td class="muted small uses">
                {#if !r.usedBy.length}{usedByText(r.usedBy)}{/if}
                {#each usersOf === r.name ? r.usedBy : r.usedBy.slice(0, 2) as u (u.kind + u.label)}
                  {#if u.node}<Button variant="link" title="Open {u.label}" onclick={() => openUse(u)}>{u.label}</Button>{:else}<span class="use" title="An authentication">{u.label}</span>{/if}
                {/each}
                {#if r.usedBy.length > 2}
                  <Button variant="link" aria-expanded={usersOf === r.name} title={usedByText(r.usedBy)} onclick={() => (usersOf = usersOf === r.name ? '' : r.name)}>{usersOf === r.name ? 'less' : `+${r.usedBy.length - 2} more`}</Button>
                {/if}
              </td>
            </tr>
          {/each}
        </tbody>
      </table>
    </div>

    {#if picked}
      {@const open = shown?.id === key(picked.env, picked.name)}
      <form class="card row between" style:--edge="var(--c-blue)" onsubmit={(e) => { e.preventDefault(); void store(picked.env, picked.name) }}>
        <div class="row grow">
          <Tile icon="keyround" tone="var(--c-amber)" size={34} />
          <div class="grow">
            <b class="mono">{picked.name}</b> <span class="muted">in {picked.env}</span>
            {#if picked.state !== 'stored'}<Status tone={TONES[picked.state]}>{picked.state}</Status>{/if}
            {#if open}
              <!-- Read only, so it cannot be mistaken for a new value. -->
              <TextInput readonly mono value={shown?.value ?? ''} label="Stored value of {picked.name}" />
            {:else if picked.state === 'missing' || replacing}
              <span class="row">
                <TextInput type="password" label="Value of {picked.name}" placeholder={replacing ? 'the new value' : 'value'} bind:value={() => value ?? '', (v) => (value = v)} />
                <HiddenChars {value} onclean={(t) => (value = t)} />
              </span>
            {:else if picked.state === 'overridden'}
              <small>An environment variable provides this value, and wins over the vault.</small>
            {:else}
              <small class="mono">••••••••••••</small>
            {/if}
            {#if revealError}<p class="banner bad" role="alert">{revealError}</p>{/if}
          </div>
        </div>
        <div class="row">
          {#if picked.state === 'missing' || replacing}
            {#if replacing}<Button type="button" variant="ghost" onclick={() => ((replacing = false), (value = ''))}>Cancel</Button>{/if}
            <Button type="submit" variant="primary" disabled={!value}>Store</Button>
          {:else if picked.state === 'stored'}
            {#if open}
              <Button type="button" title="Copy the value; the clipboard is cleared after 30 seconds" onclick={copySecret}><Icon name="copy" size="sm" />Copy</Button>
              <Button type="button" onclick={hide}>Hide</Button>
            {:else}
              <Button type="button" title="Show the stored value for a few seconds" onclick={() => reveal(picked.env, picked.name)}><Icon name="eye" size="sm" />Show for {REVEAL_MS / 1000} s</Button>
              <Button type="button" variant="ghost" onclick={() => (hide(), (replacing = true))}>Replace</Button>
            {/if}
            <Button type="button" variant="danger" onclick={() => remove(picked.env, picked.name)}><Icon name="trash" size="sm" />Remove</Button>
          {/if}
        </div>
      </form>
    {/if}
  {/if}

  <div class="row wrap muted small">
    {#if chip}
      <span role="status" title={chip.hint}>{chip.text}</span>
      <Button variant="link" disabled={!chip.canLock} title={chip.hint} onclick={() => void reported(SecretsService.LockVault(), ui.toast, 'Vault locked')}>Lock now</Button>
    {/if}
    {#if view.reveals > 0}<span role="status">{revealsNote(view.reveals)}</span>{/if}
    <span class="grow"></span>
    <Button variant="link" title="See every variable of every environment side by side" onclick={() => app.openScreen('screen:envcompare', 'Compare environments')}>Compare environments</Button>
  </div>
</ToolPage>

<style>
  .use { margin-right: var(--sp-2); }
  td.uses :global(.link) { color: var(--muted); font-size: inherit; }
  td.uses :global(.link:hover) { color: var(--text); text-decoration: underline; }
  td :global(button + button), .use + :global(button) { margin-left: var(--sp-2); }
</style>
