<script lang="ts">
  import { untrack } from 'svelte'
  import Button from '../ui/Button.svelte'
  import Select from '../ui/Select.svelte'
  import Verb from '../display/Verb.svelte'
  // Suggestions: what the request to reach needs sent before it, in order, and the flows of the collection that already
  // do it. It is closed until asked for, and it stays a small panel above the list: the list is what the window is for.
  // Go works the steps out with the chain builder's plan (RunnerService.Suggest); using them puts them in the list, nothing
  // is written until the list is kept as a flow.
  import { RunnerService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { errorText } from '$lib/app/errors'
  import { plural } from '$lib/format/plural'
  import type { RunnerSuggestions, RunWindow } from '$lib/run/runner'

  let { view, act, initial = '' }: { view: RunWindow; act: (p: Promise<unknown>) => Promise<void>; initial?: string } = $props()

  let found = $state<RunnerSuggestions | null>(null)
  let failed = $state('')
  let goal = $state('')
  let latest = 0

  // Asked again when the goal changes or the list does (a step used moves from "needed" to "in your list"); an answer that
  // arrives after a newer ask is dropped.
  async function ask(g: string) {
    const mine = ++latest
    try {
      const s = (await RunnerService.Suggest(g))
      if (mine !== latest) return
      found = s
      goal = s.goal
      failed = ''
    } catch (e) {
      if (mine === latest) failed = errorText(e)
    }
  }
  const missing = $derived(found ? found.needs.filter((n) => !n.in).length : 0)
  $effect(() => {
    void view.rev
    untrack(() => void ask(goal || initial))
  })
</script>

<section class="sug" aria-label="Suggestions">
  {#if failed}<p class="fail" role="alert">{failed}</p>{/if}
  {#if found}
    <label class="goal"><span>To reach</span>
      <Select size="sm" fill label="Request to reach" value={goal} onchange={(e) => void ask(e.currentTarget.value)}>
        {#if !goal}<option value="">Choose a request…</option>{/if}
        {#each found.goals as g (g.path)}<option value={g.path}>{g.name}</option>{/each}
      </Select>
    </label>
    {#if found.note}<p class="muted fine">{found.note}</p>{/if}
    {#if found.needs.length}
      <p class="lb">Steps it needs, in order</p>
      <ol class="needs">
        {#each found.needs as n (n.path)}
          <li><Verb verb={n.verb || 'GET'} compact /><span class="nm">{n.name}</span><span class="role">{n.role}</span>{#if n.in}<span class="in">in your list</span>{/if}</li>
        {/each}
      </ol>
      <div class="acts">
        <Button type="button" small disabled={found.done} onclick={() => act(RunnerService.UseSuggestion(goal))}>{found.done ? 'Already in your list' : `Use ${plural(found.needs.length, 'step')}${missing < found.needs.length ? ' in this order' : ''}`}</Button>
      </div>
    {/if}
    {#if found.flows.length}
      <p class="lb">Flows that already reach it</p>
      <ul class="flows">
        {#each found.flows as f (f.node)}
          <li><span class="nm">{f.name}</span><span class="role">{plural(f.steps, 'step')}</span><Button type="button" small variant="ghost" title="Replace the list with this flow, with its own order and settings" onclick={() => act(RunnerService.OpenFlow(f.node))}>Run this flow</Button></li>
        {/each}
      </ul>
    {/if}
  {:else if !failed}
    <p class="muted fine" role="status">Looking…</p>
  {/if}
</section>

<style>
  .sug { flex: none; max-height: min(260px, 38%); overflow: auto; margin: 0 var(--sp-4) var(--sp-2); padding: var(--sp-2-5) var(--sp-3); border: 1px solid var(--line); border-radius: var(--r-lg); background: var(--panel); display: flex; flex-direction: column; gap: var(--sp-1-5); box-sizing: border-box; }
  .goal { display: flex; align-items: center; gap: var(--sp-2); color: var(--muted); font-size: var(--fs-sm); }
  .goal :global(select) { flex: 1; min-width: 0; }
  .lb { margin: var(--sp-1) 0 0; color: var(--muted); font-size: var(--fs-xs); letter-spacing: var(--ls-caps); text-transform: uppercase; }
  .needs, .flows { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; gap: var(--sp-1); font-size: var(--fs-sm); }
  .needs li, .flows li { display: flex; align-items: center; gap: var(--sp-2); min-width: 0; }
  .nm { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; flex: 0 1 auto; }
  .role { color: var(--muted); font-size: var(--fs-sm); flex: 1; white-space: nowrap; }
  .in { color: var(--ok); font-size: var(--fs-sm); white-space: nowrap; }
  .acts { display: flex; gap: var(--sp-2); }
  .fine { font-size: var(--fs-sm); margin: 0; }
  .fail { margin: 0; color: var(--fail-text); font-size: var(--fs-sm); }
</style>
