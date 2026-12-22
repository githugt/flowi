<script module lang="ts">
  import type { TileSet } from '$lib/menu/tiles'

  export interface MenuItem {
    label: string
    onselect: () => void
    icon?: string
    /** A workspace's seed (its folder name): its character is drawn in front of the label, in place of an icon. */
    avatar?: string
    /** The character chosen for that workspace, when the person chose one. */
    avatarId?: string
    disabled?: boolean
    title?: string
    /** The item for the screen that is open now. */
    active?: boolean
    /** A rule above this item, to set a group apart. */
    separated?: boolean
    /** Shown with a check: the current choice in a list of options (every row then keeps room for the tick). */
    checked?: boolean
    /** A keyboard shortcut shown at the right of the label. */
    hint?: string
    /** The item destroys something: drawn in the failure colour. */
    danger?: boolean
    /** A small caption above this item, naming the group that starts here. */
    heading?: string
    /** Choosing it leaves the menu open: an option that is switched on and off, several at a time. */
    multi?: boolean
    /** A line of smaller words under the label. */
    detail?: string
    /** A verb (GET, MQTT…) whose colour the label is drawn in. */
    tone?: string
    /** How many entries it holds, as a badge at the right. */
    count?: number
    /** The "has content" dot at the right, when there is no count. */
    dot?: boolean
    /** A row of tiles in place of a line, under `label` as its heading; two sets get a switch between them. */
    tiles?: TileSet[]
  }
</script>

<script lang="ts">
  import { veil } from '$lib/ui/motion'
  import { onMount, tick } from 'svelte'
  import Icon from '../display/Icon.svelte'
  import Mark from '../display/Mark.svelte'
  import Verb from '../display/Verb.svelte'
  import WorkspaceAvatar from '../display/WorkspaceAvatar.svelte'
  import { menuPlace, type MenuAt } from '$lib/menu/menuanchor'

  // A menu that opens at a point (lib/menu/menuanchor: under a button, or wherever a right-click was), over a transparent
  // layer, like Popover: a press anywhere outside closes it, Escape closes it from inside and hands the focus back to
  // what opened it, Tab closes it and carries on. It moves between items with the arrow keys, Home and End, and a
  // chosen item calls onclose first. It is kept inside the window once it has drawn and its size is known.
  // Before: the parent drew it with CSS relative to a wrapper and closed it with a window pointer handler, and the
  // button had to stop its own pointer-down so the handler did not close the menu it was about to toggle.
  let { items, onclose, at, label = '', minWidth = 170 }: { items: MenuItem[]; onclose: () => void; at: MenuAt; label?: string; minWidth?: number } = $props()

  let el = $state<HTMLElement>()
  let w = $state(0)
  let h = $state(0)
  let innerWidth = $state(0)
  let innerHeight = $state(0)
  const place = $derived(menuPlace(at, { w, h }, { w: innerWidth, h: innerHeight }))
  const hasChecks = $derived(items.some((i) => i.checked !== undefined))
  const opener = document.activeElement as HTMLElement | null
  // Which set of a tile row is shown: chosen in the row's switch, for as long as the menu is open.
  let setAt = $state(0)

  // Up and Down go a line at a time, Left and Right along a line that holds several (a switch, a row of tiles).
  function step(rows: HTMLButtonElement[], by: 1 | -1) {
    const lines = [...new Set(rows.map((b) => b.closest('[data-line]') ?? b))]
    const at = lines.indexOf(document.activeElement?.closest('[data-line]') ?? (document.activeElement as Element))
    const next = lines[at < 0 ? (by > 0 ? 0 : lines.length - 1) : (at + by + lines.length) % lines.length]
    const own = rows.filter((b) => b === next || next.contains(b))
    ;(own.find((b) => b.getAttribute('aria-checked') === 'true') ?? own[0])?.focus()
  }
  function along(by: 1 | -1) {
    const line = [...(document.activeElement?.closest('[data-line]')?.querySelectorAll<HTMLButtonElement>('button') ?? [])]
    line[(line.indexOf(document.activeElement as HTMLButtonElement) + by + line.length) % line.length]?.focus()
  }

  function keys(e: KeyboardEvent) {
    const rows = [...(e.currentTarget as HTMLElement).querySelectorAll<HTMLButtonElement>('button:not(:disabled)')]
    if (e.key === 'ArrowDown') step(rows, 1)
    else if (e.key === 'ArrowUp') step(rows, -1)
    else if (e.key === 'ArrowRight') along(1)
    else if (e.key === 'ArrowLeft') along(-1)
    else if (e.key === 'Home') rows[0]?.focus()
    else if (e.key === 'End') rows[rows.length - 1]?.focus()
    else if (e.key === 'Escape') onclose()
    else if (e.key === 'Tab') return onclose()
    else return
    e.preventDefault()
  }

  // Focus moves into the menu, so the arrow keys work at once. A row of tiles takes it on its first tile: the switch
  // above it is not what the menu was opened for. In a list of options the current choice takes it.
  function focusFirst() {
    ;(el?.querySelector<HTMLButtonElement>('button.tile') ?? el?.querySelector<HTMLButtonElement>('button[aria-checked="true"]:not(:disabled)') ?? el?.querySelector<HTMLButtonElement>('button:not(:disabled)'))?.focus({ preventScroll: true })
  }
  // The menu is hidden until it has been measured, and a browser gives a hidden button no focus, so it is asked again
  // once the menu shows. Before: focus was asked for on mount only, so it stayed on what opened the menu.
  $effect(() => {
    if (w) void tick().then(() => el?.contains(document.activeElement) || focusFirst())
  })

  // It goes back to the opener when the menu closes, unless the item chosen has already put it somewhere else (a dialog).
  onMount(() => {
    focusFirst()
    return () => {
      const active = document.activeElement
      if ((!active || active === document.body || el?.contains(active)) && opener?.isConnected) opener.focus({ preventScroll: true })
    }
  })

  // A right-click outside is the start of another context menu: close this one and pass the click on to what is under it,
  // so the person does not have to click twice.
  function again(e: MouseEvent) {
    e.preventDefault()
    onclose()
    const under = document.elementsFromPoint(e.clientX, e.clientY).find((n) => n !== el && !n.classList.contains('layer'))
    under?.dispatchEvent(new MouseEvent('contextmenu', { bubbles: true, cancelable: true, clientX: e.clientX, clientY: e.clientY }))
  }

  function choose(item: MenuItem) {
    if (!item.multi) onclose()
    item.onselect()
  }
