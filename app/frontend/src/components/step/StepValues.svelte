<script lang="ts">
  // What a step took from other steps and passed on to them, with what the last run made each value. The canvas draws
  // the same links as dotted lines under the cards.
  import Button from '../ui/Button.svelte'
  import type { ValueChip } from '$lib/app/types'

  let { takes, gives, onselect }: { takes: ValueChip[]; gives: ValueChip[]; onselect: (step: string) => void } = $props()
  const groups = $derived([
    { title: 'Took', word: 'from', rows: takes },
    { title: 'Passed on', word: 'to', rows: gives },
  ])
</script>

{#each groups as g (g.title)}
  <h5>{g.title}</h5>
  {#each g.rows as v (v.name + v.step)}
    <div class="value">
      <div class="top"><code>{v.name}</code><Button small variant="link" title="Select {v.step}" onclick={() => onselect(v.step)}>{g.word} {v.step}</Button></div>
      <div class="is">{v.known ? v.value : 'not made yet'}</div>
    </div>
  {:else}
    <p>Nothing.</p>
  {/each}
{/each}

<style>
  h5 { margin: var(--sp-2) 0 var(--sp-1); color: var(--muted); font-size: var(--fs-xs); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  .value { border: 1px solid var(--line); border-radius: var(--r-md); padding: var(--sp-1) var(--sp-2); margin-bottom: var(--sp-1); font-size: var(--fs-sm); }
  .top { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-2); }
  .is { color: var(--muted); font-family: var(--mono); word-break: break-all; -webkit-user-select: text; user-select: text; }
  p { margin: 0; color: var(--muted); font-size: var(--fs-sm); }
</style>
