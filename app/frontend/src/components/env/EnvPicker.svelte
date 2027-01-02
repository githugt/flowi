<script lang="ts">
  // The environment chip's panel: each environment with its colour (the one the window is tinted with when it is in use),
  // the one in use ticked, the one this collection is pinned to marked DEFAULT, and under the pointer the ways to open it
  // or pin it. Unpinning is one step further (under "…") so a click meant for another row cannot undo it.
  // Before: a plain menu of names: no colours, no way to open an environment from the list, and nothing to say which one a
  // collection is for. New, Manage and Compare are in the tick's column, as the environments are.
  import Popover from '../ui/Popover.svelte'
  import Icon from '../display/Icon.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import Button from '../ui/Button.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import { envSwatch } from '$lib/env/envcolours'

  interface Props {
    x: number
    y: number
    names: string[]
    /** Which APIs each environment is for, by name; none for one that serves them all. */
    serves?: Record<string, string>
    colours: Record<string, string | undefined>
    selected: string
    /** The environment the open collection is pinned to; '' when it has none. */
    pinned: string
    /** The open collection, by name; '' when no tab belongs to one (then nothing can be pinned). */
    collection: string
    onselect: (name: string) => void
    onopen: (name: string) => void
    onpin: (name: string) => void
    onunpin: () => void
    onnew: () => void
    onmanage: () => void
    oncompare: () => void
    onclose: () => void
  }
  let { x, y, names, serves = {}, colours, selected, pinned, collection, onselect, onopen, onpin, onunpin, onnew, onmanage, oncompare, onclose }: Props = $props()

  // A long list gets a field to narrow it; a short one stays a list.
  const SEARCH_FROM = 8
  let query = $state('')
  let more = $state('')
  const shown = $derived(names.filter((n) => !query.trim() || n.toLowerCase().includes(query.trim().toLowerCase())))
  const lost = $derived(!!pinned && !names.includes(pinned))

  function pick(name: string) {
    onclose()
    onselect(name)
  }
  function then(run: () => void) {
    onclose()
    run()
  }
  function keys(e: KeyboardEvent) {
    if (e.key !== 'ArrowDown' && e.key !== 'ArrowUp' && e.key !== 'Home' && e.key !== 'End') return
    const rows = [...(e.currentTarget as HTMLElement).querySelectorAll<HTMLElement>('.pick, .tool')]
    if (!rows.length) return
    const i = rows.indexOf(document.activeElement as HTMLElement)
    const to = e.key === 'Home' ? 0 : e.key === 'End' ? rows.length - 1 : e.key === 'ArrowDown' ? (i + 1) % rows.length : (i - 1 + rows.length) % rows.length
    rows[to].focus()
    e.preventDefault()
  }
</script>

