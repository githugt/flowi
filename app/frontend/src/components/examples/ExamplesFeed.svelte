<script lang="ts">
  // What the replayer can serve: every request of the open collections with its examples, and what is missing.
  // Requests that are not HTTP keep their examples here for viewing; the replayer does not answer them. The counting
  // and the states are Go's (vm.Examples.Feed); this lists the rows.
  import Button from '../ui/Button.svelte'
  import Icon from '../display/Icon.svelte'
  import Menu, { type MenuItem } from '../ui/Menu.svelte'
  import { anchorAt, type MenuAt } from '$lib/menu/menuanchor'
  import EmptyState from '../display/EmptyState.svelte'
  import Status from '../display/Status.svelte'
  import Verb from '../display/Verb.svelte'
  import { untrack } from 'svelte'
  import { errorText } from '$lib/app/errors'
  import { app } from '$lib/app/app.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { exampleChanges } from '$lib/app/examplechanges.svelte'
  import { ExamplesService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { DocumentedPlan, ExamplesFeed, FeedRow } from '$lib/app/types'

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

  // The button is a menu once a collection kept an API description: one example per request (what it always did), or one
  // per response the description documents. What the second would make is asked of Go when the menu opens and is never
  // written from here: Go plans again when it generates. The sentence for after is Go's too.
  // Before: it was a button that made one example per request, the lowest success, so there was no 400 or 404 to serve.
  let menu = $state(false)
  let at = $state<MenuAt>({ x: 0, y: 0 })
  let plan = $state.raw<DocumentedPlan | null>(null)
  let done = $state('')
  let planned = 0
  async function openMenu(e: MouseEvent) {
    at = anchorAt((e.currentTarget as HTMLElement).getBoundingClientRect(), { end: true })
    menu = !menu
    if (!menu) return
    plan = null
    const mine = ++planned
    try {
      const p = await ExamplesService.PlanDocumented()
      if (mine === planned) plan = p
    } catch (err) {
      menu = false
      ui.toast(errorText(err), 'error')
    }
  }
  async function generateDocumented() {
    busy = true
    done = ''
    try {
      const made = await ExamplesService.GenerateDocumented()
      done = made.done
      ui.toast(made.done)
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
    busy = false
    load()
  }
  const items = $derived.by<MenuItem[]>(() => {
    const per = feed?.generable ?? 0
    const first: MenuItem = {
      label: 'One per request',
      detail: per ? `${per} without an example, made from the schema Flowi holds (the lowest success response)` : 'Every request that has a schema already has an example',
      count: per,
      disabled: !per,
      onselect: generate,
    }
    const second: MenuItem = !plan
      ? { label: 'One per documented response', detail: 'Counting…', disabled: true, onselect: () => {} }
      : {
          label: 'One per documented response',
          detail: [plan.summary, plan.which && `(${plan.which})`, plan.problems[0]].filter(Boolean).join(' '),
          count: plan.examples,
          disabled: !plan.examples,
          title: "Uses the description's own example values. An example a request already has for a response is never replaced.",
          onselect: generateDocumented,
        }
    return [first, second]
  })
  function open(r: FeedRow) {
    const n = app.find(r.node)
    if (n) app.open(n)
  }
  const note = (r: FeedRow) =>
    r.state === 'kept' ? 'kept for viewing and runs; the replayer answers HTTP only' : r.state === 'can_generate' ? 'no example yet, but its schema can make one' : r.state === 'needs' ? 'no example and no schema to make one from; the replayer can only repeat a saved response' : ''
</script>

<section class="feed" aria-label="Examples the replayer serves">
  <header>
    <strong>Examples the replayer serves</strong>
    {#if feed}<span class="muted">{feed.ready} of {feed.http} HTTP requests have one</span>{/if}
    <span class="spacer"></span>
    {#if feed?.described}
      <Button small disabled={busy} aria-haspopup="menu" aria-expanded={menu} onclick={openMenu}>{busy ? 'Generating…' : feed.generable ? `Generate the ${feed.generable} missing` : 'Generate examples'} <Icon name="chevd" size="xs" /></Button>
      {#if menu}<Menu {at} minWidth={300} label="Generate examples" {items} onclose={() => (menu = false)} />{/if}
    {:else if feed?.generable}
      <Button small disabled={busy} onclick={generate}>{busy ? 'Generating…' : `Generate the ${feed.generable} missing`}</Button>
    {/if}
  </header>
  {#if done}<p class="done" role="status">{done} They are files beside each request. The replayer serves them once it is started.</p>{/if}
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
  .done { margin: 0; padding: var(--sp-1-5) var(--sp-2); border-radius: var(--r-md); background: var(--ok-t); color: var(--ok-text); font-size: var(--fs-sm); }
  ul { list-style: none; margin: 0; padding: 0; display: flex; flex-direction: column; }
  li { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-2); padding: var(--sp-1-5) 0; border-bottom: 1px solid color-mix(in srgb, var(--line) 50%, transparent); font-size: var(--fs-sm); }
  li.kept { opacity: 0.8; }
  .req { display: flex; flex-direction: column; align-items: flex-start; min-width: 150px; max-width: 260px; }
  .req small { max-width: 100%; color: var(--muted); font-size: var(--fs-sm); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  /* Beside the request when there is room, under it in the replayer's narrow left column. */
  .chips { display: flex; flex-wrap: wrap; gap: var(--sp-1); align-items: center; flex: 1 1 160px; min-width: 0; }
</style>
