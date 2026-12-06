<script lang="ts">
  import IconButton from './IconButton.svelte'
  // The page the window opens with after the first launch: what is set up here, and the features not used yet.
  // The welcome page, with the get-started steps, stays a click away.
  import { onMount } from 'svelte'
  import Button from './Button.svelte'
  import RunStrip from './RunStrip.svelte'
  import Verb from './Verb.svelte'
  import Markdown from './Markdown.svelte'
  import { SchedulesService, WelcomeService } from '../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from './lib/app.svelte'
  import { live } from './lib/live'
  import { promptNewEnvironment } from './lib/menus'
  import { tryExample } from './lib/example'
  import { screens } from './lib/screens'
  import { breakdownText, greeting, hiddenCount, explainsReporting, hiddenNeeds, rowsToAdd, visibleIdeas, visibleNeeds, type Home, type NeedsYouItem } from './lib/home'
  import { agoText } from './lib/ago'
  import { keepDismissedNeeds, openRunInInspector, readDismissedNeeds } from './lib/needsyou'
  import { ui } from './lib/ui.svelte'
  import { onEvent } from './lib/events'
  import { previousVisit, wasAway, workspaceKey } from './lib/lastvisit'
  import { runningAfter, type Since } from './lib/home'
  import type { SchedulesView, TreeNode } from './lib/types'

  let version = $state('')
  // Release notes since the last version that showed them; empty on the first launch and when nothing changed.
  let upgraded = $state('')
  onMount(() =>
    live<{ version: string; upgraded: string }>('welcome', () => WelcomeService.State(), (v) => {
      version = v.version
      upgraded = v.upgraded
    }),
  )

  // What needs the person: schedules and unattended flows that failed or did not finish, and schedules whose environment
  // lacks values. It reads run reports, so it is asked once when the page opens; nothing asks in the background. The
  // section is not drawn at all when there is nothing to say.
  let needs = $state<NeedsYouItem[]>([])
  let needsLoaded = $state(false)
  let openedAt = $state(new Date())
  function readNeeds() {
    WelcomeService.NeedsYou()
      .then((v) => {
        needs = (v as unknown as { items: NeedsYouItem[] }).items
        needsLoaded = true
        openedAt = new Date()
      })
      .catch(ui.fail)
  }
  onMount(readNeeds)

  // A run in this window that is going: its report is saved when it ends, so the page says so and reads again then, and
  // the list is never left saying last night's result while a run that changes it finishes.
  let going = $state<string[]>([])
  onMount(() =>
    onEvent('flowrun', (data) => {
      const { node, run } = data as { node: string; run: { running: boolean } }
      const next = runningAfter(going, node, !!run?.running)
      if (next === going) return
      const ended = going.includes(node) && !next.includes(node)
      going = next
      if (ended) readNeeds()
    }),
  )

  // What happened since the person was last here: Go counts the runs saved after the moment the previous window left. Shown
  // only after an absence worth a line, and not at all the first time.
  let since = $state<Since | null>(null)
  let askedSince = false
  $effect(() => {
    const key = workspaceKey(app.tree)
    if (!key || askedSince) return
    askedSince = true
    const prev = previousVisit(key)
    if (!wasAway(prev, Date.now())) return
    WelcomeService.Since(prev).then((v) => (since = v as unknown as Since)).catch(ui.fail)
  })
  // The schedules and how their last runs went, for the strip of them under the needs: the same answer the Schedules screen reads.
  let schedules = $state<SchedulesView['schedules']>([])
  onMount(() => live<SchedulesView>('schedules', () => SchedulesService.State(), (v) => (schedules = v?.schedules ?? [])))

  let dismissedNeeds = $state(readDismissedNeeds())
  const shownNeeds = $derived(visibleNeeds(needs, dismissedNeeds))
  const hiddenNeedsCount = $derived(hiddenNeeds(needs, dismissedNeeds))
  function dismissNeed(id: string) {
    dismissedNeeds = new Set([...dismissedNeeds, id])
    keepDismissedNeeds(dismissedNeeds)
  }
  function restoreNeeds() {
    dismissedNeeds = new Set()
    keepDismissedNeeds(dismissedNeeds)
  }

  // What the workspace holds. It is counted again whenever the workspace changes.
  let home = $state<Home | null>(null)
  $effect(() => {
    app.tree
    WelcomeService.Home().then((h) => (home = h as Home))
  })

  // With no schedule the page says what it would report and how to get that, instead of leaving the sections out unexplained.
  const explain = $derived(explainsReporting(home, needsLoaded, shownNeeds.length))

  // Ideas the person has waved away stay away: a card they do not want must not come back every time.
  const dismissKey = 'flowi.home.dismissed'
  function readDismissed(): Set<string> {
    try {
      return new Set(JSON.parse(localStorage.getItem(dismissKey) ?? '[]'))
    } catch {
      return new Set() // storage can be blocked or hold something else; the cards just all show
    }
  }
  let dismissed = $state(readDismissed())
  function dismiss(id: string) {
    dismissed = new Set([...dismissed, id])
    try {
      localStorage.setItem(dismissKey, JSON.stringify([...dismissed]))
    } catch {
      /* not kept; the card is gone until the next visit */
    }
  }
  function restoreDismissed() {
    dismissed = new Set()
    try {
      localStorage.removeItem(dismissKey)
    } catch {
      /* nothing was kept to remove */
    }
  }
  const hidden = $derived(hiddenCount(home?.ideas ?? [], dismissed))
  const ideas = $derived(visibleIdeas(home?.ideas ?? [], dismissed, 4))
  let allIdeas = $state(false)
  const shownIdeas = $derived(allIdeas ? visibleIdeas(home?.ideas ?? [], dismissed, 99).shown : ideas.shown)

  function runIdea(action: string) {
    if (action.startsWith('screen:')) return app.openScreen(action, screens.find((s) => s.id === action)?.title ?? '')
    if (action === 'new-environment') return promptNewEnvironment()
    if (action === 'open-request') return void (firstRequest && app.open(firstRequest))
    app.onMenu(action) // new-request, new-flow
  }

  // Unsaved collections count too: the requests in them are as real as any.
  const collections = $derived((app.tree?.roots ?? []).filter((n) => n.kind === 'collection'))
  function firstOf(kind: string, nodes: TreeNode[]): TreeNode | undefined {
    for (const n of nodes) {
      if (n.kind === kind) return n
      const inner = firstOf(kind, n.children ?? [])
      if (inner) return inner
    }
  }
  const firstRequest = $derived(firstOf('request', collections))
  const tiles = $derived<{ n: number; label: string; note?: string; screen?: string; node?: TreeNode }[]>(
    home
      ? [
          { n: home.collections, label: 'Collections', screen: 'screen:manager' },
          { n: home.requests, label: 'Requests', note: breakdownText(home), node: firstRequest },
          { n: home.flows, label: 'Flows', node: firstOf('flow', collections) },
          // Before: this tile opened the Secrets screen, which is not the list of environments it counts.
          { n: home.environments, label: 'Environments', note: home.secretVars ? `${home.secretVars} secret ${home.secretVars === 1 ? 'value' : 'values'}` : '', node: firstOf('environment', app.tree?.roots ?? []) ?? firstOf('environment', collections), screen: undefined as string | undefined },
          { n: home.schedules, label: 'Schedules', screen: 'screen:schedules' },
          { n: home.blueprints, label: 'Blueprints', screen: 'screen:blueprints' },
        ]
      : [],
  )

  const open = (id: string) => app.openScreen(id, screens.find((s) => s.id === id)?.title ?? '')
