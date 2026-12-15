<script lang="ts">
  // The window's minimise, maximise and close, for a window with no title bar of its own (Linux and Windows; app/frame.go).
  // Elsewhere there is nothing to draw: the system has its own.
  import { Window } from '@wailsio/runtime'
  import { onMount } from 'svelte'
  import { drawsOwnFrame } from '$lib/menu/ownframe'

  const own = drawsOwnFrame()
  let maximised = $state(false)
  const sync = () => void Window.IsMaximised().then((m) => (maximised = m)).catch(() => {})
  // The page rounds the window's corners (app.css), unless the window fills the screen.
  $effect(() => {
    document.documentElement.toggleAttribute('data-maximised', maximised)
  })
  onMount(() => {
    if (own) sync()
  })
</script>

<svelte:window onresize={() => own && sync()} />

{#if own}
  <div class="wc" role="group" aria-label="Window">
    <button type="button" aria-label="Minimise" title="Minimise" onclick={() => void Window.Minimise()}>
      <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" aria-hidden="true"><path d="M2.5 6h7" /></svg>
    </button>
    <button type="button" aria-label={maximised ? 'Restore' : 'Maximise'} title={maximised ? 'Restore' : 'Maximise'} onclick={() => void Window.ToggleMaximise().then(sync)}>
      {#if maximised}
        <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round" aria-hidden="true"><path d="M4 4V2.5h5.5V8H8" /><rect x="2.5" y="4" width="5.5" height="5.5" rx="1" /></svg>
      {:else}
        <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.3" stroke-linejoin="round" aria-hidden="true"><rect x="2.5" y="2.5" width="7" height="7" rx="1.2" /></svg>
      {/if}
    </button>
    <button type="button" class="close" aria-label="Close" title="Close" onclick={() => void Window.Close()}>
      <svg width="12" height="12" viewBox="0 0 12 12" fill="none" stroke="currentColor" stroke-width="1.4" stroke-linecap="round" aria-hidden="true"><path d="M3 3l6 6M9 3l-6 6" /></svg>
    </button>
  </div>
{/if}

<style>
  .wc { flex: none; display: flex; align-items: center; gap: var(--sp-0-5); margin-left: var(--sp-1); --wails-draggable: no-drag; }
  button { display: grid; place-items: center; width: 28px; height: 28px; background: none; border: 0; border-radius: var(--r-md); color: var(--muted); }
  button:hover { color: var(--text); background: var(--tint-hover); }
  button.close:hover { color: var(--on-accent); background: var(--fail); }
</style>
