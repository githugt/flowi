<script lang="ts">
  // One picker for the variant and the scenarios laid over it. Versions are chosen one at a time; overlays toggle,
  // so stacking ("vip+slow") works from the same list: they apply in the order they were ticked, the later one wins.
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { RequestView } from '$lib/app/types'
  import Menu, { type MenuItem } from '../ui/Menu.svelte'
  import Icon from '../display/Icon.svelte'
  import { anchorAt, type MenuAt } from '$lib/menu/menuanchor'
  import { pickerButton, pickerItems, toggleOverlay } from '$lib/collection/versionpicker'

  let { view, node, onmanage, onnew }: { view: RequestView; node: string; onmanage: () => void; onnew: () => void } = $props()

  // The picker's groups keep their ids; people read Variants and Scenarios.
  const GROUP_NAMES: Record<string, string> = { Versions: 'Variants', Overlays: 'Scenarios' }
  let open = $state(false)
  let at = $state<MenuAt>({ x: 0, y: 0 })
  const stack = $derived(view.flowiOverlay ? view.flowiOverlay.split('+') : [])
  const items = $derived(
    pickerItems({ versions: view.versions, names: view.versionNames, def: view.default, selected: view.selected, overlays: view.flowiOverlays.map((o) => o.name), stack }),
  )
  const button = $derived(pickerButton(view.versions.length, view.selected, stack, view.flowiOverlays.length))
  const menuItems = $derived<MenuItem[]>([
    ...['Versions', 'Overlays'].flatMap((g) =>
      items.filter((i) => i.group === g).map((i, n): MenuItem => ({ label: i.label, checked: i.on, multi: g === 'Overlays', heading: n === 0 ? GROUP_NAMES[g] : undefined, onselect: () => pick(g, i.id) })),
    ),
    { label: 'New variant…', onselect: onnew, separated: true },
    { label: view.flowiOverlays.length ? 'Manage scenarios…' : 'Add a scenario…', onselect: onmanage },
  ])

  function pick(group: string, id: string) {
    if (group === 'Versions') {
      RequestService.SelectVersion(node, id)
    } else {
      RequestService.SelectFlowiOverlay(node, toggleOverlay(stack, id))
    }
  }
</script>

<div class="picker">
  <button class="btn" aria-haspopup="menu" aria-expanded={open} aria-label="Variant and scenario" title="The variant of this request, and the scenarios laid over it: the same request as a VIP customer, a slow one…" onclick={(e) => { if (button.direct) return onnew(); at = anchorAt(e.currentTarget.getBoundingClientRect(), { end: true }); open = !open }}>
    {#if button.prefix}<span class="muted">{button.prefix}</span>{' '}{/if}{button.text}{#if !button.direct}{' '}<span class="caret"><Icon name="chevd" size="xs" /></span>{/if}
  </button>
  {#if open}<Menu {at} minWidth={200} label="Variant and scenario" items={menuItems} onclose={() => (open = false)} />{/if}
</div>

<style>
  .btn { height: 32px; box-sizing: border-box; background: var(--panel); color: var(--text); border: 1px solid var(--line); border-radius: var(--r-md); padding: var(--sp-1) var(--sp-2); font: inherit; white-space: nowrap; }
  .caret { display: inline-flex; vertical-align: middle; color: var(--muted); }
</style>
