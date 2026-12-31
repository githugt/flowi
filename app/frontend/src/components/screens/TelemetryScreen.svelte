<script lang="ts">
  import { folding } from '$lib/ui/motion'
  import ScreenPage from '../display/ScreenPage.svelte'
  import { onMount } from 'svelte'
  import { WelcomeService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { live } from '$lib/app/live'
  import { LEVEL_CARDS } from '$lib/settings/telemetrycards'
  import { radiogroup } from '$lib/ui/radiogroup'

  interface TelemetryView {
    explanation: string
    level: string
    problem?: string
    previews: Record<string, string>
  }
  let view = $state<TelemetryView | null>(null)
  onMount(() =>
    live<TelemetryView>('telemetry', () => WelcomeService.Telemetry(), (v) => {
      view = v
    }),
  )
</script>

{#if view}
  <ScreenPage width={760} title="Usage reporting" sub="Off unless you turn it on. It never includes URLs, bodies, names, ids, file paths, variable values or secrets, and nothing ties a report to you. Reports are sent only when a telemetry endpoint is set.">
    <div class="levels" role="radiogroup" aria-label="Usage reporting level" use:radiogroup>
      {#each LEVEL_CARDS as c (c.id)}
        <div class="card" class:on={view.level === c.id}>
          <button class="pick" role="radio" aria-checked={view.level === c.id} onclick={() => WelcomeService.ChooseTelemetry(c.id)}>
            <strong>{c.label}</strong>
            <span class="sum">{c.summary}</span>
          </button>
          <details use:folding>
            <summary>Show exactly what is sent</summary>
            {#if view.previews[c.id]}<pre>{view.previews[c.id]}</pre>{:else}<p class="none">Nothing.</p>{/if}
          </details>
        </div>
      {/each}
    </div>
    {#if view.problem}<p class="err">{view.problem}</p>{/if}
  </ScreenPage>
{/if}

<style>
  .levels { display: flex; flex-direction: column; gap: var(--sp-2-5); margin: var(--sp-3) 0; }
  .card { border: 1px solid var(--line); border-radius: var(--r-lg); padding: var(--sp-1) var(--sp-3) var(--sp-2); }
  .card.on { border-color: var(--accent); background: var(--tint-sel); }
  .pick { display: flex; flex-direction: column; align-items: flex-start; gap: var(--sp-0-5); width: 100%; padding: var(--sp-2) 0 var(--sp-1); background: none; border: 0; color: var(--text); font: inherit; text-align: left; }
  .sum { color: var(--muted); font-size: var(--fs-sm); }
  summary { cursor: pointer; color: var(--muted); font-size: var(--fs-sm); }
  .none { color: var(--muted); margin: var(--sp-1-5) 0 0; }
  pre { background: var(--bg); border: 1px solid var(--line); border-radius: var(--r-lg); padding: var(--sp-2-5); font: var(--fs-sm) var(--mono); overflow: auto; -webkit-user-select: text; user-select: text; }
</style>
