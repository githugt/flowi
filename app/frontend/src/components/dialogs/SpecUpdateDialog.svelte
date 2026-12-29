<script lang="ts">
  import { tick, untrack } from 'svelte'
  import Modal from '../ui/Modal.svelte'
  import Button from '../ui/Button.svelte'
  import Checkbox from '../ui/Checkbox.svelte'
  import FoldSection from '../ui/FoldSection.svelte'
  import IconButton from '../ui/IconButton.svelte'
  import PathField from '../ui/PathField.svelte'
  import RadioGroup from '../ui/RadioGroup.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import Icon from '../display/Icon.svelte'
  import Status from '../display/Status.svelte'
  import Verb from '../display/Verb.svelte'
  // Update from spec and Check for changes: import a kept spec again with its overlays, from the kept copy or a newer
  // document. The preview is a review (Go works it out, bridge/spec_review.go): every change the newer spec makes to the
  // API sorted breaking, safe and info, what each one reaches in this collection (requests, flow steps, hooks), and what
  // updating would write. Requests it replaces keep your edits, checks, extractions and hooks. Check for changes is the
  // same review with nothing to write; "Update from this…" turns it into the update. A breaking update waits for the tick.
  import { ManagerService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { errorText } from '$lib/app/errors'
  import { app } from '$lib/app/app.svelte'
  import { changesNode } from '$lib/collection/changes'
  import { collectionsOf } from '$lib/flow/reach'
  import { ackLabel, canUpdate, chanceOf, filterItems, groupRows, moveChange, reachHeading, reachVerb, severityOf, shownChange, visibleRows, type ReviewFilter } from '$lib/collection/specupdate'
  import type { KeptSpec, SpecUpdate } from '$lib/app/types'

  let { collection, spec, mode: opened = 'update', onclose }: { collection: string; spec: KeptSpec; mode?: 'update' | 'check'; onclose: () => void } = $props()

  let mode = $state(untrack(() => opened))
  let from = $state<'kept' | 'newer'>(untrack(() => (opened === 'check' ? 'newer' : 'kept')))
  const SOURCES = [
    { value: 'kept', label: 'The kept copy' },
    { value: 'newer', label: 'A newer version of the spec (it becomes the kept copy)' },
  ] as const
  let source = $state('')
  let preview = $state<SpecUpdate | null>(null)
  let written = $state(false)
  let error = $state('')
  let busy = $state(false)
  let filter = $state<ReviewFilter>('all')
  let picked = $state(0)
  let ticked = $state(false)
  let list = $state<HTMLElement>()
  const id = $props.id()

  const step = $derived(written ? 'done' : preview ? 'review' : 'choose')
  const STEPS = [
    ['choose', 'Choose'],
    ['review', 'Review'],
    ['done', 'Done'],
  ] as const
  const review = $derived(preview?.review)
  const rows = $derived(review ? visibleRows(review, filter) : [])
  const groups = $derived(groupRows(rows))
  const shown = $derived(shownChange(rows, picked))
  const nothing = $derived(preview && !preview.added.length && !preview.changed.length && !preview.removed.length && !review?.changes.length)
  const asking = $derived(mode === 'update' && !!review && review.breaking > 0)
  const name = $derived(spec.spec.split('/').pop() ?? spec.spec)

  async function look() {
    error = ''
    preview = null
    ticked = false
    filter = 'all'
    picked = 0
    busy = true
    try {
      const from_ = from === 'kept' ? '' : source
      preview = mode === 'check' ? await ManagerService.CheckSpecChanges(collection, spec.name, from_) : await ManagerService.PreviewSpecUpdate(collection, spec.name, from_)
      await tick()
      list?.focus()
    } catch (e) {
      error = errorText(e)
    } finally {
      busy = false
    }
  }

  // Check for changes only read the spec. Update from this… asks Go to prepare the write, and shows the same review.
  async function toUpdate() {
    error = ''
    busy = true
    try {
      preview = await ManagerService.PreviewSpecUpdate(collection, spec.name, preview?.source ?? '')
      mode = 'update'
      ticked = false
    } catch (e) {
      error = errorText(e)
    } finally {
      busy = false
    }
  }

  async function apply() {
    busy = true
    try {
      await ManagerService.ApplySpecUpdate(collection, spec.name, preview?.source ?? '', ticked)
      written = true
    } catch (e) {
      error = errorText(e)
    } finally {
      busy = false
    }
  }

  // The arrow keys move through the changes the chip shows; Space ticks that they were read (the box is out of the way of a hand on the list).
  function keys(e: KeyboardEvent) {
    if (e.key === ' ' && asking) {
      e.preventDefault()
      ticked = !ticked
      return
    }
    const to = moveChange(rows, shown?.index ?? -1, e.key)
    if (to === null) return
    e.preventDefault()
    picked = to
    void tick().then(() => list?.querySelector('[aria-selected="true"]')?.scrollIntoView({ block: 'nearest' }))
  }

  function openChanges() {
    onclose()
    app.openScreen(changesNode(collection), `Changes · ${collectionsOf(app.tree?.roots ?? []).find((c) => c.id === collection)?.label ?? ''}`)
  }
</script>

{#snippet files(title: string, names: string[])}
  {#if names.length}
    <h4>{title} ({names.length})</h4>
    <ul class="files">{#each names as f (f)}<li><code>{f}</code></li>{/each}</ul>
  {/if}
{/snippet}

<Modal title={mode === 'check' ? 'Check for changes' : 'Update from spec'} width="min(940px, 100%)" height="min(620px, calc(100vh - 80px))" maxHeight="calc(100vh - 80px)" bare frame {onclose}>
  <header class="head">
    <h2>{mode === 'check' ? 'Check for changes' : 'Update from spec'}</h2>
    <span class="muted"><code>{name}</code></span>
    <span class="sp"></span>
    <ol class="steps" aria-label="Steps">
      {#each STEPS as [key, label], i (key)}
        {#if i > 0}<li class="between" aria-hidden="true"><Icon name="chevr" size="xs" /></li>{/if}
        <li class="step" class:on={step === key} class:past={STEPS.findIndex((s) => s[0] === step) > i} aria-current={step === key ? 'step' : undefined}><b>{i + 1}</b>{label}</li>
      {/each}
    </ol>
    <IconButton icon="close" label="Close" onclick={onclose} />
  </header>

  {#if step === 'choose'}
    <div class="choose">
      <p class="muted">
        {#if mode === 'check'}Compares a newer version of <code>{name}</code> with the copy Flowi keeps, and says what it changes. Nothing is written.{:else}Imports <code>{name}</code> again{spec.overlays.length ? `, with ${spec.overlays.join(', ')}` : ''}. Requests keep what you changed and what only Flowi has (checks, extractions, hooks, settings).{/if}
      </p>
      {#if mode === 'update'}
        <RadioGroup label="Update from" value={from} options={SOURCES} onchange={(v) => (from = v as typeof from)} />
      {/if}
      {#if from === 'newer'}
        <PathField bind:value={source} kind="file" label="File, or an http(s) URL" title="Choose the newer spec" />
        <p class="note"><Icon name="info" size="sm" /><span>Swagger 2.0 and OpenAPI 3 both work, in either order: a Swagger file is converted in memory to compare, and your files are not changed. Vendor extensions and OAuth flows are not compared. The newer file is only read, until you press Update.</span></p>
      {/if}
      {#if error}<p class="err" role="alert">{error}</p>{/if}
    </div>
  {:else if step === 'review' && preview && review}
    {#if error}<p class="err pad" role="alert">{error}</p>{/if}
    <div class="review" class:wide={review.changes.length > 0}>
      {#if review.changes.length}
        <div class="left">
          <div class="top">
            <b>{review.heading || name}</b>
            {#if review.breaking}<Status tone="bad">{review.breaking} breaking</Status>{:else}<Status tone="ok">0 breaking</Status>{/if}
            <Status tone="ok">{review.safe} safe</Status>
            <Status tone="info">{review.info} info</Status>
          </div>
          {#if review.breaking === 0}<p class="note ok"><Icon name="check" size="sm" /><span><b>Nothing here can break a caller.</b> New operations, optional fields and deprecations.</span></p>{/if}
          <div class="chips"><Segmented items={filterItems(review)} value={filter} onpick={(f) => (filter = f as ReviewFilter)} label="Show changes" /></div>
          <div class="list" role="listbox" tabindex="0" aria-label="Changes" aria-activedescendant={shown ? `${id}-c${shown.index}` : undefined} bind:this={list} onkeydown={keys}>
            {#each groups as g (g[0].index)}
              <div role="group" aria-label={g[0].change.operation}>
                <div class="op" aria-hidden="true">{#if g[0].change.method}<Verb verb={g[0].change.method} compact />{/if}<code>{g[0].change.path}</code></div>
                {#each g as r (r.index)}
                  {@const sev = severityOf(r.change.severity)}
                  <!-- svelte-ignore a11y_click_events_have_key_events -- the listbox takes the keys, and shows the row it is on -->
                  <div id="{id}-c{r.index}" role="option" tabindex="-1" aria-selected={shown?.index === r.index} class="row" class:on={shown?.index === r.index} onclick={() => (picked = r.index)}>
                    <span class="sev"><Status tone={sev.tone}>{sev.word}</Status></span><span class="txt">{r.change.text}</span>
                  </div>
                {/each}
              </div>
            {:else}
              <p class="muted pad">No change of this kind.</p>
            {/each}
          </div>
        </div>
      {/if}
      <div class="right">
        {#if shown}
          <h3 class="eyebrow">{reachHeading(shown.change)}</h3>
          <p class="what">{shown.change.text}</p>
          {#if shown.change.reach.length}
            <ul class="places" aria-label="Where it reaches">
              {#each shown.change.reach as r (r.kind + '\n' + r.name + '\n' + r.detail)}
                {@const chance = chanceOf(r)}
                <li>
                  <span class="line"><Verb verb={reachVerb(r, shown.change)} compact /><span class="nm">{r.name}</span><Status tone={chance.tone}>{chance.word}</Status></span>
                  <span class="how muted">{r.detail}</span>
                </li>
              {/each}
            </ul>
          {/if}
        {:else if review.compared}
          <p class="what">{review.heading || name}</p>
          <p class="note ok"><Icon name="check" size="sm" /><span><b>The new description changes nothing a caller sees.</b> The files below are still imported again.</span></p>
        {:else}
          <p class="muted">The kept copy is imported again. Nothing in the description changed, so nothing can break.</p>
        {/if}
        <h3 class="eyebrow">If you update</h3>
        <dl class="sum">
          {#each review.summary as row (row.label)}<dt>{row.label}</dt><dd>{row.text}</dd>{/each}
        </dl>
        {#if nothing}<p class="muted">Nothing changes: the collection already says what the spec says.</p>{/if}
        <FoldSection name="spec-update-files" title="Files it writes">
          {@render files('Added', preview.added)}
          {@render files('Changed', preview.changed)}
          {@render files('Removed', preview.removed)}
        </FoldSection>
        {#if preview.notes.length}
          <h4>Notes</h4>
          <ul class="notes">{#each preview.notes as n (n)}<li>{n}</li>{/each}</ul>
        {/if}
        <p class="muted small">The changes appear in Changes, so you can read the files before keeping them.</p>
      </div>
    </div>
  {:else if step === 'done' && review}
    <div class="choose">
      <p class="note ok" role="status"><Icon name="check" size="sm" /><span>{review.done}</span></p>
      <p class="muted">Where to look next</p>
      <div class="next"><Button onclick={openChanges}>Open Changes</Button></div>
    </div>
  {/if}

  <footer class="foot">
    {#if step === 'review' && mode === 'check'}
      <span class="muted grow">Nothing is written in this view.</span>
    {:else if step === 'review' && asking && review}
      <span class="grow"><Checkbox bind:checked={ticked}>{ackLabel(review.breaking)}</Checkbox></span>
    {:else}
      <span class="grow"></span>
    {/if}
    {#if step === 'done'}
      <Button variant="primary" onclick={onclose}>Close</Button>
    {:else if step === 'review' && review && preview}
      <Button type="button" onclick={onclose}>Cancel</Button>
      {#if mode === 'check'}
        <Button variant="primary" loading={busy} onclick={toUpdate}>Update from this…</Button>
      {:else if !nothing}
        <Button variant={review.breaking ? 'danger' : 'primary'} loading={busy} disabled={!canUpdate(review, ticked, busy)} title={asking && !ticked ? 'Tick the box once you have read the breaking changes' : undefined} onclick={apply}>{review.action}</Button>
      {/if}
    {:else}
      <Button type="button" onclick={onclose}>Cancel</Button>
      <Button variant="primary" loading={busy} disabled={from === 'newer' && !source.trim()} onclick={look}>Preview</Button>
    {/if}
  </footer>
</Modal>

<style>
  .head, .foot, .choose, .review { box-sizing: border-box; }
  .head { display: flex; align-items: center; gap: var(--sp-2-5); padding: var(--sp-3) var(--sp-4); border-bottom: 1px solid var(--line); flex: none; }
  .head h2 { margin: 0; font-size: var(--fs-lg); font-weight: var(--fw-strong); }
  .sp, .grow { flex: 1; }
  .steps { display: flex; align-items: center; gap: var(--sp-1-5); margin: 0; padding: 0; list-style: none; color: var(--muted); font-size: var(--fs-sm); }
  .step { display: inline-flex; align-items: center; gap: var(--sp-1-5); }
  .step b { display: inline-grid; place-items: center; width: 18px; height: 18px; border-radius: 50%; box-shadow: inset 0 0 0 1px var(--line); font-size: var(--fs-xs); font-weight: var(--fw-bold); }
  .step.on { color: var(--text); font-weight: var(--fw-strong); }
  .step.on b { background: var(--accent); color: var(--on-accent); box-shadow: none; }
  .step.past b { background: var(--ok-t); color: var(--ok-text); box-shadow: none; }
  .between { display: inline-flex; }
  .choose { flex: 1; min-height: 0; overflow: auto; padding: var(--sp-4); display: flex; flex-direction: column; gap: var(--sp-3); }
  .choose p { margin: 0; }
  .review { flex: 1; min-height: 0; overflow: hidden; display: grid; grid-template-columns: minmax(0, 1fr); }
  .review.wide { grid-template-columns: minmax(0, 1.25fr) minmax(0, 1fr); }
  .left { display: flex; flex-direction: column; min-height: 0; border-right: 1px solid var(--line); }
  .top { display: flex; align-items: center; flex-wrap: wrap; gap: var(--sp-2); padding: var(--sp-3) var(--sp-4) 0; }
  .chips { padding: var(--sp-2) var(--sp-4); flex: none; }
  .left > .note { margin: var(--sp-2) var(--sp-4) 0; }
  .list { flex: 1; min-height: 0; overflow: auto; padding-bottom: var(--sp-2); outline: none; }
  .list:focus-visible { box-shadow: inset 0 0 0 2px var(--accent); }
  .op { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-2) var(--sp-4) var(--sp-0-5); color: var(--muted); font-size: var(--fs-sm); }
  .row { display: flex; align-items: flex-start; gap: var(--sp-2); padding: var(--sp-1-5) var(--sp-4) var(--sp-1-5) var(--sp-6); cursor: pointer; }
  .row:hover { background: var(--tint-hover); }
  .row.on { background: var(--tint-sel); }
  .sev { flex: none; min-width: 84px; }
  .txt { min-width: 0; overflow-wrap: anywhere; }
  .right { min-height: 0; overflow: auto; padding: var(--sp-4); display: flex; flex-direction: column; gap: var(--sp-2); }
  .right > * { margin: 0; }
  .eyebrow:not(:first-child) { margin-top: var(--sp-3); }
  .what { font-weight: var(--fw-strong); overflow-wrap: anywhere; }
  .places { margin: 0; padding: 0; list-style: none; border: 1px solid var(--line); border-radius: var(--r-md); background: var(--panel); }
  .places li { display: flex; flex-direction: column; gap: var(--sp-0-5); padding: var(--sp-1-5) var(--sp-3); }
  .places li + li { border-top: 1px solid var(--line); }
  .line { display: flex; align-items: center; gap: var(--sp-2); }
  .nm { flex: 1; min-width: 0; overflow-wrap: anywhere; }
  .how { font-size: var(--fs-sm); overflow-wrap: anywhere; padding-left: var(--sp-1); }
  .sum { display: grid; grid-template-columns: max-content minmax(0, 1fr); gap: var(--sp-1) var(--sp-3); margin: 0; font-size: var(--fs-sm); }
  .sum dt { color: var(--muted); }
  .sum dd { margin: 0; }
  h4 { margin: var(--sp-2) 0 0; font-size: var(--fs-xs); font-weight: var(--fw-bold); letter-spacing: var(--ls-caps); text-transform: uppercase; color: var(--muted); }
  .files, .notes { margin: 0; padding-left: calc(var(--sp-4) + var(--sp-0-5)); display: flex; flex-direction: column; gap: var(--sp-0-5); }
  .notes li { color: var(--muted); font-size: var(--fs-sm); }
  code { font-size: var(--fs-sm); }
  .muted { color: var(--muted); font-size: var(--fs-sm); }
  .small { font-size: var(--fs-sm); }
  .pad { padding: var(--sp-3) var(--sp-4); margin: 0; }
  .note { display: flex; align-items: flex-start; gap: var(--sp-2); padding: var(--sp-2) var(--sp-3); border-radius: var(--r-md); background: var(--info-t); font-size: var(--fs-sm); }
  .note.ok { background: var(--ok-t); }
  .next { display: flex; gap: var(--sp-2); flex-wrap: wrap; }
  .foot { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-2-5) var(--sp-4); border-top: 1px solid var(--line); background: var(--chrome); flex: none; }
</style>
