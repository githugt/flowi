<script lang="ts">
  import type { Snippet } from 'svelte'
  import Tabs from '../ui/Tabs.svelte'
  import IconButton from '../ui/IconButton.svelte'

  // What a flow says about its runs, under the canvas, one thing at a time: why the run failed, how long each step took,
  // and the past runs. It never takes more than a part of the height, so the steps stay in view.
  // Before: the three were stacked, and after a failed run the canvas was a sliver, or gone in a small window.
  let { why, timing, runs }: { why?: Snippet; timing?: Snippet; runs?: Snippet } = $props()

  const panels = $derived(
    [
      { id: 'why', label: 'Why it failed', body: why },
      { id: 'timing', label: 'Timing', body: timing },
      { id: 'runs', label: 'Past runs', body: runs },
    ].filter((p) => p.body),
  )
  // The tab the person picked, while it is there; else the first: a failure when there is one.
  let picked = $state('')
  const active = $derived(panels.find((p) => p.id === picked)?.id ?? panels[0]?.id ?? '')
  let shut = $state(false)

  // The notices at the foot of the window stand above this dock. Before: one covered the past runs as a flow opened.
  let height = $state(0)
  $effect(() => {
    if (!height) return
    const root = document.documentElement.style
    root.setProperty('--dock-h', `${height}px`)
    return () => root.removeProperty('--dock-h')
  })
</script>

{#if panels.length}
  <div class="dock" class:shut bind:offsetHeight={height}>
    <Tabs label="About the runs" size="sm" items={panels.map(({ id, label }) => ({ id, label }))} active={shut ? null : active} onpick={(id) => ((picked = id), (shut = false))}>
      <IconButton icon={shut ? 'chevu' : 'chevd'} size="xs" label={shut ? 'Show the run panel' : 'Hide the run panel'} onclick={() => (shut = !shut)} />
    </Tabs>
    <!-- All stay mounted, so a failed step that was picked is still picked after a look at the timing. -->
    {#each panels as p (p.id)}
      <div class="body" role="tabpanel" aria-label={p.label} hidden={shut || p.id !== active}>{@render p.body?.()}</div>
    {/each}
  </div>
{/if}

<style>
  .dock { flex: 0 1 auto; min-height: 120px; max-height: min(42%, 320px); display: flex; flex-direction: column; border-top: 1px solid var(--line); background: var(--panel); }
  .dock.shut { min-height: 0; flex: none; }
  .body { flex: 0 1 auto; min-height: 0; overflow: auto; }
  .body[hidden] { display: none; }
  /* The panels drew their own rule and their own height limit when they were stacked; here the dock does both. */
  .body > :global(section) { border-top: 0; max-height: none; }
</style>
