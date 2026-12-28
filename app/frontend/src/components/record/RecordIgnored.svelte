<script lang="ts">
  // The calls that were left out, folded away until asked for: grouped by endpoint and reason, greyed, each with a way
  // to add it back in case a rule was too eager. A call Flowi cannot record (a WebSocket, a stream) says so and has none.
  import { folding } from '$lib/ui/motion'
  import Button from '../ui/Button.svelte'
  import Icon from '../display/Icon.svelte'
  import Verb from '../display/Verb.svelte'
  import { RecorderService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { RecIgnored } from '$lib/app/types'
  import { ignoredHeading, sameReason } from '$lib/run/recorder'

  let { groups, count, open = $bindable(false), id }: { groups: RecIgnored[]; count: number; open?: boolean; id: string } = $props()

  // The reasons that more than one group has: "Add all like this" is offered on those, once.
  const reasons = $derived(groups.filter((g) => g.canAdd).map((g) => g.reason))
  const many = (reason: string) => reasons.filter((r) => r === reason).length > 1

  const addBack = (g: RecIgnored) => (g.key ? RecorderService.Restore([g.key]) : RecorderService.Allow(g.calls))
</script>

<!-- A details element, so it folds with the keyboard and the screen reader says so, and animates unless animations are off. -->
<details class="ignored" {id} use:folding bind:open>
  <summary><Icon name="chevr" size="sm" /><span>{ignoredHeading(count)}</span></summary>
  {#if groups.length === 0}
    <p class="note">Nothing was left out. Calls that match a rule, requests you remove and calls Flowi cannot record are listed here.</p>
  {:else}
    <ul>
      {#each groups as g (g.reason + g.method + g.path)}
        <li class="row">
          <Verb verb={g.method} short compact />
          <code class="path">{g.path}</code>
          <span class="n">{g.calls.length > 1 ? `${g.calls.length} calls` : '1 call'}</span>
          <span class="why">{g.reason}</span>
          {#if g.canAdd}
            <Button small variant="ghost" title="Make a request of {g.calls.length > 1 ? 'these calls' : 'this call'}" onclick={() => addBack(g)}>Add</Button>
            {#if many(g.reason) && !g.key}<Button small variant="ghost" title="Add every call left out for “{g.reason}”" onclick={() => RecorderService.Allow(sameReason(groups, g.reason))}>Add all like this</Button>{/if}
          {/if}
        </li>
      {/each}
    </ul>
  {/if}
</details>

<style>
  .ignored { border-top: 1px solid var(--line); margin-top: var(--sp-2); }
  summary { display: flex; align-items: center; gap: var(--sp-1-5); padding: var(--sp-2) var(--sp-1); cursor: pointer; font-weight: var(--fw-strong); list-style: none; }
  summary::-webkit-details-marker { display: none; }
  summary:hover { color: var(--accent); }
  summary:focus-visible { outline: 2px solid var(--accent); outline-offset: 1px; border-radius: var(--r-sm); }
  details[open] > summary :global(svg) { transform: rotate(90deg); }
  .note { color: var(--muted); font-size: var(--fs-sm); margin: 0 0 var(--sp-2) var(--sp-1); }
  ul { list-style: none; margin: 0; padding: 0; }
  .row { display: flex; align-items: center; gap: var(--sp-3); padding: var(--sp-1) var(--sp-2); font-size: var(--fs-sm); opacity: 0.8; border-bottom: 1px solid var(--line); }
  .path { flex: 1 1 0; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; font-family: var(--mono); color: var(--muted); }
  .n { flex: none; color: var(--muted); }
  .why { flex: 0 1 28%; min-width: 6ch; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
</style>
