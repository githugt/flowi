<script lang="ts">
  // The window's main menu as a button, for Linux, where the system's own menu button cannot be put at the left.
  // Elsewhere there is nothing to draw: the system shows its own menu.
  import { app } from '$lib/app/app.svelte'
  import Menu, { type MenuItem } from '../ui/Menu.svelte'
  import { anchorAt, type MenuAt } from '$lib/menu/menuanchor'
  import { isLinux, mainItems, opensMenu } from '$lib/menu/mainmenu'
  import { drawsOwnFrame } from '$lib/menu/ownframe'

  // Linux has no menu of its own to put at the left; a window with no title bar has no menu bar on any system.
  const shown = isLinux(navigator.userAgent) || drawsOwnFrame()

  let open = $state(false)
  let at = $state<MenuAt>({ x: 0, y: 0 })
  let button = $state<HTMLButtonElement>()
  function toggle() {
    if (!open && button) at = anchorAt(button.getBoundingClientRect())
    open = !open
  }
  const items = $derived<MenuItem[]>(mainItems.map((i) => ({ label: i.label, hint: i.shortcut, separated: i.separated && !i.heading, heading: i.heading, onselect: () => app.onMenu(i.action) })))
</script>

<svelte:window
  onkeydown={(e) => {
    if (!shown || !opensMenu(e)) return
    e.preventDefault()
    toggle()
  }}
/>

{#if shown}
  <span class="mm">
    <button class="btn" bind:this={button} aria-haspopup="menu" aria-expanded={open} title="Main menu" aria-label="Main menu" onclick={toggle}>
      <svg width="16" height="16" viewBox="0 0 16 16" fill="none" stroke="currentColor" stroke-width="1.6" stroke-linecap="round" aria-hidden="true"><path d="M2 3.5h12M2 8h12M2 12.5h6" /></svg>
    </button>
    {#if open}<Menu {at} minWidth={230} label="Main menu" {items} onclose={() => (open = false)} />{/if}
  </span>
{/if}

<style>
  .mm { flex: none; --wails-draggable: no-drag; }
  .btn { display: grid; place-items: center; padding: var(--sp-1-5); background: none; border: 0; border-radius: var(--r-md); color: var(--muted); }
  .btn:hover, .btn[aria-expanded='true'] { color: var(--text); background: var(--tint-hover); }
</style>
