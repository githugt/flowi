<script lang="ts">
  // The examples of a request, and below them the responses its sends saved. An example is something you write: a
  // name, the scenario it stands for and what the request answers with. Simple shows the list; Advanced adds when each
  // one is used, how it stands with its schema and the drift of the saved responses. Which rows, labels and words
  // there are comes from Go (vm.ExamplesList): this only draws them.
  import Button from '../ui/Button.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import Icon from '../display/Icon.svelte'
  import Menu, { type MenuItem } from '../ui/Menu.svelte'
  import Status from '../display/Status.svelte'
  import ExampleTry from './ExampleTry.svelte'
  import { anchorAt, type MenuAt } from '$lib/menu/menuanchor'
  import { errorText } from '$lib/app/errors'
  import { sizeText } from '$lib/format/bytesize'
  import { app } from '$lib/app/app.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { exampleChanges } from '$lib/app/examplechanges.svelte'
  import { ExamplesService, RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { ExamplesList, SavedRow, RequestView } from '$lib/app/types'

  let { view, onopen }: { view: RequestView; onopen: (name: string) => void } = $props()
  const node = $derived(view.node)

  let list = $state.raw<ExamplesList | null>(null)
  let loadError = $state('')
  let savedOpen = $state(false)

  async function load() {
    try {
      list = (await ExamplesService.List(node, app.advanced))
      loadError = ''
    } catch (e) {
      loadError = errorText(e)
    }
  }
  // A send saves a response, so the list is read again when one finishes; so is a change of view.
  $effect(() => {
    void view.response?.at
    void view.sending
    void app.advanced
    load()
  })

  const fail = (e: unknown) => ui.toast(errorText(e), 'error')
  async function run(go: () => Promise<unknown>) {
    try {
      await go()
    } catch (e) {
      fail(e)
    }
    exampleChanges.noted()
    load()
  }

  const star = (name: string, on: boolean) => run(() => ExamplesService.SetDefault(node, name, on))
  const duplicate = (name: string) => run(() => ExamplesService.Duplicate(node, name))
  function remove(name: string, title: string) {
    ui.confirm('Delete example', `“${title}” is deleted from the collection's files. If the collection is in git, it can be restored from there.`, () => run(() => ExamplesService.Delete(node, name)))
  }
  async function make(how: string, version = '', saved = '') {
    try {
      const name = await ExamplesService.New(node, how, version, saved)
      exampleChanges.noted()
      ui.toast('Added an example. Opening it.')
      onopen(name)
    } catch (e) {
      fail(e)
      load()
    }
  }
  async function show(r: SavedRow) {
    const problem = (await RequestService.ShowStored(node, r.version, r.name)) as string
    if (problem) ui.toast(problem, 'error')
  }
  function removeSaved(r: SavedRow) {
    ui.confirm('Delete saved response', `The saved response “${r.name}” of version ${r.version} is deleted from the workspace. This cannot be undone.`, () =>
      run(async () => {
        const problem = (await RequestService.DeleteStored(node, 'saved', r.version, r.name)) as string
        if (problem) ui.toast(problem, 'error')
      }),
    )
  }

  let menu = $state(false)
  let at = $state<MenuAt>({ x: 0, y: 0 })
  function openMenu(e: MouseEvent) {
    at = anchorAt((e.currentTarget as HTMLElement).getBoundingClientRect(), { end: true })
    menu = !menu
  }
  const items = $derived.by<MenuItem[]>(() => {
    const k = list?.kind
    if (!k) return []
    return [
      { label: 'Write one by hand', detail: 'Starts empty, with an outcome and a body', onselect: () => make('hand') },
      { label: `From a ${k.savedNouns[0]}`, detail: 'Pick one below and edit a copy', disabled: !list?.saved.length, onselect: () => (savedOpen = true) },
      { label: 'Generate from the schema', detail: 'A body that fits what the examples have in common', onselect: () => make('schema') },
    ]
  })

  const shown = $derived(savedOpen || app.advanced)
</script>

{#if loadError}
  <p class="err">{loadError}</p>
{:else if !list}
  <p class="muted-note">Loading the examples…</p>
{:else}
  {@const k = list.kind}
  <div class="wrap">
  <div class="strip" role="status">
    <span class="dot {list.answer}" aria-hidden="true"></span>
    <!-- Before: green and "can serve this request" with no example at all, because a schema learned from a send kept
         answering after the example made from it was deleted. -->
    {#if list.answer === 'saved'}
      <span><b>No examples.</b> The replayer answers with the response your last send saved. Make an example from it to keep and edit it.</span>
    {:else if list.answer === 'schema'}
      <span><b>No examples.</b> The replayer still answers from the schema your sends learned, with made-up values. Write an example to choose the answer yourself.</span>
    {:else if list.answer === 'nothing'}
      <span><b>No examples.</b> The replayer has nothing to answer this request with.</span>
    {:else}
      <span>
        <b>{k.ready}</b> {list.examples.length} {list.examples.length === 1 ? 'example' : 'examples'},
        {#if list.defaultLabel}default <b>{list.defaultLabel}</b>{:else if list.examples.length}<span class="warn">no default</span>{:else}none yet{/if}.
      </span>
    {/if}
    <span class="spacer"></span>
    {#if k.served}<Button small onclick={() => app.openScreen('screen:replayer', 'Replayer')}>Open the replayer feed</Button>{/if}
  </div>
  <div class="head">
    <h3>Examples</h3>
    <span class="muted-note">Kept in the collection and committed. The star is the one served when nothing else decides.</span>
    <span class="spacer"></span>
    <Button aria-haspopup="menu" aria-expanded={menu} onclick={openMenu}>New example <Icon name="chevd" size="xs" /></Button>
    {#if menu}<Menu {at} minWidth={260} label="New example" {items} onclose={() => (menu = false)} />{/if}
  </div>

  {#if !list.examples.length}
    <EmptyState icon="list" title="No examples yet" hint="Write one, make one from a saved response, or generate one from the schema." compact />
  {/if}
  {#each list.examples as e (e.name)}
    <div class="row">
      <IconButton icon="star" filled={e.default} label={e.default ? 'The default answer' : 'Make this the default'} hint={e.default ? 'The default answer: click to clear' : 'Make this the default'} onclick={() => star(e.name, !e.default)} />
      <div class="name">
        <b>{e.title}</b>
        <small>{e.scenario}{#if app.advanced}{' · used when '}{e.used}{/if}</small>
      </div>
      <Status tone={e.tone}>{e.outcomeLabel}</Status>
      <div class="preview" title={e.preview}>{#if e.problem}<i>{e.problem}</i>{:else if e.preview}{e.preview}{:else}<i>Nothing comes back</i>{/if}</div>
      {#if app.advanced && e.schema}
        <span class="pill" class:ok={e.schema === 'matches'} class:bad={e.schema === 'problems'}>
          {e.schema === 'inferred' ? 'schema inferred' : e.schema === 'matches' ? 'matches schema' : `${e.problems} ${e.problems === 1 ? 'problem' : 'problems'}`}
        </span>
      {/if}
      <div class="acts">
        <Button small onclick={() => onopen(e.name)}>Edit</Button>
        <IconButton icon="copy" label="Duplicate" hint="Duplicate" onclick={() => duplicate(e.name)} />
        <IconButton icon="trash" label="Delete" hint="Delete" danger onclick={() => remove(e.name, e.title)} />
      </div>
    </div>
  {/each}

  <div class="sect">
    <Button small variant="ghost" aria-expanded={shown} title={`Show ${k.savedNouns[1]}`} disabled={app.advanced} onclick={() => (savedOpen = !savedOpen)}><span class="chv" class:open={shown}><Icon name="chevr" size="xs" /></span>{k.fromLabel}</Button>
    <span class="muted-note">{list.saved.length} {list.saved.length === 1 ? k.savedNouns[0] : k.savedNouns[1]} · kept in your workspace, not committed</span>
  </div>
  {#if shown}
    {#each list.saved as r (r.version + r.name)}
      <div class="row">
        <div class="name"><b>v{r.version} · {r.name}</b><small>{r.at} · {sizeText(r.size)}</small></div>
        <Status tone={r.tone}>{r.outcomeLabel}</Status>
        <div class="preview"></div>
        {#if app.advanced && r.drift}<span class="pill warn" title="A field seen in only some responses">{r.drift} is new</span>{/if}
        {#if app.advanced && r.problems}<span class="pill bad">{r.problems} {r.problems === 1 ? 'problem' : 'problems'}</span>{/if}
        <div class="acts">
          <Button small title="Show it in the response pane" onclick={() => show(r)}>Show</Button>
          <Button small title="Keep a copy as an example you can edit" onclick={() => make('saved', r.version, r.name)}>Make an example</Button>
          <IconButton icon="trash" label="Delete" hint="Delete" danger onclick={() => removeSaved(r)} />
        </div>
      </div>
    {/each}
    {#if !list.saved.length}<p class="muted-note">A send saves its response here; the setting responses.save chooses which.</p>{/if}
  {/if}

  {#if app.advanced && k.served}<ExampleTry {node} kind={k} listed={list} />{/if}
  </div>
{/if}

<style>
  .wrap { container-type: inline-size; }
  /* The body preview is a luxury: it goes first when the tab is narrow. */
  @container (max-width: 700px) {
    .preview { display: none; }
    .row { flex-wrap: wrap; }
    .name { flex: 1; }
  }
  .err { color: var(--fail-text); margin: 0; }
  .strip { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-2) var(--sp-3); border: 1px solid var(--line); border-radius: var(--r-lg); background: var(--sunk); font-size: var(--fs-sm); margin-bottom: var(--sp-3); }
  .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--ok); flex: none; }
  .dot.schema { background: var(--warn); }
  .dot.nothing { background: var(--muted); }
  .warn { color: var(--warn); }
  .head { display: flex; align-items: center; gap: var(--sp-2); margin: var(--sp-2) 0; }
  h3 { margin: 0; font-size: var(--fs-md); }
  .row { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-1-5) 0; border-bottom: 1px solid color-mix(in srgb, var(--line) 50%, transparent); font-size: var(--fs-sm); }
  .row > :global(.status) { white-space: nowrap; flex: none; }
  .name { display: flex; flex-direction: column; min-width: 130px; max-width: 280px; }
  .name small { color: var(--muted); font-size: var(--fs-sm); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .preview { flex: 1; min-width: 0; color: var(--muted); font: var(--fs-sm) var(--mono); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .acts { display: flex; align-items: center; gap: var(--sp-1); }
  .pill { padding: 0 var(--sp-2); border-radius: var(--r-pill); font-size: var(--fs-sm); line-height: 20px; background: color-mix(in srgb, var(--muted) 20%, transparent); white-space: nowrap; }
  .pill.ok { background: var(--ok-t); color: var(--ok); }
  .pill.warn { background: var(--warn-t); color: var(--warn); }
  .pill.bad { background: var(--fail-t); color: var(--fail-text); }
  .sect { display: flex; align-items: center; gap: var(--sp-2); margin: var(--sp-4) 0 var(--sp-1); }
  .chv { display: inline-grid; place-items: center; margin-right: var(--sp-1); }
  .chv :global(svg) { transition: transform var(--t-fast) var(--ease-out); }
  .chv.open :global(svg) { transform: rotate(90deg); }
</style>
