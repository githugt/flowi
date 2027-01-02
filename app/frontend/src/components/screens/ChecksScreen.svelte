<script lang="ts">
  import Mark from '../display/Mark.svelte'
  import Icon from '../display/Icon.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import ToolPage from '../display/ToolPage.svelte'
  import Ring from '../display/Ring.svelte'
  import Pill from '../display/Pill.svelte'
  import Button from '../ui/Button.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import Dropdown from '../ui/Dropdown.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import Hint from '../display/Hint.svelte'
  // Two questions about the API descriptions you imported: how much of them do your flows use (coverage), and what would
  // a changed description break (before you import it). Neither writes anything. The first is answered as the screen
  // opens; the second when a description is dropped on it or chosen.
  import { onMount, untrack } from 'svelte'
  import { errorText } from '$lib/app/errors'
  import { latest } from '$lib/app/latest'
  import { app } from '$lib/app/app.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import Verb from '../display/Verb.svelte'
  import { ChecksService, SystemService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import type { CoverageView, OperationView, SpecChangeView } from '$lib/app/types'

  let targets = $state<{ id: string; label: string }[] | null>(null)
  let collection = $state('')
  let specs = $state<string[]>([])
  let spec = $state('')

  let coverage = $state<CoverageView | null>(null)
  let coverageBusy = $state(false)
  let coverageError = $state('')

  let typed = $state('')
  let typing = $state(false)
  let over = $state(false)
  let change = $state<SpecChangeView | null>(null)
  let changeBusy = $state(false)
  let changeError = $state('')
  let failUnder = $state(0)
  let allUnused = $state(false)

  onMount(async () => {
    targets = (await ChecksService.Targets())
    if (targets.length) collection = targets[0]!.id
  })

  // What was measured belongs to the collection it was measured for. Before: choosing another collection left the
  // numbers of the first on screen, and a slow answer could land under the wrong one.
  const loadSpecs = latest()
  const loadCoverage = latest()
  const loadChange = latest()
  let measuredFor = $state('')

  $effect(() => {
    const c = collection
    loadCoverage() // an answer still on its way for the previous collection is dropped
    loadChange()
    coverage = null
    coverageError = ''
    coverageBusy = false
    change = null
    changeError = ''
    changeBusy = false
    allUnused = false
    specs = []
    if (!c) return
    const current = loadSpecs()
    ChecksService.Specs(c).then((names) => {
      if (!current()) return
      specs = names as string[]
      spec = specs.length === 1 ? specs[0]! : ''
    })
    untrack(measure)
  })

  async function measure() {
    const current = loadCoverage()
    const label = targets?.find((t) => t.id === collection)?.label ?? ''
    coverageBusy = true
    coverageError = ''
    try {
      const got = (await ChecksService.Coverage(collection))
      if (!current()) return
      coverage = got
      measuredFor = label
    } catch (e) {
      if (!current()) return
      coverageError = errorText(e)
      coverage = null
    } finally {
      if (current()) coverageBusy = false
    }
  }

  // Compares what `ask` sends with the kept description, saying why when it cannot.
  async function compare(ask: () => Promise<SpecChangeView>) {
    if (specs.length > 1 && !spec) {
      changeError = 'Choose which kept description to compare with first.'
      return
    }
    const current = loadChange()
    changeBusy = true
    changeError = ''
    try {
      const got = await ask()
      if (!current()) return
      change = got
    } catch (e) {
      if (!current()) return
      changeError = errorText(e)
      change = null
    } finally {
      if (current()) changeBusy = false
    }
  }
  const compareRef = (ref: string) => compare(() => ChecksService.SpecChange(collection, spec, ref))
  async function browse() {
    let picked = ''
    try {
      picked = await SystemService.PickFile('A new description')
    } catch {
      // no dialogs in this build: the path is typed
    }
    if (picked) await compareRef(picked)
    else typing = true
  }
  async function drop(e: DragEvent) {
    e.preventDefault()
    over = false
    const file = e.dataTransfer?.files[0]
    if (file) await compare(async () => ChecksService.SpecChangeDropped(collection, spec, file.name, await file.text()))
  }
  // A file dropped beside the box would otherwise replace the window with the file.
  const keepWindow = (e: DragEvent) => e.dataTransfer?.types.includes('Files') && e.preventDefault()

  // A request no flow calls can be made the goal of a new flow. What was measured is measured again once that is done.
  let made = false
  function makeFlow(op: OperationView) {
    made = true
    ui.chain = { collection, request: op.id, label: op.request }
  }
  $effect(() => {
    if (ui.chain || !made) return
    made = false
    untrack(measure)
  })

  const pct = (part: number, whole: number) => (whole ? Math.round((part * 100) / whole) : 0)
  const unused = $derived(coverage?.operations.filter((o) => !o.used.length) ?? [])
  const used = $derived(coverage?.operations.filter((o) => o.used.length) ?? [])
  const belowThreshold = $derived(!!coverage && failUnder > 0 && pct(coverage.operationsUsed, coverage.operationsTotal) < failUnder)
  const rings = $derived(
    coverage
      ? [
          { tone: 'var(--c-amber)', title: 'operations used', part: coverage.operationsUsed, whole: coverage.operationsTotal, hint: 'Operations of the description that a flow calls' },
          { tone: 'var(--c-pink)', title: 'statuses seen', part: coverage.statusesSeen, whole: coverage.statusesTotal, hint: 'Documented statuses a saved run ever got: a flow that never ran leaves them unseen' },
          { tone: 'var(--c-green)', title: 'fields read', part: coverage.fieldsRead, whole: coverage.fieldsTotal, hint: 'Response fields a flow reads' },
        ]
      : [],
  )
  const share = (used: number, total: number) => (used === total ? 'var(--c-green)' : used / total > 0.5 ? 'var(--c-amber)' : 'var(--fail)')
  const sub = $derived.by(() => {
    if (!coverage) return coverageBusy ? 'Measuring…' : 'How much of an API your flows use'
    const n = coverage.operations.length
    return `${measuredFor} · ${n} ${n === 1 ? 'operation' : 'operations'}`
  })
  const FIRST_UNUSED = 6
</script>

<svelte:window ondragover={keepWindow} ondrop={keepWindow} />

<ToolPage title="API coverage" {sub} tone="var(--c-pink)">
  {#snippet actions()}
    {#if targets && targets.length > 4}
      <Dropdown title="Collection" options={targets.map((t) => ({ value: t.id, label: t.label }))} value={collection} onpick={(v) => (collection = v)} />
    {:else if targets?.length}
      <Segmented label="Collection" items={targets.map((t) => ({ id: t.id, label: t.label }))} value={collection} onpick={(v) => (collection = v)} />
    {/if}
  {/snippet}

  {#if targets && !targets.length}
    <EmptyState icon="checks" title="No collection to measure" hint="Import an OpenAPI description, then come back to see how much of it your flows use.">
      <Button variant="primary" onclick={() => app.openScreen('screen:import', 'Import')}>Import</Button>
    </EmptyState>
  {:else}
    {#if coverageError}<p class="banner bad" role="alert">{coverageError}</p>{/if}
    {#if coverage}
      {#if !coverage.operations.length}
        <!-- Before: "0 operations" and a line about imports, with no way on. -->
        <EmptyState icon="checks" title="No operation to measure" hint="Coverage is measured against an OpenAPI description, and this collection's requests come from none that describes its responses. Their own checks still run in flows." compact>
          <Button onclick={() => app.openScreen('screen:import', 'Import')}>Import an OpenAPI description</Button>
        </EmptyState>
      {:else}
        <div class="grid3">
          {#each rings as r (r.title)}
            <div class="card row lift" title={r.hint}>
              <Ring pct={pct(r.part, r.whole)} tone={r.tone} label={`${pct(r.part, r.whole)}%`} size={84} />
              <div><h3>{r.title}</h3><small>{r.part} of {r.whole}</small></div>
            </div>
          {/each}
        </div>
        {#if coverage.undocumentedStatuses > 0}
          <p class="banner warn"><Mark g="⚠" /> {coverage.undocumentedStatuses} {coverage.undocumentedStatuses === 1 ? 'status' : 'statuses'} seen in a run that the description does not document.</p>
        {/if}
        {#if belowThreshold}<p class="banner bad">Below {failUnder}% of operations used.</p>{/if}

        <div class="split s2">
          <div class="card">
            <h4>By tag<Hint>For each tag of the description: how many of its operations some flow calls.</Hint></h4>
            {#each coverage.tags as t (t.name)}
              <div class="tagrow">
                <span title={t.name}>{t.name}</span>
                <span class="bar" style:--c={share(t.used, t.total)}><i style:width="{pct(t.used, t.total)}%"></i></span>
                <em>{t.used}/{t.total}</em>
              </div>
            {/each}
          </div>
          <div class="card">
            <h4>Never called<Hint>Requests imported from the description that no flow sends. Make a flow starts one that reaches the request, sending what it needs first.</Hint></h4>
            {#each allUnused ? unused : unused.slice(0, FIRST_UNUSED) as op (op.request + op.version)}
              <div class="row between op">
                {#if op.method}<Verb verb={op.method} short />{/if}
                <span class="mono grow" title={`${op.request} · variant ${op.version}`}>{op.path || op.request}</span>
                <Button variant="ghost" disabled={!op.id} title="A new flow that reaches this request" onclick={() => makeFlow(op)}><Icon name="plus" size="xs" /> Make a flow</Button>
              </div>
            {:else}
              <small>Every operation is called by a flow.</small>
            {/each}
            {#if unused.length > FIRST_UNUSED && !allUnused}
              <div><Button variant="link" onclick={() => (allUnused = true)}>Show all {unused.length}</Button></div>
            {/if}
          </div>
        </div>

        <details>
          <summary>Operation by operation</summary>
          <div class="detail">
            <div class="row wrap">
              <label class="row">Warn below <input class="num" type="number" min="0" max="100" bind:value={failUnder} /> % of operations used</label>
              <span class="grow"></span>
              <Button variant="ghost" disabled={coverageBusy} onclick={measure}>Measure again</Button>
            </div>
            {#each used as op (op.request + op.version)}
              <div class="card">
                <div class="row wrap"><b class="mono">{op.request}</b><small>variant {op.version} · used by {op.used.join(', ')}</small></div>
                <div class="row wrap">
                  {#each op.statuses as s (s.status)}
                    <Pill tone={s.seen ? 'var(--c-green)' : 'var(--muted)'} title={s.seen ? 'a saved run got this status' : 'no saved run got this status'}>{s.status} <Mark g={s.seen ? '✓' : '✗'} /></Pill>
                  {/each}
                </div>
                {#if op.undocumented.length}<p class="banner warn" role="note"><Mark g="⚠" /> Undocumented status seen: {op.undocumented.join(', ')}. The description does not list {op.undocumented.length === 1 ? 'it' : 'them'}.</p>{/if}
                <small>fields: {op.read.length} of {op.read.length + op.unread.length} read{#if op.unread.length} · unread: {op.unread.slice(0, 6).join(', ')}{op.unread.length > 6 ? ` and ${op.unread.length - 6} more` : ''}{/if}</small>
              </div>
            {/each}
          </div>
        </details>
      {/if}
    {/if}

    <div class="drop" class:over role="group" aria-label="A new description" ondragover={(e) => { e.preventDefault(); over = true }} ondragleave={() => (over = false)} ondrop={drop}>
      <Icon name="import" />
      <span><b>Drop a new description</b> to see what it would break<Hint>It is compared with the one this collection kept when you imported it, in memory: nothing is written. Each flow, hook and check that uses a request is judged by the response schemas the new description gives, and everything that uses a request it dropped is broken.</Hint></span>
      {#if specs.length > 1}
        <Dropdown title="Compare with the kept description" options={[{ value: '', label: 'choose…' }, ...specs.map((s) => ({ value: s, label: s }))]} value={spec} onpick={(v) => (spec = v)} />
      {/if}
      <Button variant="ghost" disabled={!collection || changeBusy} onclick={browse}>{changeBusy ? 'Comparing…' : 'Browse…'}</Button>
    </div>
    {#if typing}
      <div class="row">
        <TextInput bind:value={typed} mono label="A file or an https:// address" onenter={() => compareRef(typed.trim())} />
        <Button variant="primary" disabled={!typed.trim() || changeBusy} onclick={() => compareRef(typed.trim())}>Compare</Button>
      </div>
    {/if}
    {#if collection && !specs.length}<small>This collection kept no OpenAPI description, so only what the new one has can be judged, never what it dropped.</small>{/if}
    {#if changeError}<p class="banner bad" role="alert">{changeError}</p>{/if}
    {#if change}
      {#if !change.broken}
        <p class="banner ok" role="status">Nothing breaks if {change.spec} changes as given.</p>
      {:else}
        <p class="banner bad" role="status">{change.breakages.length} consumer{change.breakages.length > 1 ? 's' : ''} would break.</p>
        {#each change.breakages as b, i (i)}
          <div class="card" style:--edge="var(--fail)">
            <div class="row wrap"><b class="mono">{b.request}</b><small>version {b.version}</small><span class="grow"></span><Pill tone="var(--c-blue)">{b.where}</Pill></div>
            {#if b.reason}<small>{b.reason}</small>{/if}
            {#each b.reads as r}<small><code>{r.expr}</code> {r.why}</small>{/each}
          </div>
        {/each}
      {/if}
    {/if}
  {/if}
</ToolPage>

<style>
  .num { width: 56px; }
  summary { cursor: default; color: var(--muted); font-size: var(--fs-sm); }
  .detail { display: flex; flex-direction: column; gap: var(--sp-2); margin-top: var(--sp-2); }
  label { font-size: var(--fs-sm); color: var(--muted); }
</style>
