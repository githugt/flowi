<script lang="ts">
  // The card of the row the pointer rests on (lib/hovercard): what it is and where it lives, what it talks to, what it
  // says about itself, its status and tags, and what is wrong with it, with the code and what to do. It sits beside the
  // sidebar, level with the row, kept inside the window. It stays while the pointer moves from the row onto it (and
  // while it is on it), goes with Escape, and is the row's description for a screen reader. It stands beside the sidebar,
  // so it never covers the next row.
  // Before: the pointer passed through it, it vanished as the pointer moved toward it, and nothing pointed to it.
  import { portal } from '$lib/ui/portal'
  import { CARD_ID, hover } from '$lib/tree/hovercard.svelte'
  import Verb from './Verb.svelte'
  import Severity from './Severity.svelte'

  const WIDTH = 320
  const EDGE = 8
  let drawn = $state(0)
  const card = $derived(hover.card)
  const left = $derived(Math.max(EDGE, Math.min(hover.anchor.x, window.innerWidth - WIDTH - EDGE)))
  const top = $derived(Math.max(EDGE, Math.min(hover.anchor.top, window.innerHeight - drawn - EDGE)))
</script>

<svelte:window onkeydowncapture={(e) => { if (e.key === 'Escape' && hover.card) hover.leave() }} onblur={() => hover.leave()} />

{#if card}
  <div class="card pop-in" id={CARD_ID} use:portal role="tooltip" onpointerenter={() => hover.hold()} onpointerleave={() => hover.leave()} bind:offsetHeight={drawn} style:left="{left}px" style:top="{top}px" style:width="{WIDTH}px">
    <div class="head">
      {#if card.verb}<Verb verb={card.verb} short compact />{/if}
      <strong class="title">{card.title}</strong>
    </div>
    <div class="kind">{card.kind}{#if card.where}{" · "}{card.where}{/if}</div>
    {#if card.target}
      <div class="target"><span class="k">{card.targetLabel}</span><code>{card.target}</code></div>
    {/if}
    {#if card.description}<p class="desc">{card.description}</p>{/if}
    {#if card.facts.length}
      <dl>
        {#each card.facts as f (f.label)}<dt>{f.label}</dt><dd>{f.value}</dd>{/each}
      </dl>
    {/if}
    {#if card.problems.length}
      <ul class="problems" aria-label="Problems">
        {#each card.problems as p, i (i)}
          <li class={p.severity}>
            <span class="mark"><Severity severity={p.severity} /></span>
            <span class="what">{p.message}{#if p.code}<span class="meta"><code>{p.code}</code></span>{/if}{#if p.hint}<span class="hint">{p.hint}</span>{/if}</span>
          </li>
        {/each}
        {#if card.moreProblems}<li class="more">and {card.moreProblems} more in the Problems panel</li>{/if}
      </ul>
    {/if}
  </div>
{/if}

<style>
  .card {
    position: fixed; z-index: var(--z-top); box-sizing: border-box; max-height: calc(100vh - 16px); overflow: hidden;
    display: flex; flex-direction: column; gap: var(--sp-1-5); padding: var(--sp-2-5) var(--sp-3);
    background: var(--raised); color: var(--text); border: 1px solid var(--line); border-radius: var(--r-lg); box-shadow: var(--shadow);
    font-size: var(--fs-sm); line-height: 1.4;
  }
  .head { display: flex; align-items: center; gap: var(--sp-2); min-width: 0; }
  .title { font-size: var(--fs-md); overflow-wrap: anywhere; }
  .kind { color: var(--muted); font-size: var(--fs-sm); }
  .target { display: flex; flex-direction: column; gap: var(--sp-0-5); }
  .k { color: var(--muted); font-size: var(--fs-sm); }
  code { font-family: var(--mono); font-size: var(--fs-sm); overflow-wrap: anywhere; }
  .desc { margin: 0; color: var(--text); overflow-wrap: anywhere; }
  dl { display: grid; grid-template-columns: max-content 1fr; gap: var(--sp-0-5) var(--sp-2-5); margin: 0; }
  dt { color: var(--muted); }
  dd { margin: 0; overflow-wrap: anywhere; }
  .problems { list-style: none; margin: var(--sp-0-5) 0 0; padding: var(--sp-1-5) 0 0; border-top: 1px solid var(--line); display: flex; flex-direction: column; gap: var(--sp-1-5); }
  .problems li { display: flex; gap: var(--sp-1-5); align-items: flex-start; }
  .problems .mark { flex: none; display: inline-flex; margin-top: 1px; font-size: var(--fs-sm); }
  .what { min-width: 0; }
  .meta { display: block; color: var(--muted); }
  .hint { display: block; color: var(--muted); font-size: var(--fs-sm); }
  .more { color: var(--muted); font-size: var(--fs-sm); padding-left: var(--sp-5); }
</style>
