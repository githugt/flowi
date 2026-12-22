<script lang="ts">
  // One saved run, step by step on its own clock. A long flow shows only what matters until all are asked for.
  import { onMount } from 'svelte'
  import Button from '../ui/Button.svelte'
  import Skeleton from '../display/Skeleton.svelte'
  import { FlowService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { errorText } from '$lib/app/errors'
  import type { SavedTimeline } from '$lib/app/types'

  let { node, run }: { node: string; run: string } = $props()
  let timeline = $state<SavedTimeline | null>(null)
  let problem = $state('')
  let all = $state(false)

  onMount(() => {
    FlowService.RunTimelineOf(node, run)
      .then((t) => (timeline = t))
      .catch((e) => (problem = errorText(e)))
  })

  const folds = $derived(!!timeline?.short?.length)
  const lines = $derived((folds && !all ? timeline?.short : timeline?.steps) ?? [])
</script>

{#if problem}
  <p class="err">{problem}</p>
{:else if !timeline}
  <Skeleton rows={3} label="Reading the run" />
{:else}
  <div class="steps">
    {#each lines as s, i (i)}
      {#if s.gap}
        <span class="gap">{s.gap} more</span>
      {:else}
        <span class="name" class:failed={s.failed} class:idle={s.notRun} title={s.name}>{s.name}</span>
        <span class="lane">{#if !s.notRun && s.took}<i class:failed={s.failed} style:left="{s.left * 100}%" style:width="{s.width * 100}%"></i>{/if}</span>
        <span class="took">{s.notRun ? 'not run' : s.took}</span>
      {/if}
    {/each}
  </div>
  {#if folds}
    <Button small variant="link" aria-expanded={all} onclick={() => (all = !all)}>{all ? 'Show only what matters' : `Show all ${timeline.steps?.length} steps`}</Button>
  {/if}
{/if}

<style>
  .steps { display: grid; grid-template-columns: minmax(0, 2fr) minmax(0, 3fr) auto; gap: var(--sp-0-5) var(--sp-2); align-items: center; margin: var(--sp-1-5) 0; font-size: var(--fs-sm); }
  .name { overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  .name.failed { color: var(--fail-text); }
  .name.idle, .took { color: var(--muted); }
  .took { text-align: right; }
  .lane { position: relative; height: var(--sp-2); }
  .lane i { position: absolute; top: 0; bottom: 0; min-width: 3px; border-radius: var(--r-sm); background: var(--ok); transform-origin: left; animation: grow-x var(--t-slow) var(--ease-out); }
  .lane i.failed { background: var(--fail); }
  .gap { grid-column: 1 / -1; text-align: center; color: var(--muted); border-top: 1px dashed var(--line); }
  .err { color: var(--fail-text); font-size: var(--fs-sm); }
</style>
