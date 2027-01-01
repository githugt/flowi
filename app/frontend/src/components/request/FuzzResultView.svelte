<script lang="ts">
  // What a fuzz found: the headline, how the server answered, and each bad body that broke it. The Fuzz tab of a request and
  // the Fuzz way of running in the Run window both show it.
  import { fuzzHeadline, fuzzTone, statusCount } from '$lib/request/fuzz'
  import type { FuzzResult } from '$lib/app/types'

  let { result, quiet = false }: { result: FuzzResult; quiet?: boolean } = $props()
  const tone = $derived(fuzzTone(result))
</script>

{#if !quiet}<p class="headline {tone}">{fuzzHeadline(result)}</p>{/if}
{#if result.statuses.length}
  <p class="muted">The server answered: {result.statuses.map(statusCount).join(' · ')}</p>
{/if}
{#if result.failures.length}
  <ul class="failures" aria-label="Bad bodies that broke it">
    {#each result.failures as f (f.case)}
      <li><code>{f.case}</code><span class="why">{f.why}</span></li>
    {/each}
  </ul>
{/if}

<style>
  .muted { margin: 0; color: var(--muted); font-size: var(--fs-sm); }
  .headline { margin: var(--sp-2) 0 0; font-weight: var(--fw-strong); font-size: var(--fs-lg); }
  .headline.ok { color: var(--ok-text); }
  .headline.fail { color: var(--fail-text); }
  .failures { list-style: none; margin: var(--sp-2) 0 0; padding: 0; border: 1px solid var(--line); border-radius: var(--r-md); }
  .failures li { display: flex; gap: var(--sp-3); justify-content: space-between; padding: var(--sp-1-5) var(--sp-3); border-bottom: 1px solid var(--line); }
  .failures li:last-child { border-bottom: 0; }
  .why { color: var(--fail-text); font-size: var(--fs-sm); }
</style>
