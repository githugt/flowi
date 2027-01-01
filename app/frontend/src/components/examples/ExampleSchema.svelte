<script lang="ts">
  import Icon from '../display/Icon.svelte'
  // The Schema panel of an example (Advanced): the schema of its outcome, as the examples teach it (inferred) or as
  // written by the person (specified), what the edit in the editor would change in it, and what does not fit. Go
  // works all of it out, in one pass after a pause; this lists the rows it sends.
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import Select from '../ui/Select.svelte'
  import { errorText } from '$lib/app/errors'
  import { ui } from '$lib/app/ui.svelte'
  import { ExamplesService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { ExampleDoc, ExampleKind, ExampleSchema } from '$lib/app/types'

  let { node, doc, schema, kind, dirty, onchanged, onhide }: { node: string; doc: ExampleDoc; schema: ExampleSchema; kind: ExampleKind; dirty: boolean; onchanged: () => void; onhide: () => void } = $props()

  // Which side is looked at: the specified one when there is one, until the person picks.
  let picked = $state<'inferred' | 'specified' | null>(null)
  const mode = $derived(picked ?? (schema.hasSpec ? 'specified' : 'inferred'))
  const word = $derived(kind.fieldWord)
  const TYPES = ['string', 'integer', 'number', 'boolean', 'object', 'array', 'null']
  const problems = $derived(schema.problems.slice(0, 5))
  const outcomeNote = $derived(schema.impact.some((c) => c.kind === 'del'))

  async function act(go: () => Promise<unknown>, done = '') {
    try {
      await go()
      if (done) ui.toast(done)
    } catch (e) {
      ui.toast(errorText(e), 'error')
    }
    onchanged()
  }
  const specify = () => {
    picked = 'specified'
    return act(() => ExamplesService.Specify(node, doc), 'Specified. Edit a row to change a rule; examples are checked against it.')
  }
  const drop = () =>
    ui.confirm('Stop using this schema', 'Your specified schema is removed. The schema is learned again from the examples and the sends.', () => {
      picked = 'inferred'
      return act(() => ExamplesService.DropSpecified(node, doc))
    }, 'Remove')
  const setType = (path: string, required: boolean, type: string) => act(() => ExamplesService.SetSchemaRow(node, doc, path, type, required))
</script>

<aside class="card" aria-label="Schema">
  <header>
    <h3>{schema.title}</h3>
    <IconButton icon="close" label="Hide the schema" onclick={onhide} />
  </header>
  {#if !schema.available}
    <p class="muted-note">{schema.why}</p>
  {:else}
    <Segmented size="xs" label="Schema mode" value={mode} onpick={(id) => (picked = id as 'inferred' | 'specified')} items={[{ id: 'inferred', label: 'Inferred' }, { id: 'specified', label: 'Specified' }]} />
    <p class="muted-note">
      {#if mode === 'inferred'}
        Learned from {schema.examples} {schema.examples === 1 ? 'example' : 'examples'} and {schema.saved} {schema.saved === 1 ? kind.savedNouns[0] : kind.savedNouns[1]}. It follows them as they change.
      {:else}
        Yours. Examples and {kind.savedNouns[1]} are checked against it, and nothing changes it but you.
      {/if}
    </p>

    {#if mode === 'inferred' && dirty}
      {#if schema.impact.length}
        <div class="impact" role="status">
          <b>This edit would change the schema:</b>
          <ul>
            {#each schema.impact as c (c.kind + c.path)}
              <li>
                {#if c.kind === 'add'}adds <code>{c.path}</code> ({c.detail})
                {:else if c.kind === 'del'}removes <code>{c.path}</code> ({c.detail})
                {:else if c.kind === 'type'}<code>{c.path}</code>: {c.detail}
                {:else if c.kind === 'loose'}<code>{c.path}</code> becomes optional
                {:else}<code>{c.path}</code> becomes required{/if}
              </li>
            {/each}
          </ul>
        </div>
      {:else}
        <div class="impact" role="status">This edit does not change the schema.</div>
      {/if}
    {/if}

    {#if mode === 'specified' && !schema.hasSpec}
      <div class="note">
        <span>No schema is specified for this outcome yet.</span>
        <Button small onclick={specify}>Specify it from what is inferred</Button>
      </div>
    {:else}
      <div class="rows" role="table" aria-label="Fields">
        <div class="r hd" role="row"><span>{word}</span><span>Type</span><span>{mode === 'specified' ? 'Req.' : 'Seen'}</span></div>
        {#each mode === 'specified' ? schema.specified : schema.inferred as r (r.path)}
          <div class="r" role="row" class:new={mode === 'inferred' && schema.impact.some((c) => c.kind === 'add' && c.path === r.path)}>
            <span class="pth" title={r.path}>{r.path}{#if r.format}{' '}<small>{r.format}</small>{/if}</span>
            {#if mode === 'specified'}
              <Select size="sm" label={`Type of ${r.path}`} value={r.type.split(' | ')[0]} onchange={(e) => setType(r.path, r.required, e.currentTarget.value)}>
                {#each TYPES as t (t)}<option value={t}>{t}</option>{/each}
              </Select>
              <Checkbox label={`${r.path} is required`} checked={r.required} onchange={(on) => setType(r.path, on, r.type.split(' | ')[0])} />
            {:else}
              <span class="t">{r.type}</span>
              <span class:warn={!r.required} title={`${r.seen} of ${r.total}`}>{r.required ? 'all' : `${r.seen}/${r.total}`}</span>
            {/if}
          </div>
        {/each}
        {#if !(mode === 'specified' ? schema.specified : schema.inferred).length}<EmptyState compact icon="schema" title="Nothing to list" hint="The examples of this outcome have no JSON body." />{/if}
      </div>
      {#if mode === 'inferred' && outcomeNote}
        <p class="muted-note">Removed fields are gone from this example only; the others still have them, so they stay in the schema but become optional.</p>
      {/if}
      {#if mode === 'specified'}
        {#if problems.length}
          <div class="note bad">
            <div>
              <b>{schema.problems.length} {schema.problems.length === 1 ? 'problem' : 'problems'}</b>
              <ul>{#each problems as p, i (i)}<li><b>{p.from}:</b> {p.message}</li>{/each}</ul>
              {#if schema.problems.length > problems.length}<p class="muted-note">and {schema.problems.length - problems.length} more</p>{/if}
              {#if schema.newFields}<Button small onclick={() => act(() => ExamplesService.AddNewFields(node, doc))}>Add the new fields</Button>{/if}
            </div>
          </div>
        {:else}
          <div class="note good"><span class="ok" aria-hidden="true"><Icon name="check" size="xs" /></span> Every example and every {kind.savedNouns[0]} matches.</div>
        {/if}
        <Button small variant="ghost" onclick={drop}>Stop using my schema</Button>
      {:else}
        <Button small onclick={specify}>Specify it from this…</Button>
      {/if}
    {/if}
  {/if}
</aside>

<style>
  .card { display: flex; flex-direction: column; gap: var(--sp-2); padding: var(--sp-3); border: 1px solid var(--line); border-radius: var(--r-lg); background: var(--panel); min-width: 0; align-self: start; }
  header { display: flex; align-items: center; }
  h3 { margin: 0; font-size: var(--fs-md); flex: 1; }
  .impact { padding: var(--sp-2) var(--sp-3); border-radius: var(--r-md); background: var(--warn-t); font-size: var(--fs-sm); }
  .impact ul { margin: var(--sp-1) 0 0; padding-left: calc(var(--sp-4) + var(--sp-0-5)); }
  code { font: var(--fs-sm) var(--mono); }
  .rows { display: flex; flex-direction: column; }
  .r { display: grid; grid-template-columns: minmax(0, 1.4fr) minmax(0, 1fr) 56px; gap: var(--sp-2); align-items: center; padding: var(--sp-1) 0; font-size: var(--fs-sm); border-bottom: 1px solid color-mix(in srgb, var(--line) 50%, transparent); }
  .r.hd { color: var(--muted); font-size: var(--fs-sm); }
  .r.new { background: var(--ok-t); }
  .pth { font: var(--fs-sm) var(--mono); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .pth small { color: var(--muted); font: var(--fs-sm) var(--font); }
  .t { color: var(--muted); font: var(--fs-sm) var(--mono); }
  .warn { color: var(--warn); }
  .note { display: flex; flex-direction: column; align-items: flex-start; gap: var(--sp-2); padding: var(--sp-2) var(--sp-3); border-radius: var(--r-md); background: var(--sunk); font-size: var(--fs-sm); }
  .note.bad { background: var(--fail-t); }
  .note.good { background: var(--ok-t); flex-direction: row; align-items: center; }
  .note ul { margin: var(--sp-1) 0 var(--sp-2); padding-left: calc(var(--sp-4) + var(--sp-0-5)); }
  .ok { color: var(--ok); }
</style>
