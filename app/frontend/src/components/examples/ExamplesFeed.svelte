<script lang="ts">
  // What the replayer can serve: every request of the open collections with its examples, and what is missing.
  // Requests that are not HTTP keep their examples here for viewing; the replayer does not answer them. The counting
  // and the states are Go's (vm.Examples.Feed); this lists the rows.
  import Button from '../ui/Button.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Status from '../display/Status.svelte'
  import Verb from '../display/Verb.svelte'
  import { untrack } from 'svelte'
  import { errorText } from '$lib/app/errors'
  import { app } from '$lib/app/app.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { exampleChanges } from '$lib/app/examplechanges.svelte'
  import { ExamplesService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { ExamplesFeed, FeedRow } from '$lib/app/types'

  let feed = $state.raw<ExamplesFeed | null>(null)
  let loadError = $state('')
  let busy = $state(false)

  // Each question has a number; an answer to an older one (the tree changed again meanwhile) is dropped.
  let asked = 0
  async function load() {
    const mine = ++asked
    try {
      const f = await ExamplesService.Feed()
      if (mine !== asked) return
      feed = f
      loadError = ''
    } catch (e) {
      if (mine === asked) loadError = errorText(e)
    }
  }
  // Asked again whenever the tree changes (a collection opened, a request added or removed) or an example is changed in
  // this window: examples are files, so they do not change the tree.
  // Before: it asked once when the tab opened, so it still said "0 of 0" after the example collection was opened, and
  // it kept the old chips after an example was added, starred or deleted.
  $effect(() => {
    void app.tree
    void exampleChanges.count
    untrack(load)
  })

  async function generate() {
    busy = true
    try {
      const n = (await ExamplesService.GenerateMissing()) as number
      ui.toast(n ? `Generated ${n} ${n === 1 ? 'example' : 'examples'} from the schemas.` : 'Nothing could be generated.')
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
    busy = false
    load()
  }
  function open(r: FeedRow) {
    const n = app.find(r.node)
    if (n) app.open(n)
  }
  const note = (r: FeedRow) =>
    r.state === 'kept' ? 'kept for viewing and runs; the replayer answers HTTP only' : r.state === 'can_generate' ? 'no example yet, but its schema can make one' : r.state === 'needs' ? 'no example and no schema to make one from' : ''
</script>

<section class="feed" aria-label="Examples the replayer serves">
  <header>
    <strong>Examples the replayer serves</strong>
    {#if feed}<span class="muted">{feed.ready} of {feed.http} HTTP requests have one</span>{/if}
    <span class="spacer"></span>
    {#if feed?.generable}<Button small disabled={busy} onclick={generate}>{busy ? 'Generating…' : `Generate the ${feed.generable} missing`}</Button>{/if}
  </header>
  {#if loadError}
    <p class="err">{loadError}</p>
  {:else if feed && !feed.rows.length}
    <EmptyState compact icon="list" title="No requests" hint="Add a request to a collection and its examples appear here." />
  {:else if feed}
    <ul>
      {#each feed.rows as r (r.node)}
        <li class={r.state}>
          <Verb verb={r.badge} compact />
          <span class="req"><Button variant="link" small title={`Open ${r.request}`} onclick={() => open(r)}>{r.request}</Button><small>{r.collection}{r.path ? ` / ${r.path}` : ''}</small></span>
          <span class="chips">
            <!-- Keyed by place: two examples of one request can share a status, and so a label (variant 1 and 2 both 200, "OK"). -->
            {#each r.examples as e, i (i)}<Status tone={e.tone}>{e.label}{e.default ? ' ★' : ''}</Status>{/each}
            {#if !r.examples.length}<span class="muted">{note(r)}</span>{/if}
          </span>
          {#if r.examples.length && r.state === 'kept'}<span class="muted">{note(r)}</span>{/if}
        </li>
      {/each}
    </ul>
  {/if}
</section>

<style>
  .feed { border: 1px solid var(--line); border-radius: var(--r-lg); background: var(--panel); padding: var(--sp-3); display: flex; flex-direction: column; gap: var(--sp-2); }
  header { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); font-size: var(--fs-sm); }
  .muted { color: var(--muted); font-size: var(--fs-sm); }
  .err { color: var(--fail-text); margin: 0; }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
  li { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); padding: var(--sp-1-5) 0; border-bottom: 1px solid color-mix(in srgb, var(--line) 50%, transparent); font-size: var(--fs-sm); }
  li.kept { opacity: 0.8; }
  .req { display: flex; flex-direction: column; align-items: flex-start; min-width: 150px; max-width: 260px; }
  .req small { max-width: 100%; color: var(--muted); font-size: var(--fs-sm); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  /* Beside the request when there is room, under it in the replayer's narrow left column. */
  .chips { display: flex; flex-wrap: wrap; gap: var(--sp-1); align-items: center; flex: 1 1 160px; min-width: 0; }
</style>
