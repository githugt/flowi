<script lang="ts">
  // Publish documentation: the collection as a folder of plain HTML pages, for people who do not have Flowi. One dialog
  // from the collection page (Documents) and from a notebook's Export menu (which starts with only the notebooks ticked).
  // What goes in, which folder, and the list of pages that would be written, shown before anything is: the list and the
  // refusal of a folder come from Go (DocsService.Preview), and Publish writes what the list showed. It only writes
  // files; hosting them is the person's. Credential-named values are redacted in the pages by the library.
  // Before: a collection could be turned into a site only with `flowi export docs` on the command line, blind.
  import { onDestroy, onMount } from 'svelte'
  import { errorText } from '$lib/app/errors'
  import { debounced } from '$lib/app/debounce'
  import { latest } from '$lib/app/latest'
  import { docsChoiceFor, type DocsAsk, type DocsChoice, type DocsPreview, type DocsPublished, type DocsRequest } from '$lib/collection/docspublish'
  import { DocsService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import CopyButton from '../ui/CopyButton.svelte'
  import Modal from '../ui/Modal.svelte'
  import PathField from '../ui/PathField.svelte'
  import Icon from '../display/Icon.svelte'

  let { ask, onclose }: { ask: DocsRequest; onclose: () => void } = $props()

  /** How long the list waits for a pause in typing the folder before it asks Go again. */
  const PAUSE_MS = 250

  let info = $state<DocsAsk | null>(null)
  let loadError = $state('')
  // The boxes the person ticked; a kind the collection has none of stays unticked and cannot be ticked.
  let ticked = $state<DocsChoice>(docsChoiceFor(undefined))
  let folder = $state('')
  let preview = $state<DocsPreview | null>(null)
  let looking = $state(false)
  let error = $state('')
  let busy = $state(false)
  let published = $state<DocsPublished | null>(null)

  const has = $derived({ requests: info?.requests ?? 0, flows: info?.flows ?? 0, notebooks: info?.notebooks ?? 0 })
  const choice = $derived<DocsChoice>({ requests: ticked.requests && has.requests > 0, flows: ticked.flows && has.flows > 0, notebooks: ticked.notebooks && has.notebooks > 0 })
  const canPublish = $derived(!!preview && !looking && !preview.problem && preview.listing.total > 0 && !busy && !published)

  const newest = latest()
  async function look() {
    const current = newest()
    looking = true
    try {
      const next = await DocsService.Preview(ask.scope, choice, folder)
      if (!current()) return
      preview = next
      error = ''
    } catch (e) {
      if (!current()) return
      preview = null
      error = errorText(e)
    } finally {
      if (current()) looking = false
    }
  }
  const later = debounced(look, PAUSE_MS)
  onDestroy(() => later.cancel())

  onMount(async () => {
    ticked = docsChoiceFor(ask.only)
    try {
      info = await DocsService.Ask(ask.scope)
      folder = info.folder
      void look()
    } catch (e) {
      loadError = errorText(e)
    }
  })

  // A change of a box or of the folder asks Go for the list again, once the typing pauses.
  $effect(() => {
    void [choice.requests, choice.flows, choice.notebooks, folder]
    if (info && !published) later()
  })

  async function publish() {
    if (!canPublish) return
    busy = true
    error = ''
    try {
      published = await DocsService.Publish(ask.scope, choice, folder)
    } catch (e) {
      error = errorText(e)
    } finally {
      busy = false
    }
  }

  async function reveal() {
    try {
      await DocsService.Reveal()
    } catch (e) {
      error = errorText(e)
    }
  }

  const KINDS = [
    { key: 'requests', label: 'Requests', hint: '' },
    { key: 'flows', label: 'Flows', hint: '' },
    { key: 'notebooks', label: 'Notebooks', hint: 'with the results they last had' },
  ] as const
</script>

<Modal title="Publish documentation" width={780} scroll {onclose} onsubmit={() => void publish()}>
  {#snippet badge()}{#if info}<span class="coll">{info.name}</span>{/if}{/snippet}
  {#if loadError}
    <p class="bad" role="alert">{loadError}</p>
  {:else if !info}
    <p class="muted" role="status">Opening…</p>
  {:else}
    <div class="cols">
      <fieldset class="side" disabled={!!published}>
        <legend class="cap">Include</legend>
        {#each KINDS as k (k.key)}
          <Checkbox checked={choice[k.key]} disabled={has[k.key] === 0} onchange={(v) => (ticked[k.key] = v)}>
            {k.label} <span class="muted">({has[k.key]}{k.hint && has[k.key] ? `, ${k.hint}` : ''})</span>
          </Checkbox>
        {/each}
        <PathField bind:value={folder} label="Write it to" title="Choose the folder for the site" />
        <p class="muted hint">Created if it is not there. A relative path is inside this collection's folder.</p>
        {#if preview?.problem}<p class="bad" role="alert">{preview.problem}</p>{/if}
        <p class="note"><Icon name="info" size="sm" /><span>Values of fields named like a credential (token, secret, password, key…) are written as <code>(redacted)</code>. The site has no scripts and no external links, so it can be opened from a folder or put on any web host. Nothing is posted anywhere.</span></p>
      </fieldset>

      <div class="list" aria-busy={looking}>
        <div class="cap">What will be written{#if preview && !preview.problem}<span class="muted"> · {preview.listing.summary}</span>{/if}</div>
        {#if preview && !preview.problem}
          <p class="muted where">To <code>{preview.folder}</code></p>
          <ul class="tree" aria-label="Pages that will be written">
            {#each preview.listing.groups as g (g.name)}
              {#if g.name === ''}
                {#each g.files as f (f.path)}
                  <li class="file"><code>{f.path}</code>{#if f.note}<span class="muted">{f.note}</span>{/if}{#if f.replaces}<span class="replaces">replaces</span>{/if}</li>
                {/each}
              {:else}
                <li>
                  <details>
                    <summary><Icon name="chevr" size="xs" /><code>{g.name}</code><span class="muted">{g.note}</span></summary>
                    <ul class="pages">
                      {#each g.files as f (f.path)}
                        <li class="file"><code>{f.path.slice(g.name.length)}</code>{#if f.replaces}<span class="replaces">replaces</span>{/if}</li>
                      {/each}
                      {#if g.more}<li class="file muted">and {g.more} more</li>{/if}
                    </ul>
                  </details>
                </li>
              {/if}
            {/each}
          </ul>
        {:else if preview?.problem}
          <p class="muted">Nothing will be written until that is sorted out.</p>
        {:else if looking}
          <p class="muted" role="status">Listing the pages…</p>
        {/if}
        {#if published}
          <p class="done" role="status"><Icon name="check" size="sm" /><span><b>{published.message}</b></span></p>
        {/if}
      </div>
    </div>
    {#if error}<p class="bad" role="alert">{error}</p>{/if}
  {/if}
  {#snippet actions()}
    {#if published}
      {#if published.canReveal}<Button type="button" onclick={reveal}>Open folder</Button>{/if}
      <CopyButton type="button" text={published.folder} what="the folder path" label="Copy path" />
      <Button type="button" variant="primary" onclick={onclose}>Done</Button>
    {:else}
      <Button type="button" variant="ghost" onclick={onclose}>Cancel</Button>
      <Button type="submit" variant="primary" loading={busy} disabled={!canPublish}>Publish to folder</Button>
    {/if}
  {/snippet}
</Modal>

<style>
  .coll { margin-left: var(--sp-2); color: var(--muted); font-weight: var(--fw-normal); font-size: var(--fs-sm); }
  .cols { display: grid; grid-template-columns: repeat(auto-fit, minmax(16rem, 1fr)); gap: var(--sp-4); }
  .side { display: flex; flex-direction: column; gap: var(--sp-2); min-width: 0; margin: 0; padding: 0; border: 0; }
  .cap { color: var(--muted); font-size: var(--fs-sm); padding: 0; margin-bottom: var(--sp-1); }
  .muted { color: var(--muted); }
  .hint { margin: 0; font-size: var(--fs-sm); }
  .bad { margin: 0; color: var(--fail-text); font-size: var(--fs-sm); }
  .note { display: flex; gap: var(--sp-2); margin: 0; padding: var(--sp-2) var(--sp-2-5); border-radius: var(--r-md); background: var(--tint-hover); color: var(--muted); font-size: var(--fs-sm); }
  .note :global(svg) { margin-top: var(--sp-0-5); }
  .list { min-width: 0; display: flex; flex-direction: column; gap: var(--sp-1-5); }
  .where { margin: 0; font-size: var(--fs-sm); overflow-wrap: anywhere; }
  .tree { list-style: none; margin: 0; padding: var(--sp-1-5) var(--sp-2); max-height: 22rem; overflow: auto; border: 1px solid var(--line); border-radius: var(--r-md); font-size: var(--fs-sm); }
  .pages { list-style: none; margin: 0; padding: 0 0 0 var(--sp-4); }
  .file { display: flex; flex-wrap: wrap; gap: var(--sp-2); align-items: baseline; padding: var(--sp-0-5) 0; }
  .file code { overflow-wrap: anywhere; }
  summary { display: flex; align-items: center; gap: var(--sp-1-5); cursor: pointer; list-style: none; padding: var(--sp-0-5) 0; }
  summary::-webkit-details-marker { display: none; }
  details[open] summary :global(svg) { transform: rotate(90deg); }
  .replaces { color: var(--warn); }
  .done { display: flex; gap: var(--sp-2); align-items: center; margin: var(--sp-1) 0 0; padding: var(--sp-2) var(--sp-2-5); border-radius: var(--r-md); background: var(--ok-t); color: var(--ok-text); font-size: var(--fs-sm); overflow-wrap: anywhere; }
</style>
