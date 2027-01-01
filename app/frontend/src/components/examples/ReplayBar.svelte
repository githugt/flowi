<script lang="ts">
  import Button from '../ui/Button.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import { replayerDraft } from '$lib/run/replayerdraft.svelte'
  import { copy as copyOut } from '$lib/ui/clip'
  // The replayer, from the request screen: start and stop it, choose its port,
  // and see the address a client calls to get this request's saved answer.
  import { onMount } from 'svelte'
  import { live } from '$lib/app/live'
  import { ReplayerService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import type { ReplayerView } from '$lib/app/types'
  import { forwardLabel } from '$lib/run/replayer'

  // Hidden unless asked for (open) or the replayer is running: most sends never need it.
  let { path, method, open = false, onclose }: { path: string; method: string; open?: boolean; onclose?: () => void } = $props()

  let view = $state<ReplayerView | null>(null)
  let port = $state('')
  let editedPort = false

  onMount(() => live<ReplayerView>('replayer', () => ReplayerService.State(), (v) => {
    view = v
    if (!editedPort || v.state !== 'stopped') port = portOf(v.state === 'stopped' ? v.form.addr : v.addr)
  }))

  const portOf = (addr: string) => addr.slice(addr.lastIndexOf(':') + 1)
  const hostOf = (addr: string) => addr.slice(0, addr.lastIndexOf(':')) || '127.0.0.1'
  const running = $derived(view?.state === 'running' || view?.state === 'stopping')
  const busy = $derived(view?.state === 'starting' || view?.state === 'stopping')
  const addr = $derived(view ? (running ? view.addr : view.form.addr) : '')
  // 0.0.0.0 and :: are where it listens, not where a client calls.
  const host = $derived(['0.0.0.0', '::', '[::]'].includes(hostOf(addr)) ? '127.0.0.1' : hostOf(addr))
  const url = $derived(`http://${host}:${running ? portOf(addr) : port || portOf(addr)}${path}`)

  function toggle() {
    if (!view) return
    if (running) return void ReplayerService.Stop()
    const form = replayerDraft.form ?? view.form // what the screen last held, so its faults and forwarding are kept
    ReplayerService.Start({ ...form, addr: `${hostOf(form.addr)}:${port || portOf(form.addr)}` })
  }

  async function copy() {
    await copyOut(url, url)
  }
</script>

{#if view && (open || running || busy)}
  <div class="replay" class:on={running}>
    {#if running}
      <IconButton stop icon="stop" label="Stop replayer" hint="Stop answering calls" disabled={busy} onclick={toggle} />
    {:else}
      <Button small disabled={busy} onclick={toggle} title="Answer calls to this address with the saved responses">{view.state === 'starting' ? 'Starting…' : '▶ Replay'}</Button>
    {/if}
    <label class="port" title="The port the replayer listens on">
      <span>port</span>
      <input inputmode="numeric" spellcheck="false" bind:value={port} disabled={running || busy} oninput={() => (editedPort = true)} />
    </label>
    <span class="muted">{method}</span>
    <input class="url" readonly value={url} aria-label="Address of the replayer for this request" onfocus={(e) => e.currentTarget.select()} />
    <Button small onclick={copy} title="Copy the address">Copy</Button>
    {#if running}<span class="state">● {forwardLabel(view.form)}</span>{:else}<span class="muted">stopped</span>{/if}
    {#if view.error}<span class="err">{view.error}</span>{/if}
    {#if !running && !busy && onclose}<IconButton icon="close" label="Hide the replay bar" onclick={onclose} />{/if}
  </div>
{/if}

<style>
  .replay { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-1) var(--sp-3); border-bottom: 1px solid var(--line); font-size: var(--fs-sm); }
  .port { display: flex; align-items: center; gap: var(--sp-1); color: var(--muted); }
  .port input { width: 52px; padding: var(--sp-0-5) var(--sp-1-5); font: var(--fs-sm) var(--mono); }
  .url { flex: 1; min-width: 0; background: color-mix(in srgb, var(--bg) 70%, transparent); color: var(--muted); border: 1px dashed var(--line); border-radius: var(--r-md); padding: var(--sp-0-5) var(--sp-2); font: var(--fs-sm) var(--mono); -webkit-user-select: text; user-select: text; cursor: text; }
  .state { color: var(--ok); white-space: nowrap; }
</style>