</script>

<svelte:window bind:innerWidth bind:innerHeight />

<!-- A menu can sit inside a <label> (a list in a dialog's field) and inside a <form>. The layer closes on the click,
     not on the press: it lets the pointer through as soon as it starts to fade, so a press that closed it was released on
     the label underneath, which opened the list again. The click also goes no further than the layer, and an entry's
     button has a type, so choosing one does not submit the dialog. -->
<div class="layer" role="presentation" onclick={(e) => { e.preventDefault(); e.stopPropagation(); onclose() }} oncontextmenu={again} out:veil|global></div>
<div bind:this={el} bind:clientWidth={w} bind:clientHeight={h} class="menu pop-in" out:veil|global style:left="{place.left}px" style:top="{place.top}px" style:min-width="{minWidth}px" style:visibility={w ? 'visible' : 'hidden'}
  role="menu" aria-label={label || undefined} tabindex="-1" onkeydown={keys} onclick={(e) => e.preventDefault()}>
  {#each items as item}
    {#if item.separated}<hr />{/if}
    {#if item.heading}<div class="hd" role="presentation">{item.heading}</div>{/if}
    {#if item.tiles}
      {@const set = item.tiles[setAt] ?? item.tiles[0]}
      <div class="tilehead">
        <span class="hd">{item.label}</span>
        {#if item.tiles.length > 1}
          <span class="switch" role="group" aria-label="Where it goes" data-line>
            {#each item.tiles as s, at (s.name)}<button type="button" role="menuitemradio" aria-checked={at === setAt} onclick={() => (setAt = at)}>{s.name}</button>{/each}
          </span>
        {/if}
      </div>
      <div class="tiles" role="group" aria-label="{item.label}: {set.name}" data-line>
        {#each set.tiles as t (t.kind)}
          <button type="button" class="tile" class:apart={t.kind === 'flow'} role="menuitem" aria-label={t.label} title={t.label} onclick={() => { onclose(); t.run() }}>
            <span class="glyph" style:--tone={t.tone}><Icon name={t.icon} size="lg" /></span>
            <span class="short">{t.short}</span>
          </button>
        {/each}
      </div>
    {:else}
    <button type="button" role={item.checked === undefined ? 'menuitem' : item.multi ? 'menuitemcheckbox' : 'menuitemradio'} aria-checked={item.checked} class:on={item.active} class:danger={item.danger} disabled={item.disabled} title={item.title} onclick={() => choose(item)}>
      {#if hasChecks}<span class="tick" aria-hidden="true"><Mark g={item.checked ? '✓' : ''} /></span>{/if}{#if item.avatar !== undefined}<WorkspaceAvatar seed={item.avatar} avatar={item.avatarId} size={20} />{:else if item.icon}<Icon name={item.icon} size="md" />{/if}
      {#if item.detail || item.tone || item.count || item.dot}
        <span class="grow">{#if item.tone}<Verb verb={item.tone} text={item.label} pill={false} />{:else}{item.label}{/if}{#if item.detail}<small>{item.detail}</small>{/if}</span>
        {#if item.count}<span class="count">{item.count}</span>{:else if item.dot}<span class="dot" aria-hidden="true"></span>{/if}
      {:else}{item.label}{/if}{#if item.hint}<span class="hint">{item.hint}</span>{/if}
    </button>
    {/if}
  {/each}
</div>

<style>
  .layer { position: fixed; inset: 0; z-index: var(--z-popup); --wails-draggable: no-drag; }
  .menu { position: fixed; z-index: calc(var(--z-popup) + 1); width: max-content; max-width: calc(100vw - 16px); max-height: calc(100vh - 24px); overflow: auto; display: flex; flex-direction: column; padding: var(--sp-1); background: var(--raised); border: 1px solid var(--line); border-radius: var(--r-lg); box-shadow: var(--shadow); --wails-draggable: no-drag; }
  button { display: flex; align-items: center; gap: var(--sp-2); background: none; border: 0; border-radius: var(--r-sm); color: var(--text); font: inherit; text-align: left; padding: var(--sp-1-5) var(--sp-2-5); white-space: nowrap; }
  .tick { flex: none; width: 1em; color: var(--accent); }
  /* The tint alone is 1.25-1.6:1 against the menu in every theme; the window's focus ring (app.css, kept in forced-colours
     mode) is what shows where the focus is, and fits in the menu's 4px padding. Before: `outline: none` removed both. */
  button:hover:not(:disabled), button:focus-visible { background: var(--tint-sel); }
  button:disabled { opacity: var(--op-disabled); }
  button.on { color: var(--accent); }
  button.danger { color: var(--fail-text); }
  button.danger:hover:not(:disabled), button.danger:focus-visible { background: var(--fail-t); }
  .hint { margin-left: auto; padding-left: var(--sp-6); color: var(--muted); font-size: var(--fs-sm); }
  .hd { color: var(--muted); font-size: var(--fs-sm); padding: var(--sp-1-5) var(--sp-2-5) var(--sp-0-5); }
  .grow { flex: 1; }
  small { display: block; color: var(--muted); font-size: var(--fs-sm); }
  /* Each tile is at least this wide and as wide as its name, so no two names run into each other. */
  .tilehead { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-4); }
  .switch { display: flex; gap: var(--sp-0-5); padding: var(--sp-0-5); border-radius: var(--r-md); background: var(--tint-hover); }
  .switch button { padding: var(--sp-0-5) var(--sp-2); color: var(--muted); font-size: var(--fs-sm); }
  .switch button[aria-checked='true'] { background: var(--tint-sel); color: var(--text); }
  .tiles { display: grid; grid-auto-flow: column; grid-auto-columns: minmax(4.25rem, 1fr); gap: var(--sp-1); margin: var(--sp-1) 0 var(--sp-1-5); }
  .tiles button.tile { flex-direction: column; justify-content: flex-start; gap: var(--sp-1); padding: var(--sp-1-5) var(--sp-1); }
  .tile.apart { border-left: 1px solid var(--line); border-radius: 0; }
  .glyph { display: grid; place-items: center; width: 2.25rem; height: 2.25rem; border-radius: var(--r-md); color: var(--tone); background: color-mix(in srgb, var(--tone) 16%, transparent); }
  .short { font-size: var(--fs-sm); color: var(--muted); }
  .tile:hover .short, .tile:focus-visible .short { color: var(--text); }
  .dot { width: 6px; height: 6px; border-radius: 50%; background: var(--ok); }
  hr { width: 100%; border: 0; border-top: 1px solid var(--line); margin: var(--sp-1) 0; }
</style>
