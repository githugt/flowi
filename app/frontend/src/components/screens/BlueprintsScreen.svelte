<script lang="ts">
  import { folding } from '$lib/ui/motion'
  import ScreenPage from '../display/ScreenPage.svelte'
  import Button from '../ui/Button.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import { errorText } from '$lib/app/errors'
  import { onMount } from 'svelte'
  import { live } from '$lib/app/live'
  import { BlueprintsService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import type { BlueprintsView } from '$lib/app/types'
  import { typeIcon, typeLabel } from '$lib/canvas/card'
  import Icon from '../display/Icon.svelte'
  import CodeEditor from '../code/CodeEditor.svelte'
  import Select from '../ui/Select.svelte'
  import Tabs from '../ui/Tabs.svelte'
  import Modal from '../ui/Modal.svelte'
  import { app } from '$lib/app/app.svelte'
  import { requestRows } from '$lib/collection/requestrows'
  import { sectionsOf, variantSections, type Blueprint, type PageTab } from '$lib/collection/blueprintpage'
  import { HooksService, RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'

  let view = $state<BlueprintsView>({ blueprints: [], variants: [], collections: [] })

  onMount(() => live<BlueprintsView>('blueprints', () => BlueprintsService.State(), (v) => (view = v)))

  // The blueprint being edited as text, one at a time: its key, the text and the problems of the last save.
  let editing = $state<{ key: string; text: string; problems: string } | null>(null)

  async function edit(key: string) {
    try {
      editing = { key, text: await BlueprintsService.Source(key), problems: '' }
    } catch (e) {
      ui.fail(e)
    }
  }

  async function save() {
    if (!editing) return
    try {
      const problems = await BlueprintsService.SaveSource(editing.key, editing.text)
      if (problems) editing.problems = problems
      else editing = null
    } catch (e) {
      if (editing) editing.problems = errorText(e)
    }
  }

  // A new blueprint starts as hooks with one log step; its text is opened at once to make it what is wanted.
  function create() {
    ui.prompt({
      title: 'New blueprint',
      label: 'Name',
      initial: '',
      protocols: [{ id: 'post', label: 'Post-request hooks' }, { id: 'pre', label: 'Pre-request hooks' }],
      protocolsLabel: 'Kind',
      done: async (name, phase) => {
        try {
          await edit(await BlueprintsService.New(collection, name, phase || 'post'))
        } catch (e) {
          ui.fail(e)
        }
      },
    })
  }

  // Where New and a built-in's Edit put their file: a blueprint lives in a collection.
  let target = $state('')
  const collection = $derived(view.collections.some((c) => c.id === target) ? target : (view.collections[0]?.id ?? ''))

  let tab = $state<PageTab>('new')
  // The type whose hooks are shown in full.
  let opened = $state('')

  const tabs = [{ id: 'new', label: 'New requests' }, { id: 'add-ons', label: 'Add-ons' }, { id: 'flows', label: 'Flows' }]
  const notes: Record<PageTab, string> = {
    new: 'The hooks a new request starts with, by type. They follow the request when its type changes, until you edit them. Editing one here keeps a copy in the collection; Reset brings the built-in back.',
    'add-ons': 'Extra checks and negative tests you add to a request. A negative test replaces the check that the request succeeded.',
    flows: 'Using a template makes an ordinary flow from your requests; nothing links back.',
  }
  // Each heading has its own icon and colour, so a group is found at a glance.
  const headings: Record<string, { icon: string; tone: string }> = {
    HTTP: { icon: 'www', tone: '--v-GET' },
    GraphQL: { icon: 'graphql', tone: '--v-GQL' },
    gRPC: { icon: 'grpc', tone: '--v-GRPC' },
    Message: { icon: 'message', tone: '--v-MQTT' },
    Database: { icon: 'database', tone: '--v-SQL' },
    'Data file': { icon: 'table', tone: '--v-CSV' },
    Checks: { icon: 'checks', tone: '--ok' },
    'Negative tests': { icon: 'shield', tone: '--fail' },
    'Your hooks': { icon: 'hooks', tone: '--info' },
    'Sign-in and auth': { icon: 'auth', tone: '--ic-amber' },
    Testing: { icon: 'flask', tone: '--ic-purple' },
    Control: { icon: 'loop', tone: '--ic-teal' },
    'Your templates': { icon: 'blueprint', tone: '--v-FLOW' },
  }
  const styleOf = (title: string) => headings[title] ?? { icon: 'blueprint', tone: '--accent' }

  // A built-in has no file: editing it gives the collection its own copy, which replaces it there.
  async function customize(key: string) {
    try {
      await edit(await BlueprintsService.Customize(key, collection))
    } catch (e) {
      ui.fail(e)
    }
  }

  // The add-on being added to a request: which, and the request picked.
  let adding = $state<{ blueprint: Blueprint; request: string } | null>(null)
  const requests = $derived(requestRows(app.tree?.roots ?? []))

  async function addTo(dropping = false) {
    const ask = adding
    const row = requests.find((r) => r.node.id === ask?.request)
    if (!ask || !row) return
    try {
      await RequestService.Open(row.node.id)
      const problem = await HooksService.AddBlueprintNow(row.node.id, ask.blueprint.key, dropping)
      adding = null
      if (problem === 'drops-comments') {
        ui.confirm('Save and drop comments', 'Adding it rewrites the request file in Flowi’s own format, which drops its comments.', () => { adding = ask; void addTo(true) })
      } else if (problem === 'editor-open') {
        ui.toast('The hooks editor is open for this request: add it there, or save and close it first.', 'info')
      } else if (problem) {
        ui.fail(new Error(problem))
      } else {
        await app.open(row.node)
      }
    } catch (e) {
      ui.fail(e)
    }
  }

  const reset = (b: Blueprint, shared: boolean) =>
    ui.confirm('Reset to the built-in', `Delete ${b.collectionName}'s own version of this default? ${shared ? 'Every type of this kind goes back to the built-in.' : 'Its new requests start with the built-in again.'} Requests made already keep their hooks.`, () => BlueprintsService.Delete(b.key), 'Reset')

  const remove = (b: Blueprint) => ui.confirm('Delete blueprint', `Delete the blueprint ${b.name}? Flows made from it are not affected.`, () => BlueprintsService.Delete(b.key))

  // A step type's pill colour: what calls out is the accent, what checks is green, what branches is amber.
  const stepTone = (type: string) =>
    ({ request: '--accent', subflow: '--accent', fetch: '--accent', webhook: '--accent', assert: '--ok', log: '--info', set: '--data', save: '--data', digest: '--data',
      condition: '--warn', batch: '--warn', run_till: '--warn', parallel: '--warn', try: '--warn', compare: '--ok', approve: '--pending', delay: '--pending', stop: '--fail', loop_control: '--warn' })[type] ?? '--muted'
</script>

{#snippet steps(b: Blueprint)}
  <ol>
    {#each b.steps as step}
      <li><span class="type" style:--tone={`var(${stepTone(step.type)})`}><Icon name={typeIcon(step.type)} size="xs" />{typeLabel(step.type)}</span><span class="name">{step.name}</span>{#if step.detail}<code title={step.detail}>{step.detail}</code>{/if}</li>
    {/each}
  </ol>
{/snippet}

{#snippet editor(key: string)}
  {#if editing?.key === key}
    <div class="editor"><CodeEditor label="Blueprint text" value={editing.text} onchange={(t) => editing && (editing.text = t)} /></div>
    {#if editing.problems}<pre class="problems">{editing.problems}</pre>{/if}
    <div class="actions">
      <span class="muted">Give it <code>params</code> and it becomes a flow template; <code>phase: pre</code> makes its steps pre-request hooks.</span>
      <span class="spacer"></span>
      <Button onclick={() => (editing = null)}>Cancel</Button><Button variant="primary" onclick={save}>Save</Button>
    </div>
  {/if}
{/snippet}

{#snippet heading(title: string, count: number)}
  <h2><span class="sicon"><Icon name={styleOf(title).icon} size="md" /></span>{title}<span class="count">{count}</span></h2>
{/snippet}

{#snippet chip(type: string)}
  <span class="type" style:--tone={`var(${stepTone(type)})`}><Icon name={typeIcon(type)} size="xs" />{typeLabel(type)}</span>
{/snippet}

<ScreenPage>
  <div class="head">
    <p class="note">Blueprints are flow templates and reusable hooks.</p>
    {#if view.collections.length > 1}
      <Select label="Collection that new and edited blueprints go to" value={collection} onchange={(e) => (target = e.currentTarget.value)}>
        {#each view.collections as c}<option value={c.id}>{c.label}</option>{/each}
      </Select>
    {/if}
    <Button variant="primary" disabled={!view.collections.length} title={view.collections.length ? undefined : 'Open a collection first'} onclick={create}>New blueprint…</Button>
  </div>
  <Tabs label="Blueprints" items={tabs} active={tab} onpick={(id) => (tab = id as PageTab)} />
  <p class="note intro">{notes[tab]}</p>

  {#if tab === 'new'}
    {#each variantSections(view, collection) as s (s.title)}
      <section style:--tone={`var(${styleOf(s.title).tone})`}>
        {@render heading(s.title, s.rows.length)}
        <div class="grid">
          {#each s.rows as r (r.variant.id)}
            {@const open = opened === r.variant.id}
            <div class="tile" class:open>
              <div class="title"><strong>{r.variant.label}</strong>{#if r.replaced}<span class="tag edited">Replaced</span>{/if}</div>
              <p class="muted">{r.variant.description}</p>
              <div class="foot">
                <span class="chips">{#each r.phases as p (p.phase)}{#each p.hooks.steps as step}{@render chip(step.type)}{/each}{/each}</span>
                <Button small aria-expanded={open} aria-label={`${open ? 'Close' : 'Edit'} the hooks of ${s.title} ${r.variant.label}`} onclick={() => (opened = open ? '' : r.variant.id)}>{open ? 'Close' : 'Edit…'}</Button>
              </div>
              {#if open}
                <div class="detail">
                  {#each r.phases as p (p.phase)}
                    <div class="top">
                      <span class="tag phase" class:pre={p.phase === 'pre'}>{p.phase === 'pre' ? 'Before sending' : 'On the response'}</span>
                      {#if p.hooks.builtIn}<span class="tag builtin">Built in</span>{:else}<span class="tag edited">{p.shared ? 'Your version for this whole kind' : 'Your version'}</span><span class="muted"><code>{p.hooks.path}</code></span>{/if}
                      <span class="spacer"></span>
                      {#if p.hooks.builtIn}<Button small disabled={!collection} title={collection ? undefined : 'Open a collection first'} onclick={() => customize(p.hooks.key)}>Edit…</Button>
                      {:else}<Button small onclick={() => edit(p.hooks.key)}>Edit…</Button><Button small onclick={() => reset(p.hooks, p.shared)}>Reset…</Button>{/if}
                    </div>
                    {@render steps(p.hooks)}
                    {@render editor(p.hooks.key)}
                  {/each}
                </div>
              {/if}
            </div>
          {/each}
        </div>
      </section>
    {/each}
  {:else}
    {#each sectionsOf(view, tab) as s (s.title)}
      <section style:--tone={`var(${styleOf(s.title).tone})`}>
        {@render heading(s.title, s.rows.length)}
        <div class="grid">
          {#each s.rows as b (b.key)}
            <div class="tile" class:open={editing?.key === b.key}>
              <div class="title"><strong>{b.name}</strong></div>
              <p class="muted">{b.description || (b.builtIn ? '' : `${b.collectionName} · ${b.path}`)}</p>
              <details use:folding>
                <summary>{b.nodes} {b.nodes === 1 ? 'step' : 'steps'}</summary>
                {@render steps(b)}
              </details>
              <div class="foot">
                <span class="chips"></span>
                {#if !b.builtIn}
                  {#if tab === 'add-ons'}<Button small onclick={() => BlueprintsService.UseAsDefault(b.key)}>Use for new requests</Button>{/if}
                  <Button small onclick={() => edit(b.key)}>Edit…</Button>
                  <Button small onclick={() => remove(b)}>Delete…</Button>
                {/if}
                {#if tab === 'flows'}<Button small onclick={() => (ui.blueprint = { collection: b.collection, folder: '', blueprint: b.key })}>Use…</Button>
                {:else}<Button small onclick={() => (adding = { blueprint: b, request: '' })}>Add to…</Button>{/if}
              </div>
              {@render editor(b.key)}
            </div>
          {/each}
        </div>
      </section>
    {/each}
    {#if !sectionsOf(view, tab).length}<EmptyState icon="blueprint" title="None yet" compact />{/if}
  {/if}
</ScreenPage>

{#if adding}
  <Modal title={`Add “${adding.blueprint.name}” to a request`} onclose={() => (adding = null)} onsubmit={() => addTo()}>
    {#if !requests.length}
      <EmptyState compact icon="send" title="No requests yet" hint="Make a request first, then add this to it." />
    {:else}
      <label><span>Request</span>
        <Select value={adding.request} onchange={(e) => adding && (adding.request = e.currentTarget.value)}>
          <option value="">Pick a request…</option>
          {#each requests as r}<option value={r.node.id}>{r.label}</option>{/each}
        </Select>
      </label>
    {/if}
    {#snippet actions()}
      <Button type="button" onclick={() => (adding = null)}>Cancel</Button>
      <Button variant="primary" type="submit" disabled={!adding?.request}>Add</Button>
    {/snippet}
  </Modal>
{/if}

<style>
  section { margin-top: var(--sp-5); }
  h2 { display: flex; align-items: center; gap: var(--sp-2); margin: 0 0 var(--sp-2); font-size: var(--fs-lg); font-weight: var(--fw-strong); }
  h2 .count { color: var(--muted); font-size: var(--fs-sm); font-weight: normal; }
  .sicon { display: grid; place-items: center; width: 28px; height: 28px; border-radius: var(--r-md); background: color-mix(in srgb, var(--tone) 18%, transparent); color: var(--tone); }
  .note, .muted { color: var(--muted); font-size: var(--fs-sm); margin: 0; }
  .intro { margin-top: var(--sp-2); }
  .grid { display: grid; grid-template-columns: repeat(auto-fill, minmax(250px, 1fr)); gap: var(--sp-2-5); }
  /* A tile wears its group's colour: a bar on its leading edge and a faint wash from the top. */
  .tile { display: flex; flex-direction: column; gap: var(--sp-1-5); min-width: 0; padding: var(--sp-2-5) var(--sp-3); border: 1px solid var(--line); border-left: 3px solid color-mix(in srgb, var(--tone) 75%, transparent); border-radius: var(--r-xl); background: linear-gradient(to bottom, color-mix(in srgb, var(--tone) 7%, transparent), transparent 60%), var(--panel); transition: border-color var(--t-fast) var(--ease-out); }
  .tile:hover { border-color: color-mix(in srgb, var(--tone) 55%, var(--line)); border-left-color: var(--tone); }
  .tile.open { grid-column: 1 / -1; }
  .title { display: flex; align-items: center; gap: var(--sp-2); }
  .foot { display: flex; flex-wrap: wrap; align-items: center; justify-content: flex-end; gap: var(--sp-1-5); margin-top: auto; padding-top: var(--sp-1); }
  .chips { display: flex; flex: 1; flex-wrap: wrap; gap: var(--sp-1); }
  .detail { border-top: 1px solid var(--line); padding-top: var(--sp-1); }
  .top { display: flex; align-items: center; gap: var(--sp-2-5); min-height: var(--ctl-h); }
  .top .muted { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .head { display: flex; align-items: flex-start; gap: var(--sp-3); }
  .head .note { flex: 1; }
  label { display: flex; flex-direction: column; gap: var(--sp-1); color: var(--muted); font-size: var(--fs-sm); }
  .editor { height: 320px; margin: var(--sp-2) 0; border: 1px solid var(--line); border-radius: var(--r-md); overflow: hidden; background: var(--sunk); -webkit-user-select: text; user-select: text; }
  .editor :global(.cm-editor) { height: 100%; }
  .problems { margin: 0 0 var(--sp-2); padding: var(--sp-2); border-radius: var(--r-md); background: var(--fail-t); color: var(--fail-text); font: var(--fs-sm) var(--mono); white-space: pre-wrap; }
  .actions { display: flex; align-items: center; gap: var(--sp-2); margin-bottom: var(--sp-2); }
  .tag { flex: none; white-space: nowrap; font-size: var(--fs-sm); border: 1px solid var(--line); border-radius: var(--r-pill); padding: 0 var(--sp-2); color: var(--text); }
  .builtin { color: var(--accent); border-color: color-mix(in srgb, var(--accent) 45%, transparent); }
  .phase { color: var(--ok); border-color: transparent; background: var(--ok-t); }
  .phase.pre { color: var(--info); background: var(--info-t); }
  .edited { color: var(--dirty); border-color: color-mix(in srgb, var(--dirty) 45%, transparent); }
  code { font: var(--fs-sm) var(--mono); }
  summary { color: var(--muted); font-size: var(--fs-sm); cursor: pointer; width: fit-content; }
  summary:hover { color: var(--text); }
  ol { list-style: none; margin: var(--sp-2) 0 var(--sp-1); padding: 0; display: grid; gap: var(--sp-1); }
  li { display: flex; align-items: center; gap: var(--sp-2); min-width: 0; font-size: var(--fs-sm); }
  .type { flex: none; display: inline-flex; align-items: center; gap: var(--sp-1-5); min-width: 64px; box-sizing: border-box; border-radius: var(--r-sm); padding: 0 var(--sp-2); background: color-mix(in srgb, var(--tone) 16%, transparent); color: var(--tone); font: var(--fw-strong) var(--fs-xs)/18px var(--mono); }
  .name { flex: none; }
  li code { min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--muted); }
</style>
