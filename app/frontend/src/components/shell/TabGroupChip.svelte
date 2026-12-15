<script lang="ts">
  // The chip at the front of a tab group on the tab bar: its name in its colour. A click folds the group's tabs into the
  // chip and opens them again; the menu (right-click) renames, recolours, runs and ungroups it.
  import Button from '../ui/Button.svelte'
  import { envSwatch } from '$lib/env/envcolours'
  import { groupLabel, type TabGroup } from '$lib/app/tabgroups'

  let {
    group,
    count,
    target = false,
    ontoggle,
    oncontextmenu,
    onpointerdown,
  }: {
    group: TabGroup
    count: number
    /** A tab being dragged is over the chip: dropping it puts the tab in the group. */
    target?: boolean
    ontoggle: () => void
    oncontextmenu: (e: MouseEvent) => void
    onpointerdown: (e: PointerEvent) => void
  } = $props()

  const label = $derived(groupLabel(group, count))
</script>

<div class="chip" class:folded={group.collapsed} class:target data-chip={group.id} role="presentation" style:--grp={envSwatch(group.colour) ?? 'var(--muted)'} {oncontextmenu} {onpointerdown}>
  <Button variant="ghost" small aria-expanded={!group.collapsed} title={group.collapsed ? `Show the ${count} tabs of ${label}` : `Fold ${label} into this chip`} onclick={ontoggle}>
    <span class="in"><span class="dot" aria-hidden="true"></span><span class="name">{label}</span>{#if group.collapsed}<span class="count">{count}</span>{/if}</span>
  </Button>
</div>

<style>
  .chip { flex: none; display: flex; overflow: hidden; align-items: center; max-width: 200px; --wails-draggable: no-drag; border-radius: var(--r-pill); background: color-mix(in srgb, var(--grp) 22%, var(--bg)); border: 1px solid color-mix(in srgb, var(--grp) 55%, var(--line)); transition: background-color var(--t-fast) var(--ease-out); }
  .chip:hover { background: color-mix(in srgb, var(--grp) 32%, var(--bg)); }
  .chip.target { border-color: var(--grp); background: color-mix(in srgb, var(--grp) 45%, var(--bg)); }
  .chip.folded { background: color-mix(in srgb, var(--grp) 38%, var(--bg)); }
  /* The pill is the chip; the button in it only takes the clicks and gives the keyboard its place. */
  .chip :global(button) { min-width: 0; font-weight: normal; font-size: var(--fs-sm); box-shadow: none; background: none; }
  .in { display: flex; align-items: center; gap: var(--sp-1-5); min-width: 0; }
  .dot { flex: none; width: 8px; height: 8px; border-radius: 50%; background: var(--grp); }
  .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .count { flex: none; color: var(--muted); font-variant-numeric: tabular-nums; }
</style>
