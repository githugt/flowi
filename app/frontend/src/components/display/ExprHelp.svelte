<script lang="ts" module>
  // One help panel is open at a time: opening a second one closes the first, since both stay open until closed.
  let shut: (() => void) | undefined
</script>

<script lang="ts">
  // A "?" that opens what an expression field can read: the names, the
  // operators and functions, and examples. What it shows depends on where the
  // field is (a flow step, a request, a message request, an "only if" filter).
  // The panel is read while the person writes, so with a field to write in (in the ?'s pane, after it) it does not cover
  // the field and does not close when the page behind it is used: it opens on the side of the window the ? is not on and
  // stays until the ✕, Escape or the ? again. With no field (an empty list with only an Add button), there is nothing to
  // keep in view: it opens under the ? and closes at a press elsewhere, as a popover does. It has a
  // search box that looks in all three lists. A name or an example is a chip: a click copies it and says so on the spot.
  // Before: it opened under the ? over the very field it was about, closed at the first click elsewhere, stacked each
  // entry as a grey bar with its name centred, and its "Copy" tooltip covered the words of the entry under it.
  import { onDestroy, tick, type Snippet } from 'svelte'
  import Popover from '../ui/Popover.svelte'
  import { copy } from '$lib/ui/clip'
  import Button from '../ui/Button.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import SearchField from '../ui/SearchField.svelte'
  import Icon from './Icon.svelte'
  import HelpButton from './HelpButton.svelte'
  import Tabs from '../ui/Tabs.svelte'
  import { SystemService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { ExprHelpView } from '$lib/app/types'
  import { fieldBelow } from '$lib/expr/fieldnear'
  import { HELP_TABS, searchExamples, searchHelp, type HelpRow, type HelpTab } from '$lib/expr/helpsearch'

  /** `about` says what the thing being written is for, above the help with the expression itself. */
  let { context, about }: { context: string; about?: Snippet } = $props()

  const WIDTH = 420
  // Under this the window has no side to spare for a panel this wide, so it opens under the ? instead.
  const ROOMY = 900
  // Docked, it starts below the request bar (the address and Send) and the tab strip, so it covers neither.
  const DOCK_TOP = 132

  let open = $state(false)
  // Docked beside the window (a field to write in is in view) or under the ? (nothing to write in, so nothing to keep in view).
  let docked = $state(false)
  let help = $state<ExprHelpView | null>(null)
  let tab = $state<HelpTab>('names')
  let query = $state('')
  let at = $state({ x: 0, y: 0 })
  let opener = $state<HTMLButtonElement>()
  let searchEl = $state<HTMLInputElement>()
  // The chip just copied, so it can say "Copied" itself.
  let copied = $state('')
  let timer: ReturnType<typeof setTimeout> | undefined

  const mine = () => (open = false)

  async function toggle(e: MouseEvent) {
    e.preventDefault()
    if (open) return close()
    // Read before the await: the event's currentTarget is gone once the handler has returned.
    const from = e.currentTarget as HTMLElement
    const r = from.getBoundingClientRect()
    const beside = window.innerWidth >= ROOMY && fieldBelow(from)
    help = await SystemService.ExpressionHelp(context)
    tab = 'names'
    query = ''
    docked = beside
    at = docked ? { x: r.left < window.innerWidth / 2 ? window.innerWidth - WIDTH - 12 : 12, y: DOCK_TOP } : { x: r.left, y: r.bottom }
    shut?.()
    shut = mine
    open = true
    await tick()
    searchEl?.focus()
  }
  // Escape, the ✕ and the ? itself all land here; the focus goes back to the ? that opened it.
  function close() {
    open = false
    if (shut === mine) shut = undefined
    opener?.focus()
  }
  onDestroy(() => {
    clearTimeout(timer)
    if (shut === mine) shut = undefined
  })

  // Escape in the search box first clears what was typed, and only then closes the panel.
  function searchKeys(e: KeyboardEvent) {
    if (e.key === 'Escape' && query) {
      e.preventDefault()
      query = ''
    }
  }

  async function take(key: string, text: string) {
    if (!(await copy(text, text, '', true))) return
    copied = key
    clearTimeout(timer)
    timer = setTimeout(() => (copied = ''), 1200)
  }

  const searching = $derived(query.trim() !== '')
  const found = $derived(help && searching ? searchHelp(help, query) : [])
  const examples = $derived(help ? (searching ? searchExamples(help.examples, query) : help.examples) : [])
  const rows = $derived(help ? help[tab] : [])
</script>

<span class="ask"><HelpButton bind:el={opener} label="Help with this expression" title="What can I write here?" aria-haspopup="dialog" aria-expanded={open} onclick={toggle} /></span>

{#snippet chip(text: string, key: string, kind: 'name' | 'ex')}
  <span class="chipwrap">
    {#if copied === key}<span class="said"><Icon name="check" size="xs" /> Copied</span>{/if}
    <Button small variant="ghost" aria-label={`Copy ${text}`} onclick={() => take(key, text)}><code class={kind}>{text}</code></Button>
  </span>
{/snippet}

{#snippet entry(r: HelpRow, key: string)}
  <div class="row">
    <div class="line">
      {@render chip(r.name, `${key}:name`, 'name')}
      {#if r.example}<span class="exat">{@render chip(r.example, `${key}:ex`, 'ex')}</span>{/if}
    </div>
    <p class="what">{r.what}</p>
  </div>
{/snippet}

{#if open && help}
  <Popover modeless={docked} x={at.x} y={at.y} width={WIDTH} height={560} maxHeight={docked ? 'min(calc(100vh - 220px), 760px)' : 'min(70vh, 560px)'} label={help.title} onclose={close}>
    <!-- svelte-ignore a11y_click_events_have_key_events, a11y_no_static_element_interactions -->
    <div class="help" onclick={(e) => e.stopPropagation()}>
      {#if about}<div class="about">{@render about()}</div>{/if}
      <div class="bar">
        <div class="top"><h4>{help.title}</h4><IconButton icon="close" label="Close the help" onclick={close} /></div>
        <p class="intro">{help.intro}</p>
        <SearchField small bind:value={query} bind:el={searchEl} label="Search the help" placeholder="Search names, functions and examples" onkeydown={searchKeys} />
        {#if !searching}
          <div class="tabbar"><Tabs label="What can be written" size="sm" items={HELP_TABS} active={tab} onpick={(id) => (tab = id as HelpTab)} /></div>
        {/if}
      </div>
      <div class="rows" aria-live="polite">
        {#if searching}
          {#each found as g (g.id)}
            <h5>{g.label}<span class="n num">{g.rows.length}</span></h5>
            {#each g.rows as r, i (`${g.id}:${i}`)}{@render entry(r, `${g.id}:${i}`)}{/each}
          {/each}
          {#if !found.length && !examples.length}<p class="none">Nothing here matches “{query.trim()}”.</p>{/if}
        {:else}
          {#each rows as r, i (`${tab}:${i}`)}{@render entry(r, `${tab}:${i}`)}{/each}
        {/if}
      </div>
      {#if examples.length}
        <h5>Examples</h5>
        <div class="examples">
          {#each examples as e, i (`ex:${i}`)}{@render chip(e, `example:${i}`, 'ex')}{/each}
        </div>
      {/if}
    </div>
  </Popover>
{/if}

<style>
  .about { font-size: var(--fs-sm); padding-bottom: var(--sp-2); margin-bottom: var(--sp-2); border-bottom: 1px solid var(--line); }
  .about :global(p) { margin: 0 0 var(--sp-2); }
  .ask { display: inline-flex; vertical-align: middle; margin-left: var(--sp-1-5); }
  .help { font-size: var(--fs-sm); color: var(--text); }
  /* The title, the search box and the tabs stay at the top while the entries scroll under them. */
  .bar { position: sticky; top: calc(var(--sp-3) * -1); margin: calc(var(--sp-3) * -1) calc(var(--sp-3) * -1) 0; padding: var(--sp-3) var(--sp-3) var(--sp-1); background: var(--raised); display: flex; flex-direction: column; gap: var(--sp-2); }
  .top { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-2); }
  h4 { margin: 0; font-size: var(--fs-md); }
  h5 { display: flex; align-items: baseline; gap: var(--sp-1-5); margin: var(--sp-2-5) 0 var(--sp-0-5); font-size: var(--fs-xs); color: var(--muted); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  .n { font-weight: var(--fw-normal); letter-spacing: 0; }
  .intro { margin: 0; color: var(--muted); line-height: 1.45; }
  .tabbar { margin-top: var(--sp-0-5); }
  .row { padding: var(--sp-1-5) 0; border-bottom: 1px solid color-mix(in srgb, var(--line) 50%, transparent); }
  .row:last-child { border-bottom: 0; }
  .line { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-0-5) var(--sp-2); }
  .exat { margin-left: auto; min-width: 0; }
  .chipwrap { display: inline-flex; align-items: center; gap: var(--sp-1-5); min-width: 0; }
  .chipwrap :global(button) { max-width: 100%; white-space: normal; text-align: left; }
  .said { display: inline-flex; align-items: center; gap: var(--sp-0-5); font-size: var(--fs-xs); font-weight: var(--fw-strong); color: var(--ok); }
  .name, .ex { font: var(--fs-sm) var(--mono); overflow-wrap: anywhere; }
  .name { color: var(--accent); }
  .ex { color: var(--muted); }
  .what { margin: 0; padding: 0 var(--sp-2-5); line-height: 1.4; }
  .none { color: var(--muted); margin: var(--sp-3) 0; text-align: center; }
  .examples { display: flex; flex-direction: column; align-items: flex-start; gap: var(--sp-0-5); }
</style>
