<script lang="ts">
  // What can be made of the value clicked in the response tree, on one line right under that value: a check, an
  // extraction or an outcome rule from it, and (in the menu) the copies and the comparison switch. It adds no row of its
  // own to the pane: it exists only while a value is picked, and the pane clears the pick on a click outside, on Escape
  // and when the response changes.
  // Before: the same value had two bars, a row of copy buttons above the tree (which pushed the tree down on every click)
  // and the result lane's pick bar below it, and together they took more height than the response body.
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import Button from '../ui/Button.svelte'
  import Icon from '../display/Icon.svelte'
  import Menu, { type MenuItem } from '../ui/Menu.svelte'
  import { copy } from '$lib/ui/clip'
  import { errorText } from '$lib/app/errors'
  import { describeValue } from '$lib/response/jsonvalue'
  import { anchorAt, type MenuAt } from '$lib/menu/menuanchor'
  import { outcomeNameProblem } from '$lib/checks/outcomename'
  import { checkFromValue, outcomeNameFrom } from '$lib/response/resultlane'
  import { ui } from '$lib/app/ui.svelte'
  import { markCheckAdded } from '$lib/home/welcome'
  import type { RequestView } from '$lib/app/types'

  let {
    view,
    picked,
    pickedValue,
    onextract,
    onignore,
    onadded,
  }: {
    view: RequestView
    /** The path of the value clicked in the response ("$.items[0].sku"). */
    picked: string
    /** That value (undefined for an XML element, whose text is not a JSON value, or when it is not in this response). */
    pickedValue?: unknown
    /** Asks for the name and extracts the picked value (the response pane's own action). */
    onextract?: () => void
    /** Leaves the picked field out of the comparison marks; absent while the marks are off. */
    onignore?: (path: string) => void
    /** A check or an outcome was written: the lane opens on that section to show it. */
    onadded?: (section: 'checks' | 'outcomes') => void
  } = $props()

  const v = $derived(view.current)
  const fromValue = $derived(pickedValue !== undefined ? checkFromValue(picked, pickedValue) : null)

  function addCheck() {
    if (!fromValue) return
    const checks = v.Assert ?? []
    if (checks.includes(fromValue.line)) return void ui.toast(`${fromValue.line} is already an assertion.`)
    RequestService.SetAssert(view.node, [...checks, fromValue.line])
    markCheckAdded()
    ui.toast(`Assertion added: ${fromValue.line}`)
    onadded?.('checks')
  }

  // The rows SetOutcomes takes: the written list, or the defaults when none is written (the Outcomes section's rule).
  const DEFAULTS = [
    { Name: 'success', When: '', Disabled: false, Color: 'green', Description: '' },
    { Name: 'failure', When: '', Disabled: false, Color: 'red', Description: '' },
  ]
  const rows = () => (v.Outcomes?.length ? v.Outcomes : DEFAULTS).map((o) => ({ Name: o.Name, When: o.When ?? '', Disabled: !!o.Disabled, Color: o.Color ?? '', Description: o.Description ?? '' }))

  function addOutcome() {
    if (!fromValue) return
    const rule = fromValue.line
    const path = picked
    ui.prompt({
      title: 'Outcome from this value',
      label: `Name of the outcome that holds when ${rule}`,
      initial: outcomeNameFrom(path),
      done: async (name) => {
        const problem = outcomeNameProblem(name) || (rows().some((o) => o.Name === name) ? 'Already used' : '')
        if (problem) throw new Error(problem)
        try {
          await RequestService.SetOutcomes(view.node, [{ Name: name, When: rule, Disabled: false, Color: 'sky', Description: '' }, ...rows()])
        } catch (e) {
          throw new Error(errorText(e))
        }
        onadded?.('outcomes')
        ui.toast(`Outcome ${name} added. A flow reaches it from an arrow on the card.`)
      },
    })
  }

  // The less used actions, in one menu.
  let moreAt = $state<MenuAt | null>(null)
  const moreItems = $derived.by<MenuItem[]>(() => {
    const path = picked
    const items: MenuItem[] = [{ label: 'Copy path', onselect: () => void copy(path, path) }]
    if (pickedValue !== undefined) {
      const shown = describeValue(pickedValue)
      items.push({ label: 'Copy value', onselect: () => void copy(shown.text, 'the value') })
      if (shown.pretty) items.push({ label: 'Copy value, laid out', onselect: () => void copy(shown.pretty, 'the value, laid out') })
    }
    if (onignore) items.push({ label: 'Ignore in comparisons', title: 'Leave this field out of the marks: for an id or a time that changes on every send', separated: true, onselect: () => onignore(path) })
    return items
  })
</script>

<div class="pick pop-in" role="group" aria-label="What to do with {picked}">
  <div class="bar">
    <Button small variant="ghost" title={fromValue ? `Add the assertion ${fromValue.line}` : 'Only a value of a JSON body can be asserted on'} disabled={!fromValue} onclick={addCheck}>Assert</Button>
    <span class="sep" aria-hidden="true"></span>
    <Button small variant="ghost" title="Take this value into a variable" disabled={!onextract} onclick={() => onextract?.()}>Extract…</Button>
    <span class="sep" aria-hidden="true"></span>
    <Button small variant="ghost" title="Add an outcome that holds when the value is what it is now" disabled={!fromValue} onclick={addOutcome}>Outcome…</Button>
    <span class="sep" aria-hidden="true"></span>
    <Button small variant="ghost" aria-haspopup="menu" aria-expanded={!!moreAt} aria-label="More for {picked}" title="Copy the path or the value, or leave it out of the comparison" onclick={(e) => (moreAt = moreAt ? null : anchorAt((e.currentTarget as HTMLElement).getBoundingClientRect()))}><Icon name="more" size="sm" /></Button>
  </div>
  {#if moreAt}<Menu at={moreAt} minWidth={190} label="More for the picked value" items={moreItems} onclose={() => (moreAt = null)} />{/if}
</div>

<style>
  .pick { padding: var(--sp-1) 0 var(--sp-1-5) calc(var(--sp-5) + var(--sp-0-5)); font: var(--fs-sm) var(--font, system-ui); -webkit-user-select: none; user-select: none; }
  /* One joined control, not three loose buttons: the actions share a box and are told apart by hairlines. */
  .bar { display: inline-flex; align-items: center; max-width: 100%; padding: var(--sp-0-5); background: var(--raised); border-radius: var(--r-md); box-shadow: inset 0 0 0 1px var(--line); }
  .bar :global(button) { color: var(--text); font-weight: var(--fw-strong); }
  .bar :global(button:hover:not(:disabled)) { color: var(--accent); }
  .bar :global(button:disabled) { color: var(--muted); }
  .sep { align-self: stretch; width: 1px; margin: var(--sp-1-5) 1px; background: var(--line); }
</style>