</script>

<div class="page">
 <div class="inner">
  <div class="hello">
    <h1>{greeting(openedAt)}</h1>
    <span class="muted">{#if since && (since.chips.length || since.quiet)}You were last here <strong title={since.at}>{agoText(since.at, openedAt)}</strong>.{:else}{app.tree?.name ?? 'Home'} · your requests and flows stay on this machine{/if}</span>
  </div>

  {#if since && (since.chips.length || since.quiet)}
    <section class="sum" aria-label="Since you were last here">
      {#each since.chips as c (c.text)}<span class="chip {c.level}">{c.text}</span>{:else}<span class="chip">No runs since</span>{/each}
    </section>
  {/if}
  {#if going.length}<p class="going" role="status"><span class="pip" aria-hidden="true"></span>{going.length === 1 ? 'A flow is running' : `${going.length} flows are running`}. This page reads the results when they end.</p>{/if}

  {#if upgraded}
    <div class="upgraded" role="status">
      <div class="head"><strong>Updated to {version}</strong><Button small onclick={() => WelcomeService.DismissUpgrade()}>Got it</Button></div>
      <Markdown text={upgraded} />
    </div>
  {/if}

  {#if shownNeeds.length}
    <section class="needs" aria-label="Needs you">
      <h3><span>Needs you<span class="count">{shownNeeds.length}</span></span><span class="aside">worst first</span></h3>
      <ul>
        {#each shownNeeds as n, i (n.id)}
          <li class="need pop-in" style:--i={Math.min(i, 6)} class:fail={n.level === 'fail'} class:warn={n.level === 'warn'}>
            <span class="bar" aria-hidden="true"></span>
            <div class="what">
              <div class="line"><span class="mark" aria-hidden="true"></span><strong>{n.title}</strong>{#if n.at}<span class="when" title={n.at}>{agoText(n.at, openedAt)}</span>{/if}</div>
              <p class="detail">{n.detail}</p>
            </div>
            <div class="acts">
              {#if n.run}<Button small variant="primary" onclick={() => void openRunInInspector(n.node, n.run)}>Open the run</Button>{/if}
              {#if n.kind === 'missing'}<Button small variant="primary" onclick={() => void app.addEnvironmentRows(n.env, rowsToAdd(n))}>Set in {n.env}…</Button>{/if}
              {#if n.schedule}<Button small onclick={() => open('screen:schedules')}>Open schedules</Button>{/if}
              <Button small variant="ghost" aria-label="Dismiss {n.title}" title="Hide this until something new happens" onclick={() => dismissNeed(n.id)}>Dismiss</Button>
            </div>
          </li>
        {/each}
      </ul>
    </section>
  {/if}

  {#if explain}
    <section class="report" aria-label="Home reports back">
      <strong>Home reports back</strong>
      <span>Schedule a flow and this page tells you what happened while you were away: what failed or did not finish, which values are missing, and a summary since you were last here. It is empty now because nothing is scheduled.</span>
      <div class="row"><Button variant="primary" onclick={() => open('screen:schedules')}>Schedule a flow</Button></div>
    </section>
  {/if}

  {#if home}
    {#if home.collections === 0}
      <div class="empty">
        <strong>Nothing is set up yet.</strong>
        <span>Try the example, open a collection or import an API to get going.</span>
        <div class="row"><Button variant="primary" onclick={() => void tryExample()}>Try the example</Button><Button onclick={() => open('screen:manager')}>Collections</Button><Button onclick={() => open('screen:import')}>Import an API</Button></div>
      </div>
    {:else}
      <div class="grid2">
        {#if schedules.length}
          <div>
            <h3><span>Schedules</span><Button variant="link" onclick={() => open('screen:schedules')}>All schedules</Button></h3>
            <div class="box" role="list" aria-label="Schedules">
              {#each schedules as s (s.name)}
                <div class="r" role="listitem">
                  <span class="dot {s.disabled || !s.last ? '' : s.last.bad ? 'fail' : 'ok'}" aria-hidden="true"></span>
                  <span class="who">
                    <span class="nm"><Verb verb="FLOW" compact /><span class="nmt">{s.name}</span></span>
                    <span class="sub">{s.disabled ? 'disabled' : s.when || s.cron}{#if s.last} · last {agoText(s.last.at, openedAt)}{:else if !s.disabled} · no run yet{/if}</span>
                  </span>
                  <RunStrip marks={s.history} />
                </div>
              {/each}
            </div>
          </div>
        {/if}
        <div>
          <h3><span>Your setup</span></h3>
          <div class="tiles">
            {#each tiles as t}
              {#if t.screen || t.node}
                <button class="tile" onclick={() => (t.screen ? open(t.screen) : app.open(t.node!))}>
                  <strong class:zero={t.n === 0}>{t.n}</strong><span>{t.label}</span>{#if t.note}<em>{t.note}</em>{/if}
                </button>
              {:else}
                <div class="tile static"><strong class:zero={t.n === 0}>{t.n}</strong><span>{t.label}</span>{#if t.note}<em>{t.note}</em>{/if}</div>
              {/if}
            {/each}
          </div>
        </div>
      </div>

      {#if shownIdeas.length}
        <h3><span>Worth trying</span>{#if ideas.more && !allIdeas}<Button variant="link" onclick={() => (allIdeas = true)}>{ideas.more} more</Button>{/if}</h3>
        <div class="ideas">
          {#each shownIdeas as i (i.id)}
            <div class="idea">
              <IconButton icon="close" size={12} label="Dismiss {i.title}" hint="Don't show this again" onclick={() => dismiss(i.id)} />
              <strong>{i.title}</strong>
              <span>{i.why}</span>
              <Button small onclick={() => runIdea(i.action)}>{i.label}</Button>
            </div>
          {/each}
        </div>
      {/if}
    {/if}
  {/if}

  <div class="foot">
    <Button variant="link" title="About Flowi" onclick={() => open('screen:about')}>Version {version}</Button>
    <Button variant="link" onclick={() => open('screen:welcome')}>Welcome page</Button>
    <Button variant="link" onclick={() => open('screen:import')}>Import an API</Button>
    <Button variant="link" onclick={() => open('screen:telemetry')}>Usage reporting</Button>
    {#if hidden}<Button variant="link" onclick={restoreDismissed}>Show {hidden} hidden {hidden === 1 ? 'idea' : 'ideas'}</Button>{/if}
    {#if hiddenNeedsCount}<Button variant="link" onclick={restoreNeeds}>Show {hiddenNeedsCount} hidden {hiddenNeedsCount === 1 ? 'problem' : 'problems'}</Button>{/if}
  </div>
 </div>
</div>

<style>
  .page { position: absolute; inset: 0; overflow: auto; padding: 22px 28px 40px; }
  .inner { max-width: 1020px; margin: 0 auto; }
  .hello { display: flex; align-items: baseline; gap: 14px; flex-wrap: wrap; margin-bottom: 4px; }
  h1 { margin: 0; font-size: var(--fs-xl); font-weight: 650; }
  .muted { color: var(--muted); margin: 0; font-size: var(--fs-md); }
  .muted strong { color: var(--text); font-weight: 600; }
  /* A section label: small capitals, with a count beside it and a note or a link at the far end. */
  h3 { margin: 22px 0 8px; font-size: var(--fs-xs); font-weight: 700; letter-spacing: 0.07em; text-transform: uppercase; color: var(--muted); display: flex; align-items: center; gap: var(--sp-2); justify-content: space-between; }
  h3 :global(.link) { text-transform: none; letter-spacing: 0; font-weight: 400; font-size: var(--fs-sm); color: var(--muted); text-decoration: underline; }
  h3 :global(.link:hover) { color: var(--text); }
  .aside { text-transform: none; letter-spacing: 0; font-weight: 400; }
  .upgraded { border: 1px solid var(--line); border-radius: var(--r-lg); padding: 12px 16px; margin: 0 0 var(--sp-3); max-height: 240px; overflow: auto; background: var(--tint-accent); }
  .upgraded .head { display: flex; align-items: center; justify-content: space-between; gap: 12px; margin-bottom: 6px; }
  .report { display: flex; flex-direction: column; align-items: flex-start; gap: 6px; margin: 22px 0 0; padding: 22px 18px; border: 1px dashed var(--line-strong); border-radius: var(--r-lg); color: var(--muted); line-height: 1.45; }
  .report strong { color: var(--text); font-size: var(--fs-lg); }
  .empty { display: flex; flex-direction: column; align-items: flex-start; gap: 6px; margin-top: 22px; padding: 22px 18px; border: 1px dashed var(--line-strong); border-radius: var(--r-lg); color: var(--muted); }
  .empty strong { color: var(--text); font-size: var(--fs-lg); }
  .row { display: flex; gap: 8px; margin-top: 6px; }
  .grid2 { display: grid; grid-template-columns: repeat(auto-fit, minmax(430px, 1fr)); gap: 14px; }
  .tiles { display: grid; grid-template-columns: repeat(auto-fit, minmax(max(130px, calc(var(--font-size, 13px) * 7)), 1fr)); gap: var(--sp-2); }
  .tile { text-align: left; display: flex; flex-direction: column; gap: 2px; padding: 10px 14px; background: var(--panel); color: var(--text); border: 1px solid var(--line); border-radius: var(--r-lg); font: inherit; }
  button.tile:hover { background: var(--raised-3); }
  .tile strong { font-size: var(--fs-xl); font-weight: 650; line-height: 1.1; }
  .tile strong.zero { color: var(--muted); }
  .tile span { color: var(--muted); font-size: var(--fs-sm); overflow-wrap: anywhere; }
  .tile em { font-style: normal; color: var(--muted); font-size: var(--fs-xs); }
  .ideas { display: grid; grid-template-columns: repeat(auto-fit, minmax(280px, 1fr)); gap: var(--sp-3); }
  .idea { position: relative; display: flex; flex-direction: column; align-items: flex-start; gap: 6px; padding: 14px 34px 14px 14px; background: var(--panel); border: 1px solid var(--line); border-radius: var(--r-lg); }
  .idea span { color: var(--muted); font-size: var(--fs-sm); line-height: 1.45; flex: 1; }
  .idea :global(.iconbtn) { position: absolute; top: 4px; right: 6px; }
  /* What happened since the last visit: one chip for each fact, tinted by how much it matters. */
  .sum { display: flex; gap: var(--sp-2); margin: 12px 0 18px; flex-wrap: wrap; }
  .chip { display: inline-flex; align-items: center; padding: 0 10px; border-radius: var(--r-pill); background: color-mix(in srgb, var(--muted) 18%, transparent); color: var(--text); font-size: var(--fs-sm); line-height: 22px; white-space: nowrap; }
  .chip.fail { background: var(--fail-t); color: var(--fail); }
  .chip.warn { background: var(--warn-t); color: var(--warn); }
  .chip.ok { background: var(--ok-t); color: var(--ok); }
  .going { display: flex; align-items: center; gap: var(--sp-2); margin: 0 0 var(--sp-3); color: var(--muted); font-size: var(--fs-sm); }
  .going .pip { width: 7px; height: 7px; border-radius: 50%; background: var(--pending); }
  .needs h3 { margin-top: 22px; }
  .needs ul { list-style: none; margin: 0; padding: 0; }
  .count { margin-left: 6px; }
  /* A card for each thing: a bar in the colour of how bad it is, the one reason that matters, and the next click. */
  /* The cards arrive one after another, 25 ms apart (the first seven: the rest come with the last). */
  .need { animation-delay: calc(var(--i, 0) * var(--t-stagger)); animation-fill-mode: backwards; display: grid; grid-template-columns: 6px 1fr auto; margin-bottom: 10px; overflow: hidden; background: var(--panel); border: 1px solid var(--line); border-radius: var(--r-lg); }
  .bar { background: var(--muted); }
  .need.fail .bar { background: var(--fail); }
  .need.warn .bar { background: var(--warn); }
  .what { padding: 10px 14px; min-width: 0; }
  .line { display: flex; align-items: center; gap: var(--sp-2); font-weight: 650; font-size: var(--fs-lg); }
  /* A filled dot for a failure and a ring for a warning, so the two differ by shape and not only by colour. */
  .mark { flex: none; width: 8px; height: 8px; border-radius: 50%; box-sizing: border-box; background: var(--muted); }
  .fail .mark { background: var(--fail); }
  .warn .mark { background: none; border: 2px solid var(--warn); }
  .when { color: var(--muted); font-weight: 400; font-size: var(--fs-sm); margin-left: 2px; }
  .detail { margin: 4px 0 0; line-height: 1.5; overflow-wrap: anywhere; }
  .acts { display: flex; flex-direction: column; justify-content: center; align-items: stretch; gap: 6px; padding: 10px 14px 10px 0; }
  .acts :global(button) { justify-content: center; }
  /* Schedules: a row for each, with the strip of its last runs at the end. */
  .box { border: 1px solid var(--line); background: var(--panel); border-radius: var(--r-lg); }
  .r { display: grid; grid-template-columns: 18px 1fr auto; gap: 8px; align-items: center; padding: 8px 12px; border-bottom: 1px solid var(--line); }
  .r:last-child { border-bottom: 0; }
  .r .dot { width: 8px; height: 8px; border-radius: 50%; background: var(--muted); justify-self: center; }
  .r .dot.ok { background: var(--ok); }
  .r .dot.fail { background: var(--fail); }
  .who { min-width: 0; display: flex; flex-direction: column; }
  .nm { display: flex; align-items: center; gap: 6px; font-weight: 600; min-width: 0; }
  .nmt { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .sub { color: var(--muted); font-size: var(--fs-sm); }
  .foot { display: flex; gap: 16px; flex-wrap: wrap; justify-content: center; margin-top: var(--sp-6); font-size: var(--fs-sm); }
</style>
