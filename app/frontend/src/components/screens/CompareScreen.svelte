<script module lang="ts">
  // What was being compared, kept while the app runs so a look at another tab does not lose it.
  interface Ref {
    kind: string; collection?: string; request?: string; version?: string; name?: string
    env?: string; flow?: string; run?: string; text?: string
  }
  const kept: { a: Ref | null; b: Ref | null; key: string; ignore: string[]; all: boolean } = { a: null, b: null, key: '', ignore: [], all: false }
</script>

<script lang="ts">
  // Two things side by side: two sends, two environments, two saved runs or pasted texts. Go compares them.
  import { onMount } from 'svelte'
  import { CompareService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import ToolPage from '../display/ToolPage.svelte'
  import Pill from '../display/Pill.svelte'
  import Icon from '../display/Icon.svelte'
  import Button from '../ui/Button.svelte'
  import CopyButton from '../ui/CopyButton.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import SearchField from '../ui/SearchField.svelte'
  import Modal from '../ui/Modal.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import { errorText } from '$lib/app/errors'

  interface Choice { ref: Ref; title: string; sub: string }
  interface Choices { responses: Choice[]; envs: Choice[]; runs: Choice[]; start: Choice[] }
  interface Row { path: string; kind: string; old: string; new: string; ignore?: string }
  interface Result {
    a: Choice; b: Choice
    view: {
      rows: Row[]; changed: number; onlyA: number; onlyB: number; ignored: number; left: { pattern: string; name: string }[]
      more: number; list?: string; keys: string[]; key: string; markdown: string
    }
  }

  const SIDES = ['a', 'b'] as const
  const KINDS = [{ id: 'response', label: 'Saved send' }, { id: 'env', label: 'Environment' }, { id: 'run', label: 'Saved run' }, { id: 'paste', label: 'Paste' }]
  const TONE = { a: 'var(--c-blue)', b: 'var(--c-purple)' }

  let choices = $state<Choices>({ responses: [], envs: [], runs: [], start: [] })
  let a = $state<Ref | null>(kept.a)
  let b = $state<Ref | null>(kept.b)
  let key = $state(kept.key)
  let ignore = $state<string[]>(kept.ignore)
  let all = $state(kept.all)
  let result = $state<Result | null>(null)
  let heads = $state<{ a: Choice | null; b: Choice | null }>({ a: null, b: null })
  let picking = $state<'a' | 'b' | null>(null)
  let kind = $state('response')
  let query = $state('')
  let pasted = $state('')
  let asked = 0

  const list = $derived(
    (kind === 'response' ? choices.responses : kind === 'env' ? choices.envs : choices.runs).filter((c) => (c.title + ' ' + c.sub).toLowerCase().includes(query.trim().toLowerCase())),
  )
  const keyItems = $derived([...(result?.view.keys ?? []), 'position'].map((k) => ({ id: k, label: k })))

  // The choice of a side, as it is headed on the page.
  function heading(ref: Ref | null): Choice | null {
    if (!ref) return null
    if (ref.kind === 'paste') {
      const lines = (ref.text ?? '').trimEnd().split('\n').length
      return { ref, title: 'Pasted text', sub: lines === 1 ? '1 line' : `${lines} lines` }
    }
    const same = (c: Choice) => c.ref.kind === ref.kind && c.ref.request === ref.request && c.ref.name === ref.name && c.ref.version === ref.version && c.ref.env === ref.env && c.ref.run === ref.run
    return [...choices.responses, ...choices.envs, ...choices.runs].find(same) ?? null
  }

  async function compare() {
    Object.assign(kept, { a: $state.snapshot(a), b: $state.snapshot(b), key, ignore: $state.snapshot(ignore), all })
    heads = { a: heading(a), b: heading(b) }
    const n = ++asked
    if (!a || !b) {
      result = null
      return
    }
    try {
      const r = (await CompareService.Compare(a as never, b as never, { key, ignore, all })) as unknown as Result
      if (n !== asked) return
      result = r
      heads = { a: r.a, b: r.b }
    } catch (e) {
      if (n === asked) result = null
      ui.toast(errorText(e), 'error')
    }
  }

  function open(side: 'a' | 'b') {
    picking = side
    const ref = side === 'a' ? a : b
    kind = ref?.kind ?? 'response'
    pasted = ref?.kind === 'paste' ? (ref.text ?? '') : ''
    query = ''
  }
  // Another pair of things has its own lists and ignored places.
  function put(ref: Ref) {
    if (picking === 'a') a = ref
    else b = ref
    picking = null
    key = ''
    ignore = []
    compare()
  }
  function swap() {
    ;[a, b] = [b, a]
    compare()
  }
  const leave = (pattern: string) => ((ignore = [...ignore, pattern]), compare())
  const take = (pattern: string) => ((ignore = ignore.filter((p) => p !== pattern)), compare())

  onMount(async () => {
    choices = (await CompareService.Choices()) as unknown as Choices
    if (!a && !b && choices.start.length === 2) [a, b] = [choices.start[0].ref, choices.start[1].ref]
    await compare()
  })
</script>

<ToolPage title="Compare" sub="Anything with anything" tone="var(--c-teal)">
  {#snippet actions()}
    <Button disabled={!a && !b} onclick={swap}><Icon name="undo" size="sm" />Swap sides</Button>
    <CopyButton text={result?.view.markdown ?? ''} what="the comparison as Markdown" label="Copy as Markdown" disabled={!result} />
  {/snippet}

  <div class="split s2">
    {#each SIDES as side (side)}
      {@const h = heads[side]}
      <section class="card row between" style:--edge={TONE[side]}>
        <div class="row who">
          <Pill tone={TONE[side]}>{side.toUpperCase()}</Pill>
          <span class="grow">
            <b>{h?.title ?? 'Nothing chosen'}</b>
            <small title={h?.sub}>{h?.sub ?? 'A saved send, an environment, a run or text'}</small>
          </span>
        </div>
        <Button variant="ghost" aria-label="{h ? 'Change' : 'Choose'} side {side.toUpperCase()}" onclick={() => open(side)}>{h ? 'Change…' : 'Choose…'}</Button>
      </section>
    {/each}
  </div>

  {#if result}
    {@const v = result.view}
    <div class="row wrap">
      <Pill tone="var(--c-amber)">{v.changed} changed</Pill>
      <Pill tone="var(--c-green)">{v.onlyB} only in B</Pill>
      <Pill tone="var(--c-red)">{v.onlyA} only in A</Pill>
      {#if v.ignored}<Pill tone="var(--muted)" icon="eye">{v.ignored} ignored</Pill>{/if}
      <span class="grow"></span>
      {#if v.keys.length}
        <small class="by">Match items of <span class="mono">{v.list ? `${v.list}[]` : 'the list'}</span> by</small>
        <Segmented items={keyItems} value={v.key} label="What list items are matched by" onpick={(id) => ((key = id), compare())} />
      {/if}
      <Segmented items={[{ id: 'changes', label: 'Only changes' }, { id: 'all', label: 'Everything' }]} value={all ? 'all' : 'changes'} label="What is listed" onpick={(id) => ((all = id === 'all'), compare())} />
    </div>

    <div class="card flush mono diff">
      {#each v.rows as r, i (i)}
        <div class="line-of {r.kind}">
          <span class="path">{r.path}</span>
          <span class="val">
            {#if r.kind === 'changed'}<del>{r.old}</del> → <ins>{r.new}</ins>
            {:else if r.kind === 'added'}{r.new}
            {:else}<b>{r.old}</b>{/if}
          </span>
          {#if r.ignore && r.kind !== 'same'}<span class="skip"><Button variant="link" aria-label="Ignore {r.path}" onclick={() => leave(r.ignore!)}>ignore</Button></span>{/if}
        </div>
      {/each}
      {#each v.left as l (l.pattern)}
        <div class="line-of left">
          <span class="path">{l.name}</span>
          <span class="val">ignored · <Button variant="link" aria-label="Stop ignoring {l.name}" onclick={() => take(l.pattern)}>stop ignoring</Button></span>
        </div>
      {/each}
      {#if !v.changed && !v.onlyA && !v.onlyB}<div class="line-of"><span class="path">Nothing differs</span><span class="val"></span></div>{/if}
    </div>
    {#if v.more}<p class="muted small">{v.more} more places are not listed.</p>{/if}
  {:else}
    <p class="muted">Choose two things to compare: saved sends, environments, saved runs or pasted text.</p>
  {/if}
</ToolPage>

{#if picking}
  <Modal title="Choose side {picking.toUpperCase()}" onclose={() => (picking = null)} width={560} guard={false}>
    <div class="pick">
      <Segmented items={KINDS} value={kind} label="What kind of thing" onpick={(id) => ((kind = id), (query = ''))} />
      {#if kind === 'paste'}
        <textarea class="mono" bind:value={pasted} rows="10" spellcheck="false" aria-label="The text to compare" placeholder="Paste JSON or any text"></textarea>
      {:else}
        <SearchField bind:value={query} placeholder="Filter" label="Filter the list" />
        <div class="options">
          {#each list as c, i (i)}
            <!-- Every saved send has the same title: the line that tells them apart is the one to show. -->
            <button type="button" class="opt" onclick={() => put(c.ref)}>
              {#if c.ref.kind === 'response'}<span>{c.sub}</span>{:else}<b>{c.title}</b><small>{c.sub}</small>{/if}
            </button>
          {:else}
            <p class="muted">{kind === 'response' ? 'No saved send yet. Send a request with saving on, then choose it here.' : kind === 'run' ? 'No saved run yet. Run a flow first.' : 'No environment yet.'}</p>
          {/each}
        </div>
      {/if}
    </div>
    {#snippet actions()}
      <Button onclick={() => (picking = null)}>Cancel</Button>
      {#if kind === 'paste'}<Button variant="primary" disabled={!pasted.trim()} onclick={() => put({ kind: 'paste', text: pasted })}>Use this text</Button>{/if}
    {/snippet}
  </Modal>
{/if}

<style>
  .who { min-width: 0; flex: 1; }
  .who small { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .by { display: inline-flex; gap: var(--sp-1); align-items: center; }
  .line-of { display: grid; grid-template-columns: 300px minmax(0, 1fr) max-content; gap: var(--sp-3); padding: var(--sp-2) calc(var(--sp-3) + var(--sp-0-5)); border-top: 1px solid var(--line); }
  .line-of:first-child { border-top: 0; }
  .path, .val { min-width: 0; overflow-wrap: anywhere; }
  .val b { font-weight: var(--fw-normal); }
  .changed { background: color-mix(in srgb, var(--c-amber) 10%, transparent); }
  .added { background: color-mix(in srgb, var(--c-green) 14%, transparent); }
  .removed { background: color-mix(in srgb, var(--fail) 12%, transparent); }
  .left { color: var(--muted); }
  del { background: color-mix(in srgb, var(--fail) 25%, transparent); text-decoration: line-through; border-radius: var(--r-sm); }
  ins { background: color-mix(in srgb, var(--c-green) 28%, transparent); text-decoration: none; border-radius: var(--r-sm); }
  .skip { opacity: 0; }
  .line-of:hover .skip, .line-of:focus-within .skip { opacity: 1; }
  .pick { display: flex; flex-direction: column; gap: var(--sp-3); }
  .options { display: flex; flex-direction: column; max-height: 320px; overflow: auto; }
  .opt { display: flex; flex-direction: column; align-items: flex-start; gap: var(--sp-0-5); padding: var(--sp-2); background: none; border: 0; border-radius: var(--r-md); color: var(--text); font: inherit; text-align: left; cursor: pointer; }
  .opt:hover { background: var(--tint-hover); }
  .opt small { color: var(--muted); font-size: var(--fs-sm); }
  textarea { box-sizing: border-box; width: 100%; resize: vertical; }
  @container (max-width: 700px) {
    .line-of { grid-template-columns: minmax(0, 1fr); gap: var(--sp-0-5); }
  }
</style>