{#snippet dot(name: string)}
  {@const swatch = envSwatch(colours[name])}
  <span class="dot" class:none={!name} style:--env={swatch} aria-hidden="true"></span>
{/snippet}

<Popover {x} {y} end flush width={300} height={360} maxHeight="560px" label="Environments" {onclose}>
  <!-- svelte-ignore a11y_no_noninteractive_element_interactions -->
  <div class="panel" role="presentation" onkeydown={keys}>
    {#if names.length >= SEARCH_FROM}
      <div class="find"><TextInput bind:value={query} placeholder="Search environments" label="Search environments" /></div>
    {/if}
    <div class="list" role="menu" aria-label="Environments">
      {#if !query.trim()}
        <div class="row" class:on={!selected}>
          <button class="pick" role="menuitemradio" aria-checked={!selected} onclick={() => pick('')}>
            <span class="tick" aria-hidden="true">{!selected ? '✓' : ''}</span>{@render dot('')}<span class="name">No environment</span>
          </button>
        </div>
      {/if}
      {#each shown as name (name)}
        <div class="row" class:on={name === selected}>
          <button class="pick" role="menuitemradio" aria-checked={name === selected} onclick={() => pick(name)}>
            <span class="tick" aria-hidden="true">{name === selected ? '✓' : ''}</span>{@render dot(name)}<span class="name">{name}</span>
            {#if serves[name]}<span class="for" title="The collections that use its variables">{serves[name]}</span>{/if}
            {#if name === pinned}<span class="chip" title="The environment {collection} opens with">Default</span>{/if}
          </button>
          <span class="acts">
            <IconButton icon="open" label="Open environment" hint="Open {name}" onclick={() => then(() => onopen(name))} />
            {#if name === pinned}
              <IconButton icon="more" label="More" hint="More for the pinned environment" aria-expanded={more === name} onclick={() => (more = more === name ? '' : name)} />
            {:else if collection}
              <IconButton icon="pin" label="Pin to {collection}" hint="Pin to {collection}: it is the one used whenever {collection} is opened" onclick={() => then(() => onpin(name))} />
            {/if}
          </span>
        </div>
        {#if more === name}
          <div class="sub">
            <span>Pinned to {collection}</span>
            <Button small danger onclick={() => then(onunpin)}>Unpin</Button>
          </div>
        {/if}
      {:else}
        <p class="empty">No environment is called “{query.trim()}”.</p>
      {/each}
      {#if lost}
        <div class="sub warn" role="note">
          <span>{collection} is pinned to “{pinned}”, which does not exist.</span>
          <Button small onclick={() => then(onunpin)}>Unpin</Button>
        </div>
      {/if}
    </div>
    <div class="foot" role="menu" aria-label="More">
      <button class="tool" role="menuitem" onclick={() => then(onnew)}><span class="ico"><Icon name="plus" size="md" /></span>New environment…</button>
      <button class="tool" role="menuitem" onclick={() => then(onmanage)}><span class="ico"><Icon name="settings" size="md" /></span>Manage environments…</button>
      <button class="tool" role="menuitem" onclick={() => then(oncompare)}><span class="ico"><Icon name="compare" size="md" /></span>Compare environments…</button>
    </div>
  </div>
</Popover>

<style>
  .panel { display: flex; flex-direction: column; min-height: 0; }
  .find { padding: var(--sp-2) var(--sp-2) var(--sp-1); }
  .list { display: flex; flex-direction: column; padding: var(--sp-1); overflow: auto; min-height: 0; }
  .row { display: flex; align-items: center; border-radius: var(--r-sm); }
  .row:hover, .row:focus-within { background: var(--tint-sel); }
  .pick, .tool { display: flex; align-items: center; gap: var(--sp-2); flex: 1; min-width: 0; background: none; border: 0; border-radius: var(--r-sm); color: var(--text); font: inherit; text-align: left; padding: var(--sp-1-5) var(--sp-2); }
  .row.on .name { color: var(--accent); }
  .tick { flex: none; width: 1em; color: var(--accent); }
  .dot { flex: none; width: 9px; height: 9px; border-radius: 50%; background: var(--env, var(--muted)); }
  .dot.none { background: none; box-shadow: inset 0 0 0 1.5px var(--muted); }
  .name { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .for { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--muted); font-size: var(--fs-sm); }
  .chip { flex: none; margin-left: auto; padding: 0 var(--sp-1-5); border-radius: var(--r-pill); background: var(--tint-sel); color: var(--muted); font-size: var(--fs-xs); letter-spacing: 0.04em; text-transform: uppercase; }
  /* The ways to open or pin appear under the pointer or the keyboard, so a long list is not a column of icons. */
  .acts { display: flex; flex: none; gap: var(--sp-0-5); padding-right: var(--sp-1); opacity: 0; }
  .row:hover .acts, .row:focus-within .acts { opacity: 1; }
  .sub { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-2); margin: 0 var(--sp-1) var(--sp-1) calc(var(--sp-6) + var(--sp-1-5)); padding: var(--sp-1) var(--sp-1-5); border-radius: var(--r-sm); background: var(--tint-hover); color: var(--muted); font-size: var(--fs-sm); }
  .sub.warn { margin-left: var(--sp-1); color: var(--warn); }
  .empty { margin: var(--sp-2); color: var(--muted); }
  .foot { display: flex; flex-direction: column; padding: var(--sp-1); border-top: 1px solid var(--line); }
  .tool:hover, .tool:focus-visible, .pick:focus-visible { background: var(--tint-sel); }
  /* Same column as the tick of the environments above, so the icons line up with them. */
  .ico { flex: none; display: inline-grid; place-items: center; width: calc(1em + 9px + 8px); color: var(--muted); }
</style>
