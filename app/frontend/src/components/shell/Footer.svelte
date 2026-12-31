<script lang="ts">
  import IconButton from '../ui/IconButton.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import { bandColour } from '$lib/env/envcolours'
  import { CollectionService, FlowService, PanelsService, RequestService, SettingsService, WorkspaceService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { ui } from '$lib/app/ui.svelte'
  import type { LocationView, ProblemRow } from '$lib/app/types'
  import { copy } from '$lib/ui/clip'
  import { ignoreChoices, type IgnoreChoice } from '$lib/format/problemignore'
  import { footerLabel } from '$lib/footer/footer'
  import { serviceChips } from '$lib/app/services'
  import { errorText } from '$lib/app/errors'
  import DetailsPane from './DetailsPane.svelte'
  import ViewSwitch from '../ui/ViewSwitch.svelte'
  import Button from '../ui/Button.svelte'
  import Splitter from '../ui/Splitter.svelte'
  import PanelTabs from '../ui/PanelTabs.svelte'
  import RunDock from '../run/RunDock.svelte'
  import ResultsPanel from '../response/ResultsPanel.svelte'
  import type { TabItem } from '../ui/Tabs.svelte'
  import Severity from '../display/Severity.svelte'
  import { runChip } from '$lib/run/runstate'
  import Icon from '../display/Icon.svelte'
  import { isMac } from '$lib/menu/commands'
  import ActivityList from './ActivityList.svelte'
  import type { ActivityHub } from '$lib/run/activityhub.svelte'
  import { changesChip, changesNode, type ReviewBrief } from '$lib/collection/changes'
  import { onMount, untrack } from 'svelte'
  import { emit, on } from '$lib/app/bus'
  import { onEvent } from '$lib/app/events'
  import { keyRows } from '$lib/ui/footerkeys'
  import { dock, folding } from '$lib/ui/motion'
  import { TAB_LABEL, TAB_TIP, footerTabTone, EVERYWHERE, editorKind, inspectorMark, switchKind, tabsFor, visibleTab, type EditorKind, type FooterTab } from '$lib/footer/footertabs'
  import { closeFooterPanel, footerDock, openFooterTab } from '$lib/footer/footerdock.svelte'
  import { LIVE, runPanelsOf } from '$lib/run/runpanels.svelte'
  import { flowActions } from '$lib/flow/flowactions'
  import { openStepTarget } from '$lib/flow/opentarget'
  import { resultTry } from '$lib/response/resulttry.svelte'
  import { resultsChip } from '$lib/response/resultlane'

  let { hub }: { hub: ActivityHub } = $props()

  // The tab open is the panel's (lib/footerdock), so the Runs tab, the response's chip and the palette can ask for one. A tab that
  // belongs to a kind of editor is drawn only while that kind is in front, and the panel remembers what each kind had open.
  const kind = $derived(editorKind(app.tabs.find((t) => t.node === app.active)?.kind ?? ''))
  const open = $derived(visibleTab(footerDock.open, kind))
  let seenKind: EditorKind | null = null
  $effect(() => {
    const now = kind
    if (seenKind && seenKind !== now) {
      const next = untrack(() => switchKind({ open: footerDock.open, last: footerDock.last }, seenKind!, now))
      footerDock.open = next.open
      footerDock.last = next.last
    }
    seenKind = now
  })
  const flow = $derived(kind === 'flow' ? app.flows[app.active] : undefined)
  const request = $derived(kind === 'request' ? app.requests[app.active] : undefined)
  // The tabs of the open flow and request tell how the last run went and how the checks did, as a dot and a pill.
  const runMark = $derived(inspectorMark(flow?.run))
  const chip = $derived(resultsChip(request ? resultTry(request.node) : null))
  // The panel has the room of the row less everything that follows the tabs; the tabs that do not fit go in a menu.
  let rowW = $state(0)
  let restW = $state(0)
  const tabRoom = $derived(rowW > 0 ? rowW - restW - 24 : Number.POSITIVE_INFINITY)
  let logEl = $state<HTMLDivElement>()

  // Where the tab in front lives: its collection, the git branch there and, on hover, the folder.
  let where = $state<LocationView>({ name: '', path: '', branch: '', scratch: false, collection: '' })
  // Before: it was read only when the tab in front changed, so after `git switch` in a terminal the footer named the
  // old branch. It is read again when the window gets the focus back (the usual way back from a terminal).
  // Before: that also ran every 15 s while the window was visible, and each run was a git status.
  let refresh = $state(0)
  $effect(() => {
    const node = app.active
    void refresh
    WorkspaceService.Location(node).then((v) => {
      if (node === app.active) where = v
    })
  })

  // How many items of that collection differ from the last commit: a chip beside the branch that opens the Changes
  // screen. It shows only when something differs. Before: it was read every 15 s and at every focus change, each time
  // parsing the collection and running git. Now it is read when the collection in front changes, when the workspace
  // reloads its files (after a short quiet), and when the window gets the focus back, at most once per BRIEF_FOCUS_GAP.
  let brief = $state<ReviewBrief | undefined>()
  let briefTick = $state(0)
  let briefAt = 0
  const BRIEF_QUIET_MS = 400
  const BRIEF_FOCUS_GAP_MS = 30_000
  $effect(() => {
    let quiet: ReturnType<typeof setTimeout> | undefined
    const offTree = onEvent('workspace', () => {
      clearTimeout(quiet)
      quiet = setTimeout(() => briefTick++, BRIEF_QUIET_MS)
    })
    const back = () => {
      if (document.hidden) return
      refresh++
      if (Date.now() - briefAt >= BRIEF_FOCUS_GAP_MS) briefTick++
    }
    window.addEventListener('focus', back)
    document.addEventListener('visibilitychange', back)
    return () => {
      offTree()
      clearTimeout(quiet)
      window.removeEventListener('focus', back)
      document.removeEventListener('visibilitychange', back)
    }
  })
  $effect(() => {
    const c = where.collection
    void briefTick
    if (!c || where.scratch) {
      brief = undefined
      return
    }
    briefAt = Date.now()
    CollectionService.ChangesBrief(c).then(
      (v) => {
        if (c === where.collection) brief = v
      },
      () => (brief = undefined),
    )
  })
  const changes = $derived(changesChip(brief))
  // The layout button is for a request: a flow or a screen has no response to move.
  const requestInFront = $derived(app.tabs.find((t) => t.node === app.active)?.kind === 'request')

  // The open request's version and overlays, kept up to date by the request view the window already holds.
  const verLabel = $derived(footerLabel(app.requests[app.active]?.selected ?? '', app.requests[app.active]?.flowiOverlay ?? '', app.requests[app.active]?.versions?.length ?? 0))

  const services = $derived(serviceChips(app.services))
  // Flows and sends in progress in any open tab.
  const running = $derived(runChip(Object.values(app.flows), Object.values(app.requests)))
  // The same, named and with a way to stop each (the open tabs and the services): the Activity card in the sidebar is the way in, and the
  // Activity tab here is the one list. The words below give way to it while something is going on. The state is the window's (App.svelte).
  const activity = $derived(hub.items)
  onMount(() => on('activity', () => openFooterTab('activity')))
  $effect(() => hub.watch('panel', open === 'activity'))
  // The panel's height is the person's to set, and is kept (the handle does that). The run inspector and Results have more to show
  // across and down than the lists do, so they keep a height of their own and open taller.
  // The run inspector has the most: it opens at about half the window, and the other panels stay as they were.
  // Before: at 320 it showed two and a half steps of a run.
  // The footer's height, for what floats above it (the toasts): the panel opens and shuts, and the row is not always as tall.
  let footerH = $state(0)
  $effect(() => {
    document.documentElement.style.setProperty('--footer-h', `${footerH}px`)
  })
  let height = $state(220)
  let tallHeight = $state(320)
  let inspectorHeight = $state(typeof window === 'undefined' ? 320 : Math.min(480, Math.max(320, Math.round(window.innerHeight * 0.52))))
  const tall = $derived(open === 'inspector' || open === 'results')
  const band = $derived(bandColour(app.tree))
  const errors = $derived(app.panels.problems.filter((p) => p.severity === 'error').length)
  const items = $derived(app.panels.problems.length)
  // Results is a tab only while it is open: the response says how the checks did and is the way in, so a closed tab
  // here said the same a second time. The palette and the response's Checks open it.
  // In the Advanced window the five that are always there are one button while the panel is shut (the launcher, with the problems
  // count on it), and all of them as words once it is open: more room for the work, and one thing to learn. The run inspector and
  // Results keep their words always, as they belong to what is in front.
  const tabs = $derived<TabItem[]>(
    tabsFor(kind).filter((id) => id !== 'results' || open === 'results').map((id) => {
      const base = { id, label: TAB_LABEL[id], title: TAB_TIP[id], color: footerTabTone(id) }
      if (id === 'problems') return { ...base, count: items || undefined, tone: errors > 0 ? ('fail' as const) : undefined }
      if (id === 'history') return { ...base, count: app.panels.history.length || undefined }
      if (id === 'activity') return { ...base, count: hub.items.length || undefined }
      if (id === 'inspector') return { ...base, mark: runMark !== '' }
      if (id === 'results') return { ...base, mark: !!chip.mark }
      return base
    }),
  )

  // Simple keeps the status bar calm: a panel's tab is drawn only while that panel is open or, for Problems, when there is one, as a small chip.
  const shownTabs = $derived(
    app.advanced ? (open ? tabs : tabs.filter((t) => t.id === 'inspector' || t.id === 'results')) : tabs.filter((t) => t.id === open || (t.id === 'problems' && items > 0)).map((t) => (t.id === 'problems' ? { ...t, chip: true } : t)),
  )

  // The launcher opens the panel on the tab it had (Problems while there are errors, so what needs a look is what opens), and shuts it
  // when it is open.
  let lastGeneral = $state<FooterTab>('details')
  $effect(() => {
    if (open && EVERYWHERE.includes(open)) lastGeneral = open
  })
  const launchTab = $derived<FooterTab>(errors > 0 ? 'problems' : lastGeneral)
  const launchTitle = 'Panels: details, run log, problems, response history and activity'

  // What opening the workspace found shows once, unasked: the panel opens on it.
  let openedOnProblems = false
  $effect(() => {
    if (app.panels.opening && !openedOnProblems) {
      openedOnProblems = true
      openFooterTab('problems')
    }
  })

  function pick(t: FooterTab) {
    if (open === t) closeFooterPanel()
    else openFooterTab(t)
  }

  // New log lines scroll into view.
  $effect(() => {
    void app.panels.log
    if (open === 'log' && logEl) queueMicrotask(() => (logEl!.scrollTop = logEl!.scrollHeight))
  })

  function openNode(id?: string) {
    const n = id && app.find(id)
    if (n) app.open(n)
  }

  // A line a flow's step wrote opens the flow and selects the step.
  // Before: a flow's messages did not reach the log at all, and a line could not take the person to where it came from.
  async function showStep(flow: string, step: string) {
    const n = app.find(flow)
    if (!n) return
    await app.open(n)
    FlowService.Select(flow, step)
  }

  // A problem's menu (a right click on its row, or its Ignore… button): copy it, open it, and stop being told about it for
  // its file, its host or its whole collection. The choice is kept in the collection (ignored-problems.yaml), so a colleague
  // who pulls it is not told either; the toast takes it back.
  function ignoreProblem(p: ProblemRow, c: IgnoreChoice) {
    const t = p.ignore
    if (!t) return
    PanelsService.IgnoreProblem(t.collection, p.code, c.file, c.host).then(
      () => ui.toast(`Ignoring ${p.code} ${c.scope}`, 'info', { action: { label: 'Undo', run: () => void CollectionService.StopIgnoring(t.collection, p.code, c.file, c.host).catch(ui.fail) } }),
      ui.fail,
    )
  }
  function problemMenu(p: ProblemRow, x: number, y: number) {
    const selected = window.getSelection()?.toString().trim() ?? ''
    const rule = { separator: true, label: '', run: () => {} }
    const items = [
      ...(selected ? [{ label: 'Copy selected text', run: () => void copy(selected, 'the selected text') }] : []),
      { label: 'Copy problem', run: () => void copy(`${p.code} ${p.message} (${p.where})`, 'the problem') },
      ...(p.node ? [{ label: 'Open where the problem is', run: () => openNode(p.node) }] : []),
      ...(p.ignore ? [rule, ...ignoreChoices(p.code, p.ignore).map((c) => ({ label: c.label, run: () => ignoreProblem(p, c) }))] : []),
    ]
    ui.openMenu(x, y, items)
  }

  // An exchange of the history opens its request, showing that response.
  async function openExchange(id: number, node: string) {
    const n = app.find(node)
    if (!n) return
    await app.open(n)
    RequestService.ShowExchange(node, id)
  }
</script>

<footer style:--env={band} bind:clientHeight={footerH}>
  <div class="row" bind:clientWidth={rowW}>
    {#if app.advanced}
      <span class="launch" class:open={!!open}>
        <IconButton icon="panel" size="sm" label="Panels" hint={open ? 'Hide the panel' : launchTitle} aria-pressed={!!open} onclick={() => (open ? closeFooterPanel() : openFooterTab(launchTab))} />
        {#if !open && items}<span class="lbadge" class:fail={errors > 0} role="img" aria-label={`${items} ${items === 1 ? 'problem' : 'problems'}`}>{items}</span>
        {:else if !open && activity.length}<span class="ldot" role="img" aria-label="Something is running"></span>{/if}
      </span>
    {/if}
    {#if shownTabs.length}<PanelTabs label="Panels" items={shownTabs} active={open} onpick={(id) => pick(id as FooterTab)} room={tabRoom} keep={['inspector', 'results']} after={mark} />{/if}
    <div class="rest" bind:clientWidth={restW}>
    {#if open === 'problems'}
      <span class="sum">{app.panels.summary}</span>
      <Button variant="ghost" small onclick={() => PanelsService.RefreshProblems()}>Refresh</Button>
      <Button variant="ghost" small title="Forget what sends reported; problems in the files stay until they are fixed" onclick={() => PanelsService.ClearProblems()}>Clear</Button>
    {:else if open === 'log'}
      <span class="sum"></span>
      <Button variant="ghost" small onclick={() => PanelsService.ClearLog()}>Clear</Button>
    {:else if open === 'history'}
      <span class="sum"></span>
      <Button variant="ghost" small onclick={() => PanelsService.ClearHistory()}>Clear</Button>
    {/if}
    <!-- The services (the replayer, the schedules) while they run, and the words for a send or a run when the Activity list has nothing. -->
    <span class="svcs">
      {#if running && !activity.length}<span class="svc busy" title={running.title}><span class="runtext"><span class="dot" aria-hidden="true"></span>{running.text}</span></span>{/if}
      {#each services as s (s.id)}
        <span class="svc" class:busy={s.busy}><Button variant="ghost" small title={s.title} onclick={() => app.openScreen(s.screen, s.id === 'replayer' ? 'Replayer' : s.id === 'recorder' ? 'Record' : 'Schedules')}><span class="dot" aria-hidden="true"></span>{s.text}</Button></span>
      {/each}
    </span>
    {#if app.settings?.appearance.hideSensitive}<Button variant="ghost" small title="Secrets are blurred on screen. Click to show them again." onclick={() => SettingsService.Set('ui.hide_sensitive', 'false')}>Secrets hidden</Button>{/if}
    {#if app.advanced && verLabel}<span class="ver-tab" title="A request can keep several variants, different shapes of the same call. This is the one open here, and the scenarios laid over it.">{verLabel}</span>{/if}
    <!-- Find anything: the field is the way in (the same box as the shortcut), here and not in the busy bar above, at the right beside where you are. -->
    <button class="find" type="button" aria-label="Find anything in the workspace" title="Find a request, URL, body, flow step, variable, response or run" onclick={() => app.onMenu('jump')}>
      <Icon name="search" size="sm" /><span class="ft">Search</span><kbd>{isMac() ? '⌘K' : 'Ctrl K'}</kbd>
    </button>
    {#if where.name}
      {#if where.scratch}
        <span class="where-tab" title="Drafts: not in a collection folder yet. Save one to keep it.">Drafts</span>
      {:else}
        <button class="where-tab where-link" title={`Show ${where.path} in the file manager`} onclick={() => WorkspaceService.RevealLocation(app.active).catch(ui.fail)}>
          {where.name}{#if where.branch} · <span class="branch">⎇ {where.branch}</span>{/if}
        </button>
        {#if changes}<button class="chg {changes.tone}" title={changes.title} onclick={() => app.openScreen(changesNode(where.collection), `Changes · ${where.name}`)}>{changes.text}</button>{/if}
      {/if}
    {/if}
    <!-- Window controls, before the mode switch: fold the sidebar, and (Advanced, with a request in front) put the response beside the request or under it. -->
    <span class="win">
      <IconButton icon="sidebar" size="sm" label="Fold or unfold the sidebar" hint={`Fold or unfold the sidebar (${isMac() ? '⌘B' : 'Ctrl+B'})`} onclick={() => emit('toggle-sidebar')} />
      {#if app.advanced && requestInFront}
        <IconButton icon={app.responseStacked ? 'layoutstack' : 'layoutside'} size="sm" label={app.responseStacked ? 'Response: under the request' : 'Response: beside the request'} hint={app.responseStacked ? 'The response is under the request. Click to put it beside.' : 'The response is beside the request. Click to put it under.'} onclick={() => void SettingsService.Set('appearance.request_layout', app.responseStacked ? 'side-by-side' : 'stacked').catch(ui.fail)} />
      {/if}
    </span>
    <!-- Simple | Advanced: a mode of the whole window, at the corner of the bar, where it is not in the way of the tabs. -->
    {#if app.settings?.appearance.viewSwitch !== false}<span class="mode"><ViewSwitch /></span>{/if}
    </div>
  </div>
  {#if open}
    <!-- The panel rises from the foot of the window when it opens (lib/ui/motion dock), whichever tab opens it; changing tab does not replay it. -->
    <div class="panel" in:dock>
    {#if open === 'inspector'}
      <Splitter name="footer-height-inspector" axis="y" min={160} max={640} bind:width={inspectorHeight} oncollapse={closeFooterPanel} />
    {:else if tall}
      <Splitter name="footer-height-tall" axis="y" min={160} max={640} bind:width={tallHeight} oncollapse={closeFooterPanel} />
    {:else}
      <Splitter name="footer-height" axis="y" min={120} max={600} bind:width={height} oncollapse={closeFooterPanel} />
    {/if}
    <div class="body" class:flush={open === 'activity'} class:tall style:height={`${open === 'inspector' ? inspectorHeight : tall ? tallHeight : height}px`} bind:this={logEl}>
      {#if open === 'details'}
        <DetailsPane />
      {:else if open === 'log'}
        {#if !app.panels.log.length}<p class="muted">Sent requests and runs are logged here.</p>{/if}
        {#each keyRows(app.panels.log, (sec) => sec.title) as { row: sec, key } (key)}
          <details use:folding open>
            <summary>{sec.title || 'Earlier'}</summary>
            {#each keyRows(sec.lines, (l) => `${l.at}|${l.level}|${l.step}|${l.message}`) as { row: l, key } (key)}
              <div class="line {l.tone}"><span class="t">{l.at}</span><span class="lvl {l.level}">{l.level}</span>{#if l.flow && l.stepId}<span class="st"><Button variant="link" small title={`Show the step ${l.step} in its flow`} onclick={() => showStep(l.flow!, l.stepId!)}>{l.step}</Button></span>{:else}<span class="st" title={l.step}>{l.step}</span>{/if}<span>{l.message}</span></div>
            {/each}
          </details>
        {/each}
      {:else if open === 'activity'}
        <ActivityList {hub} onscreen={(id, title) => app.openScreen(id, title)} />
      {:else if open === 'inspector' && flow}
        <!-- One inspector for each flow: the canvas above and this share the selected step. -->
        {#key flow.node}
          <RunDock view={flow} run={runPanelsOf(flow.node).inspector ?? LIVE} onselect={(step) => void FlowService.Select(flow.node, step)} onopen={(step) => openStepTarget(flow.node, step)} onrerun={(step, vars, from) => flowActions(flow.node)?.rerun(step, vars, from)} />
        {/key}
      {:else if open === 'results' && request}
        {#key request.node}<ResultsPanel view={request} />{/key}
      {:else if open === 'problems'}
        {#if app.panels.opening && items}<p class="opening" role="status">{app.panels.opening} Fix the files below; Refresh checks them again.</p>{/if}
        {#if !items}<EmptyState icon="checks" title="No problems" compact />{/if}
        {#each keyRows(app.panels.problems, (p) => `${p.code}|${p.node ?? ''}|${p.where}|${p.message}`) as { row: p, key } (key)}
          <!-- A row is text, so it can be selected and copied; a click that selected nothing opens the problem, and the
               Open button does the same for the keyboard.
               Before: the row was one button, whose text cannot be selected. -->
          <div class="prob" class:go={!!p.node} role="presentation" onclick={() => !window.getSelection()?.toString() && openNode(p.node)} oncontextmenu={(e) => { e.preventDefault(); problemMenu(p, e.clientX, e.clientY) }}>
            <Severity severity={p.severity} />
            <span class="msg">{p.message}</span>
            <span class="where">{p.where}</span>
            <span class="code">{p.code}</span>
            {#if p.node}<Button small variant="ghost" title="Open where the problem is" onclick={(e) => { e.stopPropagation(); openNode(p.node) }}>Open</Button>{/if}
            {#if p.ignore}<Button small variant="ghost" title="Stop being told about this problem: in its file, for its host, or in the whole collection (also on a right click)" onclick={(e) => { e.stopPropagation(); const r = e.currentTarget.getBoundingClientRect(); problemMenu(p, r.left, r.bottom) }}>Ignore…</Button>{/if}
          </div>
        {/each}
      {:else}
        {#if !app.panels.history.length}<p class="muted">Responses of this session appear here.</p>{/if}
        {#each app.panels.history as h (h.id)}
          <div class="hrow">
            <button class="prob" onclick={() => openExchange(h.id, h.node)}><span class="where">{h.at}</span><span class="msg">{h.title}</span>{#if h.detail}<span class="where">{h.detail}</span>{/if}</button>
            <IconButton icon="close" size="xs" danger label="Delete this response" hint="Delete this response from the history" onclick={() => ui.confirm('Delete response', `Forget "${h.title}" from this session's history?`, () => PanelsService.DeleteHistory(h.id))} />
          </div>
        {/each}
      {/if}
    </div>
    </div>
  {/if}
</footer>

<!-- A mark after a tab's label: a dot for how the last run went, a pill for how the checks did. -->
{#snippet mark(t: TabItem)}
  {#if t.id === 'inspector' && runMark}
    <span class="dotmark {runMark}" role="img" aria-label={runMark === 'fail' ? 'The last run failed' : runMark === 'run' ? 'Running' : 'The last run passed'}></span>
  {:else if t.id === 'results' && chip.mark}
    <span class="pillmark {chip.tone}" aria-label="{chip.mark} checks pass">{chip.mark}</span>
  {/if}
{/snippet}

<style>
  footer { container-type: inline-size; flex: none; background: var(--chrome); display: flex; flex-direction: column; border-top: 2px solid var(--env, transparent); }
  .row { display: flex; align-items: center; gap: var(--sp-0-5); padding: 0 var(--sp-2); height: var(--ctl-h); }
  /* Everything after the tabs: the panel's own buttons, the services, the request's version and where the tab in front lives. */
  .find { flex: none; width: 150px; margin: 0 var(--sp-1-5); display: flex; align-items: center; gap: var(--sp-2); height: max(24px, calc(var(--ctl-h) - 6px)); padding: 0 var(--sp-1-5) 0 var(--sp-2-5); background: var(--sunk); border: 0; border-radius: var(--r-pill); box-shadow: inset 0 0 0 1px var(--line); color: var(--muted); font: inherit; font-size: var(--fs-sm); text-align: left; cursor: pointer; }
  .find:hover { box-shadow: inset 0 0 0 1px var(--line-strong); color: var(--text); }
  .find .ft { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .find kbd { flex: none; font-family: var(--mono); font-size: var(--fs-sm); padding: 0 var(--sp-1-5); border-radius: var(--r-md); background: var(--tint-hover); box-shadow: inset 0 0 0 1px var(--line); }
  .rest { flex: none; margin-left: auto; display: flex; align-items: center; gap: var(--sp-0-5); }
  .panel { display: flex; flex-direction: column; }
  .win { flex: none; display: inline-flex; align-items: center; margin-left: var(--sp-2); }
  .mode { flex: none; display: inline-flex; margin-left: var(--sp-2); }
  .launch { position: relative; flex: none; display: inline-flex; align-items: center; gap: var(--sp-0-5); margin-right: var(--sp-1); }
  .launch.open :global(.iconbtn) { color: var(--accent); background: var(--tint-sel); }
  .lbadge { min-width: 14px; padding: 0 var(--sp-1); border-radius: var(--r-pill); background: color-mix(in srgb, var(--muted) 30%, var(--chrome)); color: var(--text); font-size: var(--fs-sm); line-height: 14px; text-align: center; pointer-events: none; }
  .lbadge.fail { background: var(--fail); color: var(--on-accent); }
  .ldot { position: absolute; top: 2px; right: 1px; width: 7px; height: 7px; border-radius: 50%; background: var(--warn); animation: svcblink 1s ease-in-out infinite; pointer-events: none; }
  .dotmark { align-self: center; width: 7px; height: 7px; border-radius: 50%; background: var(--ok); }
  .dotmark.fail { background: var(--fail); }
  .dotmark.run { background: var(--warn); animation: svcblink 1s ease-in-out infinite; }
  .pillmark { align-self: center; padding: 0 var(--sp-1-5); border-radius: var(--r-pill); background: color-mix(in srgb, var(--muted) 22%, transparent); color: var(--text); font-size: var(--fs-sm); line-height: 16px; font-variant-numeric: tabular-nums; }
  .pillmark.ok { background: var(--ok-t); color: var(--ok); }
  .pillmark.bad { background: var(--fail-t); color: var(--fail-text); }
  .svcs { display: inline-flex; margin-left: auto; }
  .svcs + .where-tab { margin-left: var(--sp-2); }
  .svc :global(.dot) { display: inline-block; width: 7px; height: 7px; margin-right: var(--sp-1-5); border-radius: 50%; background: var(--ok); }
  .svc.busy :global(.dot) { background: var(--warn); animation: svcblink 1s ease-in-out infinite; }
  @keyframes svcblink { 50% { opacity: 0.3; } }
  @media (prefers-reduced-motion: reduce) { .svc.busy :global(.dot), .dotmark.run, .ldot { animation: none; } }
  :global([data-animations='off']) .svc.busy :global(.dot), :global([data-animations='off']) .dotmark.run, :global([data-animations='off']) .ldot { animation: none; }
  .ver-tab { margin-left: auto; color: var(--text); font-size: var(--fs-sm); padding: var(--sp-1) var(--sp-3) var(--sp-0-5) var(--sp-2-5); margin-right: var(--sp-0-5); border-right: 1px solid var(--line); white-space: nowrap; }
  .ver-tab + .where-tab { margin-left: var(--sp-2); }
  /* Below this width the row ran out and the view switch was cut off: Search keeps its icon and the collection's name goes. */
  @container (max-width: 960px) {
    .find { width: auto; }
    .find .ft, .find kbd, .where-tab { display: none; }
  }
  .where-tab { margin-left: auto; color: var(--muted); font-size: var(--fs-sm); padding: var(--sp-1) var(--sp-1) var(--sp-0-5) 0; white-space: nowrap; cursor: default; }
  .where-link { background: none; border: 0; font: inherit; font-size: var(--fs-sm); cursor: pointer; }
  .where-link:hover { color: var(--text); text-decoration: underline; }
  .branch { color: var(--text); }
  .chg { margin-left: var(--sp-1-5); padding: 0 var(--sp-2); border: 0; border-radius: var(--r-pill); font: inherit; font-size: var(--fs-sm); line-height: 18px; white-space: nowrap; cursor: pointer; background: var(--info-t); color: var(--info); }
  .chg.warn { background: var(--warn-t); color: var(--warn); }
  .chg.fail { background: var(--fail-t); color: var(--fail-text); }
  .sum { color: var(--muted); font-size: var(--fs-sm); margin-left: var(--sp-3); }
  /* border-box, so the height the handle sets is the panel's whole height: with padding outside it, the Activity list (which has none) was 12 px shorter than every other tab. */
  .body { box-sizing: border-box; overflow: auto; padding: var(--sp-1-5) var(--sp-3); border-top: 1px solid var(--line); background: var(--sunk); font: var(--fs-sm) var(--mono); -webkit-user-select: text; user-select: text; }
  .body.flush { padding: 0; font-family: var(--font, system-ui); }
  /* The inspector and Results lay themselves out and scroll inside: the body only holds them, and never takes more than most of a short window. */
  .body.tall { overflow: hidden; max-height: 62vh; }
  .muted { color: var(--muted); font-family: inherit; }
  summary { color: var(--muted); cursor: default; padding: var(--sp-1) 0; }
  .opening { margin: 0 0 var(--sp-2); color: var(--warn); }
  .line { display: grid; grid-template-columns: 64px 48px 64px 1fr; gap: var(--sp-2); padding: 1px 0; white-space: pre-wrap; }
  .t, .st { color: var(--muted); }
  .st { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .runtext { padding: 0 var(--sp-2); color: var(--muted); font-size: var(--fs-sm); white-space: nowrap; }
  .lvl.ERROR { color: var(--fail-text); }
  .lvl.WARN { color: var(--warn); }
  .success { color: var(--ok); }
  .redirect { color: var(--info); }
  .client { color: var(--warn); }
  .server { color: var(--fail-text); }
  .pending { color: var(--pending); }
  .cancelled { color: var(--muted); }
  .prob { display: flex; gap: var(--sp-2-5); width: 100%; text-align: left; background: none; border: 0; color: var(--text); font: inherit; padding: var(--sp-1) 0; }
  .prob:enabled:hover, .prob.go:hover { background: var(--tint-hover); }
  .prob.go { cursor: pointer; }
  div.prob { align-items: baseline; -webkit-user-select: text; user-select: text; }
  .hrow { display: flex; align-items: center; }
  /* The lists are bounded (log 5000 lines in 30 sections, history 500, keyed rows) but long: rows out of view are not laid out or painted. */
  .line, .prob, .hrow { content-visibility: auto; contain-intrinsic-size: auto 22px; }
  .code { flex: none; white-space: nowrap; color: var(--muted); font-size: var(--fs-sm); }
  .msg { flex: 1; }
  .where { color: var(--muted); }
</style>
