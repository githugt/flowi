<script lang="ts">
  import Mark from '../display/Mark.svelte'
  // Results, a tab of the footer panel while a request is open: what the request's checks, extractions and outcome rules would do
  // with the response on screen. Go tries them (TryResult) on the response shown, the latest or one picked from the history, with
  // nothing sent, so a rule is written where the evidence is. The editors stay as they are (the Assert card list is embedded here,
  // the Extract and Outcomes sections are one click away); this adds what they did not have: a live result for extractions and
  // outcome rules, and where each outcome leads.
  // The panel is as wide as the window, so it is drawn for that and not as a squeezed copy of the flow inspector: a verdict band
  // across the top (how the response fared, in words), and under it the three kinds of rule side by side, each with its live
  // result against the response on screen: Checks (with the field for the next one and what the response suggests), Extract, and
  // Outcomes (with where each leads and "Route it…"). A panel too narrow for three columns shows one at a time under tabs.
  // Before: it was a one-line strip at the foot of the response that opened a drawer over the body, one section at a time.
  import { RequestService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import AssertCards from '../request/AssertCards.svelte'
  import Button from '../ui/Button.svelte'
  import Menu, { type MenuItem } from '../ui/Menu.svelte'
  import Tabs, { type TabItem } from '../ui/Tabs.svelte'
  import TemplateField from '../ui/TemplateField.svelte'
  import TraceResults from './TraceResults.svelte'
  import { startersFor } from '$lib/checks/assertstarters'
  import { debounced } from '$lib/app/debounce'
  import { resultsSection, showResultsSection } from '$lib/footer/footerdock.svelte'
  import { refreshResultTry, resultTry, trackResultTry } from '$lib/response/resulttry.svelte'
  import { errorText } from '$lib/app/errors'
  import { laneSummary, laneVerdict, NO_ROUTE, routedText, routeEntries, type ResultTry, type RouteChoice, type Section, checkCounts, resultsChip } from '$lib/response/resultlane'
  import { anchorAt, type MenuAt } from '$lib/menu/menuanchor'
  import { ui } from '$lib/app/ui.svelte'
  import type { RequestView } from '$lib/app/types'
  import { requestJson, requestVocabulary } from '$lib/code/vocabulary'

  let { view }: { view: RequestView } = $props()

  const v = $derived(view.current)
  const r = $derived(view.response)

  // What Go says the rules do with the response on screen (lib/resulttry: asked once for the request and shared with the
  // editor's Extract and Outcomes sections and the marks in the tree).
  trackResultTry(() => view)
  const tried = $derived(resultTry(view.node))

  const sum = $derived(tried ? laneSummary(tried) : null)
  const verdict = $derived(tried ? laneVerdict(tried) : '')
  const counts = $derived(checkCounts(tried?.checks ?? []))
  // The band's tone: red when something fails or is lost, green when the checks hold, plain when there is nothing to judge.
  const tone = $derived(resultsChip(tried).tone)
  const http = $derived(view.kind === 'http')
  const headline = $derived(
    !http
      ? 'Rules are tried on HTTP responses'
      : !tried
      ? r
        ? 'Trying the rules on this response…'
        : 'Nothing to try the rules on yet'
      : counts.failed
        ? `${counts.failed} of ${tried.checks.length} ${tried.checks.length === 1 ? 'assertion fails' : 'assertions fail'}`
        : counts.unrun
          ? tried.checks.length === 1
            ? 'The assertion needs a send'
            : `${counts.unrun} of ${tried.checks.length} assertions ${counts.unrun === 1 ? 'needs' : 'need'} a send`
          : tried.checks.length
          ? `${tried.checks.length === 1 ? 'The assertion passes' : `All ${tried.checks.length} assertions pass`}`
          : 'This request has no assertions yet',
  )

  // The checks are the Assert tab's cards, with what the response suggests.
  const starters = $derived(startersFor(r, requestJson(v.Body?.JSON)))
  const checkVocabulary = $derived(requestVocabulary('request.check', view.node, r, view.kind, v.Body?.JSON))
  const ruleVocabulary = $derived(requestVocabulary('outcome.rule', view.node, r, view.kind, v.Body?.JSON))

  // The rows SetOutcomes takes: the written list, or the defaults when none is written (the Outcomes section's rule).
  const DEFAULTS = [
    { Name: 'success', When: '', Disabled: false, Color: 'green', Description: '' },
    { Name: 'failure', When: '', Disabled: false, Color: 'red', Description: '' },
  ]
  const rows = () => (v.Outcomes?.length ? v.Outcomes : DEFAULTS).map((o) => ({ Name: o.Name, When: o.When ?? '', Disabled: !!o.Disabled, Color: o.Color ?? '', Description: o.Description ?? '' }))

  // Typing in a rule keeps what was typed until focus leaves the list (a view update must not take it back), and
  // writes once the person pauses, as the Outcomes section does.
  let typed = $state<Record<string, string>>({})
  const writeRules = debounced(() => {
    const next = rows().map((o) => (o.Name in typed ? { ...o, When: typed[o.Name] } : o))
    RequestService.SetOutcomes(view.node, next)
  }, 400)
  function typeRule(name: string, text: string) {
    typed[name] = text
    writeRules()
  }
  let outcomesEl = $state<HTMLElement>()
  function leaveRules(e: FocusEvent) {
    if (outcomesEl?.contains(e.relatedTarget as Node | null)) return
    writeRules.flush()
    typed = {}
  }
  $effect(() => () => writeRules.flush())

  // "Route it…": the arrows an outcome could be given, from the step of a flow that sends this request to a step after
  // it. Choosing one writes it to the flow's file (RouteOutcome), as dragging from the outcome's port in the flow does.
  let routeAt = $state<MenuAt | null>(null)
  let routeItems = $state<MenuItem[]>([])
  async function routeIt(e: MouseEvent, outcome: string) {
    const at = anchorAt((e.currentTarget as HTMLElement).getBoundingClientRect(), { above: true })
    try {
      const entries = routeEntries((await RequestService.RouteChoices(view.node, outcome)), outcome)
      if (!entries.length) return void ui.toast(NO_ROUTE)
      routeItems = entries.map((en) => ({ label: en.label, heading: en.heading, title: en.title, onselect: () => void addRoute(outcome, en.choice) }))
      routeAt = at
    } catch (err) {
      ui.fail(err)
    }
  }
  async function addRoute(outcome: string, c: RouteChoice) {
    try {
      await RequestService.RouteOutcome(view.node, outcome, c.flowNode, c.from, c.to)
      refreshResultTry(view.node) // where each outcome leads has changed
      ui.toast(routedText(outcome, c))
    } catch (err) {
      ui.toast(errorText(err), 'error')
    }
  }

  const selectorOf = (name: string, i: number) => {
    const e = v.Extract?.[i]
    if (!e || e.Name !== name) return ''
    if (e.From === 'status') return 'status'
    if (e.Regex) return `${e.From} /${e.Regex}/`
    return `${e.From} ${e.From === 'body' ? e.Path : e.From === 'header' ? e.Header : e.Cookie}`
  }
  const mark = { matches: '✓', misses: '·', off: '–', unknown: '?', error: '!' } as Record<string, string>
  const said = {
    matches: 'This response has it',
    misses: 'This response does not have it',
    off: 'Switched off: it never matches',
    unknown: 'Needs a send: it reads something only a send has',
    error: 'The rule cannot be read',
  } as Record<string, string>
  const firing = { matches: 'fires now', misses: 'does not fire', off: 'switched off', unknown: 'needs a send', error: 'cannot be read' } as Record<string, string>
  const builtin = (name: string) => name === 'success' || name === 'failure'

  // In a narrow panel one column shows at a time, the one the person (or a check written from the response) chose.
  const shown = $derived(resultsSection(view.node))
  const tabs = $derived<TabItem[]>([
    { id: 'checks', label: 'Assertions' },
    { id: 'extract', label: 'Extract' },
    { id: 'outcomes', label: 'Outcomes' },
  ])
  const outcomeCount = $derived(tried ? `${tried.taken.length}/${tried.outcomes.length}` : '')
  const pickSection = (id: string) => showResultsSection(view.node, id as Section)
</script>

<section class="panel" aria-label="Results">
  <!-- The verdict band: how the response fared against the rules, and where a flow would go on from it. -->
  <div class="band {tone}" role="status" title={tried ? `Tried on the response from ${tried.at}: nothing was sent.` : 'Assertions, extractions and outcomes are tried on the response on screen, without sending.'}>
    <span class="mark" aria-hidden="true"><Mark g={tone === 'bad' ? '✗' : tone === 'ok' ? '✓' : '·'} /></span>
    <div class="said">
      <strong>{headline}</strong>
      {#if sum && tried}
        <span class="chips">
          {#if sum.checks}<span class="chip {sum.checksTone}">{sum.checks}</span>{/if}
          {#if sum.extracts}<span class="chip" class:bad={!sum.extractsOk}>{sum.extracts}</span>{/if}
          <span class="chip" class:none={!tried.taken.length}>{sum.outcomes}</span>
        </span>
      {/if}
      <p class="verdict">{!http ? 'This request is not an HTTP call, so its assertions, extractions and outcomes are run by sending it, and read from the response there. They are edited here all the same.' : verdict || 'Send the request, or pick a response from its history, to see what the rules do with it.'}</p>
    </div>
    {#if tried}<span class="at">Tried on the response from {tried.at}: nothing was sent.</span>{/if}
  </div>

  <div class="seg"><Tabs bare items={tabs} active={shown} onpick={pickSection} label="What the results show" {after} /></div>

  <div class="cols">
    <section class="col" class:on={shown === 'checks'} aria-label="Assertions">
      <h3><span>Assertions</span><span class="count" class:bad={counts.failed > 0}>{#if counts.failed > 0}{counts.failed} <Mark g="✗" />{:else}{v.Assert?.length ?? 0}{/if}</span></h3>
      <div class="scroll">
        <AssertCards
          rows
          checks={v.Assert ?? []}
          outcome={r ?? undefined}
          example="status == 200"
          {starters}
          vocabulary={checkVocabulary}
          evaluate={(lines) => RequestService.EvalChecks(view.node, lines)}
          onchange={(c) => RequestService.SetAssert(view.node, c)}
        />
        <TraceResults results={r?.checkResults} />
      </div>
    </section>

    <section class="col" class:on={shown === 'extract'} aria-label="Extract">
      <h3><span>Extract</span><span class="count">{tried ? tried.extracts.length : (v.Extract?.length ?? 0)}</span><span class="grow"></span><Button small variant="link" onclick={() => app.onMenu('panel:Extract')}>Edit…</Button></h3>
      <div class="scroll">
        {#if tried && tried.extracts.length}
          {#each tried.extracts as e, i (i + ':' + e.name)}
            <div class="lr">
              <span class="tick" class:data={e.found} class:bad={!e.found} aria-label={e.found ? 'Found' : 'Nothing found'}><Mark g={e.found ? '→' : '✗'} /></span>
              <div class="main">
                <div class="top"><code class="name">{e.name || '(no name)'}</code>{#if e.found}<code class="got value" title={e.value}>{e.value === '' ? '(empty)' : e.value}</code>{:else}<span class="got warn" title={e.note}>{e.note || 'missing in this response'}</span>{/if}</div>
                <div class="sub"><span>←</span><span class="sel">{selectorOf(e.name, i)}</span></div>
              </div>
            </div>
          {/each}
        {/if}
        <p class="hint">{tried && tried.extracts.length ? 'Variables set from this response for the steps after it. Click a value in the response to add one.' : 'Nothing is extracted. Click a value in the response and press Extract.'}</p>
      </div>
    </section>

    <section class="col" class:on={shown === 'outcomes'} aria-label="Outcomes">
      <h3><span>Outcomes</span>{#if outcomeCount}<span class="count">{outcomeCount}</span>{/if}<span class="grow"></span><Button small variant="link" onclick={() => app.onMenu('panel:Outcomes')}>Edit…</Button></h3>
      <div class="scroll">
        {#if tried}
          <div class="rules" bind:this={outcomesEl} onfocusout={leaveRules} role="group" aria-label="Outcome rules">
            {#each tried.outcomes as o, i (i + ':' + o.name)}
              <div class="lr {o.verdict}">
                <span class="tick {o.verdict}" title={said[o.verdict]} aria-label={said[o.verdict]}><Mark g={mark[o.verdict] ?? '?'} /></span>
                <div class="main">
                  <div class="top">
                    <code class="oname">{o.name}</code>
                    {#if builtin(o.name)}
                      <span class="muted">{o.name === 'success' ? 'the request and its hooks passed' : 'the request, a hook or an assertion failed'}</span>
                    {:else}
                      <span class="rule"><TemplateField plain vocabulary={ruleVocabulary} placeholder="status == 404" aria="Rule of {o.name}" value={typed[o.name] ?? o.rule} oninput={(t) => typeRule(o.name, t)} /></span>
                    {/if}
                    <span class="got">{firing[o.verdict] ?? o.verdict}</span>
                  </div>
                  <div class="sub">
                    {#if o.note && o.verdict !== 'matches'}<span class="note" title={o.note}>{o.note}</span>{/if}
                    <span class="route" class:unused={!o.routes.length}>{#if o.routes.length}goes to {o.routes.map((x) => `${x.to} in ${x.flow}`).join(', ')}{:else}no arrow uses it{/if}</span>
                    {#if o.verdict !== 'off'}<Button small variant="link" aria-haspopup="menu" aria-label="Route {o.name} to a step" title="Add an arrow from this outcome to a step of a flow that sends this request" onclick={(e) => routeIt(e, o.name)}>Route it…</Button>{/if}
                  </div>
                </div>
              </div>
            {/each}
          </div>
          <p class="hint">Add, rename or reorder the outcomes in the request's Outcomes section.</p>
        {:else}
          <p class="hint">Where each outcome leads shows once there is a response to try the rules on.</p>
        {/if}
      </div>
    </section>
  </div>
  {#if routeAt}<Menu at={routeAt} minWidth={200} label="Route this outcome to" items={routeItems} onclose={() => (routeAt = null)} />{/if}
</section>

{#snippet after(t: TabItem)}
  {#if t.id === 'checks'}
    <span class="count" class:bad={counts.failed > 0}>{#if counts.failed > 0}{counts.failed} <Mark g="✗" />{:else}{v.Assert?.length ?? 0}{/if}</span>
  {:else if t.id === 'extract'}
    <span class="count">{tried ? tried.extracts.length : (v.Extract?.length ?? 0)}</span>
  {:else if outcomeCount}
    <span class="count">{outcomeCount}</span>
  {/if}
{/snippet}

<style>
  /* Three columns under a band, in the width the footer gives: the panel itself sets the break (a container query), not the window. */
  .panel { height: 100%; min-height: 0; display: flex; flex-direction: column; background: var(--bg); container-type: inline-size; animation: resin var(--t-base) var(--ease-out) var(--t-fast) backwards; }
  @keyframes resin { from { opacity: 0; transform: translateY(4px); } }
  .band { flex: none; display: flex; align-items: flex-start; gap: var(--sp-3); padding: var(--sp-2) var(--sp-3); border-bottom: 1px solid var(--line); background: var(--panel); }
  .band.ok { background: color-mix(in srgb, var(--ok) 9%, var(--bg)); }
  .band.bad { background: color-mix(in srgb, var(--fail) 9%, var(--bg)); }
  .band .mark { font-weight: var(--fw-bold); color: var(--muted); }
  .band.ok .mark { color: var(--ok); }
  .band.bad .mark { color: var(--fail-text); }
  .said { flex: 1; min-width: 0; display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-0-5) var(--sp-3); }
  .said strong { font-size: var(--fs-md); }
  .chips { display: inline-flex; flex-wrap: wrap; gap: var(--sp-1); }
  .verdict { flex: 1 0 100%; margin: 0; color: var(--muted); font-size: var(--fs-sm); line-height: 1.5; }
  .at { flex: none; max-width: 28%; color: var(--muted); font-size: var(--fs-sm); text-align: right; }
  .chip { display: inline-flex; align-items: center; padding: 0 var(--sp-2); border-radius: var(--r-pill); background: color-mix(in srgb, var(--muted) 18%, transparent); color: var(--text); font-size: var(--fs-sm); line-height: 18px; white-space: nowrap; font-variant-numeric: tabular-nums; }
  .chip.ok { background: var(--ok-t); color: var(--ok); }
  .chip.bad { background: var(--fail-t); color: var(--fail-text); }
  .chip.none { background: var(--warn-t); color: var(--warn); }
  .seg { display: none; flex: none; min-height: var(--tabbar-h); padding: 0 var(--sp-2); border-bottom: 1px solid var(--line); }
  .cols { flex: 1; min-height: 0; display: grid; grid-template-columns: repeat(3, minmax(0, 1fr)); }
  .col { min-width: 0; min-height: 0; display: flex; flex-direction: column; }
  .col + .col { border-left: 1px solid var(--line); }
  .col h3 { flex: none; display: flex; align-items: center; gap: var(--sp-2); min-height: 30px; margin: 0; padding: 0 var(--sp-3); border-bottom: 1px solid var(--line); font-size: var(--fs-xs); font-weight: var(--fw-strong); color: var(--muted); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  .grow { flex: 1; }
  .count { color: var(--text); font-size: var(--fs-sm); padding: 0 var(--sp-1-5); border-radius: var(--r-pill); background: color-mix(in srgb, var(--muted) 22%, transparent); text-transform: none; letter-spacing: 0; }
  .count.bad { background: var(--fail); color: var(--on-accent); }
  .scroll { flex: 1; min-height: 0; overflow: auto; padding: var(--sp-1) 0 var(--sp-2); }
  .hint { margin: 0; padding: var(--sp-2) var(--sp-3); color: var(--muted); font-size: var(--fs-sm); }
  .muted { color: var(--muted); font-size: var(--fs-sm); }
  .lr { display: grid; grid-template-columns: 22px minmax(0, 1fr); gap: var(--sp-2); align-items: start; padding: var(--sp-1-5) var(--sp-3); border-bottom: 1px solid var(--line); }
  .lr:hover { background: var(--tint-hover); }
  .lr.off { opacity: var(--op-disabled); }
  .tick { text-align: center; font-weight: var(--fw-bold); color: var(--muted); }
  .tick.matches { color: var(--ok); }
  .tick.data { color: var(--data); }
  .tick.bad, .tick.error { color: var(--fail-text); }
  .tick.unknown { color: var(--warn); }
  .main { min-width: 0; }
  .top { display: flex; align-items: center; gap: var(--sp-2); min-width: 0; }
  .name, .oname { font: var(--fw-strong) var(--fs-sm) var(--mono); flex: none; }
  .sel { font: var(--fs-sm) var(--mono); overflow: hidden; text-overflow: ellipsis; white-space: nowrap; min-width: 0; }
  .got { margin-left: auto; color: var(--muted); font-size: var(--fs-sm); text-align: right; white-space: nowrap; overflow: hidden; text-overflow: ellipsis; max-width: 60%; }
  .got.value { font-family: var(--mono); color: var(--ok); }
  .got.warn { color: var(--warn); }
  .rule { flex: 1; min-width: 0; }
  .rule :global(input.plain) { padding: var(--sp-0-5) var(--sp-1-5); border: 1px solid transparent; border-radius: var(--r-md); outline: 0; font: var(--fs-sm) var(--mono); }
  .rule :global(input.plain:hover) { border-color: var(--line); }
  .rule :global(input.plain:focus) { background: var(--panel); border-color: var(--accent); }
  .sub { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-0-5) var(--sp-1-5); min-width: 0; color: var(--muted); font-size: var(--fs-sm); }
  .sub .note { overflow-wrap: anywhere; -webkit-user-select: text; user-select: text; }
  .route.unused { color: var(--warn); }
  /* Too narrow for three columns: one at a time, under tabs. */
  @container (max-width: 760px) {
    .seg { display: flex; }
    .cols { display: block; overflow: hidden; }
    .col { display: none; height: 100%; }
    .col.on { display: flex; }
    .col h3 { display: none; }
    .col + .col { border-left: 0; }
    .at { display: none; }
  }
  @media (prefers-reduced-motion: reduce) { .panel { animation: none; } }
  :global([data-animations='off']) .panel { animation: none; }
</style>
