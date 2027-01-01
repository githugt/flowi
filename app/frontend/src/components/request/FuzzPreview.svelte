<script lang="ts">
  // Step two of the Fuzz tab: what would be sent, before anything is. Each line is one bad body: the place that is wrong in it
  // and what is put there. The lines past the count are shown dimmed, so what the count cuts off is plain.
  import { sendSummary } from '$lib/request/fuzz'
  import type { FuzzPlan } from '$lib/app/types'
  import Button from '../ui/Button.svelte'

  let { plan, count, planning }: { plan: FuzzPlan; count: number; planning: boolean } = $props()
  const FIRST = 30
  let all = $state(false)
  const shown = $derived(all ? plan.cases : plan.cases.slice(0, FIRST))
  const cut = $derived(Math.min(count, plan.planned))
</script>

<section class="preview" aria-label="What would be sent" aria-busy={planning}>
  <h3>2. What would be sent</h3>
  {#if plan.problem}
    <p class="bad" role="alert">{plan.problem}</p>
  {:else}
    <p class="hint" aria-live="polite">{plan.planned} bad {plan.planned === 1 ? 'body' : 'bodies'} come from the places above, each with one thing wrong in one place. {sendSummary(plan, count)}</p>
    {#if plan.cases.length}
      <table>
        <caption class="sr">Bad bodies that would be sent, in order</caption>
        <thead><tr><th scope="col" class="n">#</th><th scope="col">Place</th><th scope="col">What is wrong</th><th scope="col">Put there</th></tr></thead>
        <tbody>
          {#each shown as c, i (c.name + i)}
            <tr class:past={i >= cut} class:mine={c.mine}>
              <td class="n">{i + 1}</td><th scope="row"><code>{c.path}</code></th><td>{c.what}</td><td><code>{c.shown}</code></td>
            </tr>
          {/each}
        </tbody>
      </table>
      {#if plan.cases.length > FIRST}
        <div><Button type="button" small onclick={() => (all = !all)}>{all ? 'Show fewer' : `Show all ${plan.cases.length}`}</Button></div>
      {/if}
      {#if plan.planned > plan.cases.length}<p class="hint">…and {plan.planned - plan.cases.length} more that are not listed.</p>{/if}
    {/if}
  {/if}
</section>

<style>
  .preview { display: flex; flex-direction: column; gap: var(--sp-2); }
  h3 { margin: 0; font-size: var(--fs-md); font-weight: var(--fw-strong); }
  .hint { margin: 0; color: var(--muted); font-size: var(--fs-sm); line-height: 1.45; }
  .bad { margin: 0; color: var(--fail-text); }
  table { border-collapse: collapse; width: 100%; font-size: var(--fs-sm); }
  th, td { padding: var(--sp-1) var(--sp-2); border-bottom: 1px solid var(--line); text-align: left; font-weight: normal; }
  thead th { color: var(--muted); }
  .n { text-align: right; font-variant-numeric: tabular-nums; color: var(--muted); }
  tr.past { opacity: 0.45; }
  tr.mine td:last-child code { color: var(--info-text); }
  td code { overflow-wrap: anywhere; }
  .sr { position: absolute; width: 1px; height: 1px; overflow: hidden; clip-path: inset(50%); }
</style>
