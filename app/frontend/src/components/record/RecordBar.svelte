<script lang="ts">
  // While a recording runs, on every tab but the Record tool's own. It is laid out like the replayer's strip (the stop
  // button first, then the address, then what it has caught) and sits where that one does: inside a request, above the
  // replayer's strip (`inline`), and under the tab strip on the tabs that have no such place. It never starts a recording;
  // that is the Record tool's.
  import Button from '../ui/Button.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import { RecorderService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { copy } from '$lib/ui/clip'
  import { barText, proxyUrl } from '$lib/run/recorder'

  let { inline = false }: { inline?: boolean } = $props()

  const r = $derived(app.services.recorder)
  const live = $derived(r.state === 'starting' || r.state === 'recording' || r.state === 'stopping')
  const here = $derived(app.active === 'screen:record')
  const onRequest = $derived(app.tabs.find((t) => t.node === app.active)?.kind === 'request')
  const url = $derived(r.addr ? proxyUrl(r.addr) : '')
</script>

{#if live && !here && inline === onRequest}
  <div class="rec" class:paused={r.paused} role="region" aria-label="Recording">
    <IconButton stop icon="stop" label="Stop recording" hint="Stop recording and review what was caught" disabled={r.state !== 'recording'} onclick={() => RecorderService.Stop()} />
    <IconButton icon={r.paused ? 'play' : 'pause'} label={r.paused ? 'Resume recording' : 'Pause recording'} hint={r.paused ? 'Keep calls again' : 'Pass calls on without keeping them'} disabled={r.state !== 'recording'} onclick={() => RecorderService.Pause(!r.paused)} />
    {#if url}
      <input class="url" readonly value={url} title={r.upstream ? `${url} passes calls on to ${r.upstream}` : url} aria-label="Where the recorder listens and what it passes calls on to" onfocus={(e) => e.currentTarget.select()} />
      <Button small onclick={() => copy(url, 'the recorder address')} title="Copy the address a client calls">Copy</Button>
    {:else}<span class="spacer"></span>{/if}
    <span class="state" role="status">{r.paused ? '● paused' : '● recording'} · {barText({ state: r.state, paused: r.paused, counts: r.counts, addr: '' }).replace(/^(Recording|Paused) · /, '')}</span>
    <Button small onclick={() => app.openScreen('screen:record', 'Record')}>Open Record</Button>
  </div>
{/if}

<style>
  .rec { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-1) var(--sp-3); border-bottom: 1px solid var(--line); font-size: var(--fs-sm); }
  .url { flex: 1 1 24ch; min-width: 20ch; background: color-mix(in srgb, var(--bg) 70%, transparent); color: var(--muted); border: 1px dashed var(--line); border-radius: var(--r-md); padding: var(--sp-0-5) var(--sp-2); font: var(--fs-sm) var(--mono); -webkit-user-select: text; user-select: text; cursor: text; }
  .spacer { flex: 1; }
  .state { color: var(--fail-text); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; flex: 0 1 auto; min-width: 0; }
  .paused .state { color: var(--warn); }
</style>
