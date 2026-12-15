<script lang="ts">
  import Popover from '../ui/Popover.svelte'
  import { isEnter } from '$lib/keys/enterkey'
  // The popup that adds a step: a search over the kinds, each with a line saying what it is for. Type to
  // narrow, the arrow keys move, Enter adds the highlighted one, Escape closes. It only picks; the editor adds.
  import Icon from '../display/Icon.svelte'
  import { colourToken, typeIcon } from '$lib/canvas/card'
  import { filterSteps, groupSteps, nextIndex, stepAt } from '$lib/flow/popup'
  import type { StepChoice } from '$lib/app/types'

  let { steps, x, y, onpick, onclose }: { steps: StepChoice[]; x: number; y: number; onpick: (s: StepChoice) => void; onclose: () => void } = $props()

  let query = $state('')
  let at = $state(0)
  let search = $state<HTMLInputElement>()
  const shown = $derived(filterSteps(steps, query))
  const groups = $derived(groupSteps(shown))
  const flat = $derived(shown)

  $effect(() => {
    search?.focus()
  })
  $effect(() => {
    void query
    at = 0
  })

  function onkeydown(e: KeyboardEvent) {
    if (e.key === 'Escape') return onclose()
    if (e.key === 'ArrowDown' || e.key === 'ArrowUp') {
      e.preventDefault()
      at = nextIndex(at, e.key === 'ArrowDown' ? 1 : -1, flat.length)
    }
    if (isEnter(e)) {
      e.preventDefault()
      const s = stepAt(groups, at)
      if (s) onpick(s)
    }
  }

  const indexOf = (s: StepChoice) => flat.indexOf(s)
</script>

<svelte:window {onkeydown} />
<!-- A click anywhere outside closes it, as a menu does. -->
<Popover {x} {y} label="Add a step" height={440} maxHeight="430px" {onclose}>
  <input bind:this={search} bind:value={query} placeholder="Search steps" aria-label="Search steps" spellcheck="false" autocomplete="off" />
  <div class="list" role="listbox" aria-label="Steps">
    {#each groups as g (g.name)}
      <h4>{g.name}</h4>
      {#each g.items as s (s.name)}
        {@const i = indexOf(s)}
        <button class="item" class:on={i === at} role="option" aria-selected={i === at} onpointermove={() => (at = i)} onclick={() => onpick(s)}>
          <span class="tile" style:background={`var(${colourToken(s.type)})`}><Icon name={typeIcon(s.type)} size="lg" /></span>
          <span class="text"><span class="name">{s.name}</span><span class="desc">{s.description}</span><span class="type" title="How this step is written in the flow file">type: {s.type}</span></span>
        </button>
      {/each}
    {:else}
      <p class="none">No step matches “{query}”.</p>
    {/each}
  </div>
</Popover>

<style>
  input { padding: var(--sp-2) var(--sp-2-5); }
  input:focus { border-color: var(--accent); }
  .list { overflow: auto; display: flex; flex-direction: column; gap: var(--sp-0-5); }
  h4 { margin: var(--sp-2) var(--sp-1) var(--sp-0-5); color: var(--muted); font-size: var(--fs-xs); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  .item { display: flex; align-items: center; gap: var(--sp-2-5); text-align: left; background: transparent; color: var(--text); border: 0; border-radius: var(--r-lg); padding: var(--sp-1-5) var(--sp-2); font: inherit; }
  .item.on { background: var(--tint-hover); }
  .tile { flex: none; width: 30px; height: 30px; border-radius: var(--r-md); display: grid; place-items: center; color: var(--text); }
  .text { display: flex; flex-direction: column; min-width: 0; }
  .name { font-weight: var(--fw-strong); font-size: var(--fs-md); }
  .desc { color: var(--muted); font-size: var(--fs-sm); }
  .type { color: var(--muted); font-size: var(--fs-sm); font-family: var(--mono); opacity: 0.8; }
  .none { color: var(--muted); margin: var(--sp-2) var(--sp-1); }
</style>
