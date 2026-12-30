<script lang="ts">
  import Mark from '../display/Mark.svelte'
  import Icon from '../display/Icon.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import ScreenPage from '../display/ScreenPage.svelte'
  import Button from '../ui/Button.svelte'
  import Hint from '../display/Hint.svelte'
  // Two questions about the API descriptions you imported: how much of them do your flows use (coverage), and what would
  // a changed description break (before you import it). Neither writes anything.
  import { onMount } from 'svelte'
  import { errorText } from '$lib/app/errors'
  import { latest } from '$lib/app/latest'
  import { ChecksService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import PathField from '../ui/PathField.svelte'
  import Select from '../ui/Select.svelte'
  import type { CoverageView, SpecChangeView } from '$lib/app/types'

  let targets = $state<{ id: string; label: string }[]>([])
  let collection = $state('')
  let specs = $state<string[]>([])
  let spec = $state('')

  let coverage = $state<CoverageView | null>(null)
  let coverageBusy = $state(false)
  let coverageError = $state('')

  let newSpec = $state('')
  let change = $state<SpecChangeView | null>(null)
  let changeBusy = $state(false)
  let changeError = $state('')
  let failUnder = $state(0)

  onMount(async () => {
    targets = (await ChecksService.Targets())
    if (targets.length) collection = targets[0].id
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
    if (!c) return
    const current = loadSpecs()
    ChecksService.Specs(c).then((names) => {
      if (!current()) return
      specs = names as string[]
      spec = specs.length === 1 ? specs[0] : ''
    })
  })

  async function measure() {
    const current = loadCoverage()
    const label = targets.find((t) => t.id === collection)?.label ?? ''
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

  async function check() {
    const current = loadChange()
    changeBusy = true
    changeError = ''
    try {
      const got = (await ChecksService.SpecChange(collection, spec, newSpec))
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

  const pct = (part: number, whole: number) => (whole ? Math.round((part * 100) / whole) : 0)
  const unused = $derived(coverage?.operations.filter((o) => !o.used.length) ?? [])
  const used = $derived(coverage?.operations.filter((o) => o.used.length) ?? [])
  const belowThreshold = $derived(!!coverage && failUnder > 0 && pct(coverage.operationsUsed, coverage.operationsTotal) < failUnder)
</script>

<ScreenPage width={860}>
  <p class="note">Read-only analyses of the OpenAPI descriptions you imported.<Hint>Coverage shows which API operations your flows never call. Spec change shows, before you import a newer description, which flows and requests it would break. Both only read: nothing is changed. If the lists below are empty, import an OpenAPI description first (Import).</Hint></p>
  <label class="f"><span>Collection</span>
    <Select bind:value={collection}>{#each targets as t}<option value={t.id}>{t.label}</option>{/each}</Select>
  </label>

  <h3>Coverage: how much of the spec do your flows use?<Hint>For every operation of an imported API description: which flows call it, which of its documented statuses a saved run ever got, and which response fields a flow reads. Statuses come from the run history, so a flow that never ran leaves them unseen.</Hint></h3>
  <div class="line">
    <Button variant="primary" disabled={!collection || coverageBusy} onclick={measure}>{coverageBusy ? 'Measuring…' : 'Measure'}</Button>
    <label class="inline">Flag it below <input class="num" type="number" min="0" max="100" bind:value={failUnder} /> % of operations used</label>
  </div>
  {#if coverageError}<p class="err">{coverageError}</p>{/if}
  {#if coverage}
    <p class="muted">Measured for {measuredFor}.</p>
    {#if !coverage.operations.length}
      <EmptyState icon="checks" title="No operation to measure" hint="This collection has no request imported from an OpenAPI description with response schemas." compact />
    {:else}
      <div class="totals" class:bad={belowThreshold}>
        <div><strong>{coverage.operationsUsed} of {coverage.operationsTotal}</strong> operations used by a flow ({pct(coverage.operationsUsed, coverage.operationsTotal)}%)</div>
        <div><strong>{coverage.statusesSeen} of {coverage.statusesTotal}</strong> documented statuses seen in a run ({pct(coverage.statusesSeen, coverage.statusesTotal)}%)</div>
        <div><strong>{coverage.fieldsRead} of {coverage.fieldsTotal}</strong> response fields read by a flow ({pct(coverage.fieldsRead, coverage.fieldsTotal)}%)</div>
        <div class:badnote={coverage.undocumentedStatuses > 0}><strong>{coverage.undocumentedStatuses}</strong> {coverage.undocumentedStatuses === 1 ? 'undocumented status' : 'undocumented statuses'} seen in a run{#if coverage.undocumentedStatuses}: the API answered with something its description does not document{/if}</div>
        {#if belowThreshold}<div class="badnote">Below {failUnder}% of operations used.</div>{/if}
      </div>
      {#each used as op (op.request + op.version)}
        <div class="op">
          <div class="head"><strong>{op.request}</strong> <span class="muted">variant {op.version}</span> <span class="muted">used by {op.used.join(', ')}</span></div>
          <div class="statuses">
            {#each op.statuses as s (s.status)}<span class="chip" class:seen={s.seen} title={s.seen ? 'a saved run got this status' : 'no saved run got this status'}>{s.status} <Mark g={s.seen ? '✓' : '✗'} /></span>{/each}
          </div>
          {#if op.undocumented.length}<div class="undoc" role="note"><Mark g="⚠" /> Undocumented status seen: {op.undocumented.join(', ')}. The description does not list {op.undocumented.length === 1 ? 'it' : 'them'}.</div>{/if}
          <div class="muted">fields: {op.read.length} of {op.read.length + op.unread.length} read{#if op.unread.length} · unread: {op.unread.slice(0, 6).join(', ')}{op.unread.length > 6 ? ` and ${op.unread.length - 6} more` : ''}{/if}</div>
        </div>
      {/each}
      {#if unused.length}
        <h4>Not used by any flow</h4>
        {#each unused as op (op.request + op.version)}<div class="op unused"><strong>{op.request}</strong> <span class="muted">variant {op.version}</span></div>{/each}
      {/if}
    {/if}
  {/if}

  <h3>Spec change: what would a new description break?<Hint>Choose the changed OpenAPI description (a file or an address). It is compared with the one this collection kept when you imported it, in memory: nothing is written. Each flow, hook and check that uses a request is judged by the response schemas the new description gives, and everything that uses a request the new description dropped is broken. Only what the change breaks is listed.</Hint></h3>
  <p class="note">Compare a changed description with the one this collection kept.</p>
  <div class="grid">
    <div class="wide"><PathField bind:value={newSpec} label="New description" kind="file" /></div>
    {#if specs.length > 1}
      <label class="f"><span>Compare with the kept description</span>
        <Select bind:value={spec}><option value="">choose…</option>{#each specs as s}<option value={s}>{s}</option>{/each}</Select>
      </label>
    {/if}
  </div>
  <div class="line">
    <Button variant="primary" disabled={!collection || !newSpec || changeBusy || (specs.length > 1 && !spec)} onclick={check}>{changeBusy ? 'Comparing…' : 'Compare'}</Button>
  </div>
  {#if !specs.length}<p class="muted">This collection kept no OpenAPI description, so only what the new one has can be judged, never what it dropped.</p>{/if}
  {#if changeError}<p class="err">{changeError}</p>{/if}
  {#if change}
    {#if !change.broken}
      <p class="okline">Nothing breaks if {change.spec} changes as given.</p>
    {:else}
      <p class="badline">{change.breakages.length} consumer{change.breakages.length > 1 ? 's' : ''} would break.</p>
      {#each change.breakages as b, i (i)}
        <div class="op">
          <div class="head"><strong>{b.request}</strong> <span class="muted">version {b.version}</span></div>
          <div><Icon name="close" size="xs" /> {b.where}</div>
          {#if b.reason}<div class="muted">{b.reason}</div>{/if}
          {#each b.reads as r}<div class="read"><code>{r.expr}</code> <span class="muted">{r.why}</span></div>{/each}
        </div>
      {/each}
    {/if}
  {/if}
</ScreenPage>

<style>
  h3 { margin: calc(var(--sp-5) + var(--sp-0-5)) 0 var(--sp-1); }
  h4 { margin: calc(var(--sp-3) + var(--sp-0-5)) 0 var(--sp-1); color: var(--muted); }
  .note, .muted { color: var(--muted); font-size: var(--fs-sm); margin: 0 0 var(--sp-1-5); }
  .f { display: flex; flex-direction: column; gap: var(--sp-0-5); font-size: var(--fs-sm); max-width: 520px; }
  .f span { color: var(--muted); }
  .wide { max-width: 520px; }
  .grid { display: flex; flex-direction: column; gap: var(--sp-2); }
  .line { display: flex; align-items: center; gap: calc(var(--sp-3) + var(--sp-0-5)); margin: var(--sp-2) 0; }
  .inline { font-size: var(--fs-sm); color: var(--muted); display: flex; align-items: center; gap: var(--sp-1-5); }
  .num { width: 56px; }
  .totals { border: 1px solid var(--line); border-radius: var(--r-lg); padding: var(--sp-2) var(--sp-3); display: flex; flex-direction: column; gap: var(--sp-0-5); margin: var(--sp-2) 0; font-size: var(--fs-sm); }
  .totals.bad { border-color: var(--fail); }
  .badnote, .badline { color: var(--fail-text); }
  .undoc { color: var(--warn-text); font-size: var(--fs-sm); }
  .okline { color: var(--ok); }
  .op { border-bottom: 1px solid var(--line); padding: var(--sp-1-5) var(--sp-0-5); font-size: var(--fs-sm); display: flex; flex-direction: column; gap: var(--sp-1); }
  .op.unused { flex-direction: row; gap: var(--sp-2); }
  .statuses { display: flex; gap: var(--sp-1-5); flex-wrap: wrap; }
  .chip { border: 1px solid var(--line); border-radius: var(--r-pill); padding: 0 var(--sp-2); font-size: var(--fs-sm); color: var(--muted); }
  .chip.seen { color: var(--text); border-color: var(--accent); }
  .read { padding-left: calc(var(--sp-3) + var(--sp-0-5)); }
  code { font: var(--fs-sm) var(--mono); }
</style>
