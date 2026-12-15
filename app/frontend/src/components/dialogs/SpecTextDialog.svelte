<script lang="ts">
  import Modal from '../ui/Modal.svelte'
  import Button from '../ui/Button.svelte'
  import Field from '../ui/Field.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import AreaField from '../ui/AreaField.svelte'
  import SearchField from '../ui/SearchField.svelte'
  import Select from '../ui/Select.svelte'
  // Edit texts: the API's title and description and each operation's summary and description of a kept
  // description. An edit is written to the description's edits overlay (the description itself is not
  // touched, and neither are the requests: they follow at Update from spec). Writing a text back as the
  // description has it takes the edit out again.
  import { CollectionService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { errorText } from '$lib/app/errors'
  import { ui } from '$lib/app/ui.svelte'
  import { plural } from '$lib/format/plural'
  import { changesOf, draftKey, itemMark, matching, shown, type Drafts } from '$lib/collection/spectexts'
  import type { KeptSpec, SpecText } from '$lib/app/types'

  let { collection, spec, onclose, onsaved }: { collection: string; spec: KeptSpec; onclose: () => void; onsaved: () => void } = $props()

  let texts = $state<SpecText[]>([])
  let drafts = $state<Drafts>({})
  let item = $state('info')
  let filter = $state('')
  let error = $state('')
  let loading = $state(true)
  let busy = $state(false)

  async function read() {
    try {
      texts = (await CollectionService.SpecTexts(collection, spec.name))
    } catch (e) {
      error = errorText(e)
    } finally {
      loading = false
    }
  }
  void read()

  const current = $derived(texts.find((t) => t.item === item))
  const listed = $derived(matching(texts, filter))
  const changes = $derived(changesOf(texts, drafts))

  function type(field: string, text: string) {
    drafts[draftKey(item, field)] = text
  }

  async function save() {
    error = ''
    busy = true
    let saved = 0
    try {
      for (const c of changes) {
        await CollectionService.SetSpecText(collection, spec.name, c.item, c.field, c.value)
        delete drafts[draftKey(c.item, c.field)]
        saved++
      }
      if (saved) ui.toast(`Saved ${plural(saved, 'text')} to the edits of ${spec.name}`)
    } catch (e) {
      error = errorText(e)
    } finally {
      busy = false
      if (saved) onsaved()
      await read()
    }
  }

  const MARKS = { unsaved: 'Not saved', edited: 'Edited' } as const
</script>

<Modal title={`Edit texts of ${spec.name}`} width={560} maxHeight="86vh" scroll onclose={onclose}>
  <p class="muted">
    Changes are written to <code>descriptions/{spec.name}.edits.overlay.yaml</code>; <code>{spec.spec}</code> stays as it was imported. Requests in this collection take them when you
    use Update from spec. Writing a text back as the description has it removes the edit.
  </p>
  {#if loading}
    <p class="muted" role="status" aria-busy="true">Reading the description…</p>
  {:else if !texts.length}
    {#if error}<p class="err" role="alert">{error}</p>{/if}
  {:else}
    <div class="pick">
      <SearchField bind:value={filter} label="Filter the operations" placeholder="Filter operations" style="flex: 1 1 160px" />
      <Select bind:value={item} label="Operation" fill>
        {#each listed as t (t.item)}
          {@const mark = itemMark(t, drafts)}
          <option value={t.item}>{t.label}{mark ? ` · ${MARKS[mark]}` : ''}</option>
        {/each}
        {#if current && !listed.includes(current)}<option value={current.item}>{current.label}</option>{/if}
      </Select>
    </div>
    {#if !listed.length}<p class="muted">Nothing matches the filter.</p>{/if}
    {#if current}
      <div class="fields">
        <h3>{current.label}</h3>
        {#each current.fields as f (f.name)}
          {@const value = shown(texts, drafts, current.item, f.name)}
          <div class="one">
            {#if f.name === 'title' || f.name === 'summary'}
              <Field label={f.name === 'title' ? 'Title' : 'Summary'}>
                <TextInput value={value} ontext={(t) => type(f.name, t)} />
              </Field>
            {:else}
              <AreaField label="Description" mono={false} rows={6} value={value} oninput={(t) => type(f.name, t)} />
            {/if}
            {#if value !== f.original}
              <p class="was">
                The description says {f.original ? '“' + f.original + '”' : 'nothing'}.
                <Button small variant="link" onclick={() => type(f.name, f.original)}>Use that</Button>
              </p>
            {/if}
          </div>
        {/each}
      </div>
    {/if}
    {#if error}<p class="err" role="alert">{error}</p>{/if}
  {/if}
  {#snippet actions()}
    <Button type="button" onclick={onclose}>{changes.length ? 'Cancel' : 'Close'}</Button>
    <Button variant="primary" disabled={busy || !changes.length} loading={busy} onclick={() => void save()}>
      {changes.length ? `Save ${plural(changes.length, 'text')}` : 'Save'}
    </Button>
  {/snippet}
</Modal>

<style>
  .muted { color: var(--muted); font-size: var(--fs-sm); }
  code { font-size: var(--fs-sm); }
  .pick { display: flex; flex-wrap: wrap; gap: var(--sp-1-5); align-items: center; }
  .pick :global(select) { flex: 2 1 220px; min-width: 0; }
  .fields { display: flex; flex-direction: column; gap: var(--sp-2-5); min-width: 0; }
  h3 { margin: 0; font-size: var(--fs-md); overflow-wrap: anywhere; }
  .one { display: flex; flex-direction: column; gap: var(--sp-0-5); }
  .was { margin: 0; color: var(--muted); font-size: var(--fs-sm); overflow-wrap: anywhere; }
</style>
