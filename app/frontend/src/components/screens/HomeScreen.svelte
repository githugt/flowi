<script lang="ts">
  import Mark from '../display/Mark.svelte'
  import Peek from '../display/Peek.svelte'
  import PeekList from '../display/PeekList.svelte'
  import { changed } from '$lib/ui/motion'
  import IconButton from '../ui/IconButton.svelte'
  // The page the window opens with after the first launch: what is set up here, a box to start something, what needs
  // the person, and a journal of what was sent and run. With nothing here yet it is a start page instead: the box, and
  // other ways in. The welcome page, with the get-started steps, stays a click away.
  // Before: counts, schedules and feature ideas, so someone who sends requests by hand saw nothing of their own work.
  import { onMount, tick } from 'svelte'
  import { emit } from '$lib/app/bus'
  import Button from '../ui/Button.svelte'
  import ActivityBars from '../display/ActivityBars.svelte'
  import RunStrip from '../run/RunStrip.svelte'
  import Verb from '../display/Verb.svelte'
  import Markdown from '../display/Markdown.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import { SchedulesService, WelcomeService, WorkspaceService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { app } from '$lib/app/app.svelte'
  import { live } from '$lib/app/live'
  import { tryExample } from '$lib/home/example'
  import { screens } from '$lib/app/screens'
  import { breakdownText, filterJournal, foldRepeats, greeting, hiddenNeeds, journalDays, rowsToAdd, scheduleLine, startOf, startsBlank, unsentDrafts, visibleNeeds, type Draft, type Home, type JournalEntry, type JournalRow, type NeedsYouItem } from '$lib/home/home'
  import { saveDrafts } from '$lib/tree/move'
  import { recognise } from '$lib/request/paste'
  import { agoText } from '$lib/format/ago'
  import { keepDismissedNeeds, openRunInInspector, readDismissedNeeds } from '$lib/home/needsyou'
  import { ui } from '$lib/app/ui.svelte'
  import { onEvent } from '$lib/app/events'
  import { previousVisit, wasAway, workspaceKey } from '$lib/home/lastvisit'
  import { runningAfter, type Since } from '$lib/home/home'
  import type { SchedulesView, TreeNode } from '$lib/app/types'

  type Note = { version: string; kind: string; scope: string; text: string }
  let version = $state('')
  // Release notes since the last version that showed them; empty on the first launch and when nothing changed.
  let upgraded = $state('')
  // The same releases entry by entry, to peek into; the Markdown above is what is shown should there be none.
  let notes = $state<Note[]>([])
  let openNote = $state(-1)
  // The card shows the first few; the rest are a click away instead of behind a scroll bar of the card's own.
  const NOTES = 6
  let allNotes = $state(false)
  const severalVersions = $derived(new Set(notes.map((n) => n.version)).size > 1)
  onMount(() =>
    live<{ version: string; upgraded: string; notes?: Note[] }>('welcome', () => WelcomeService.State(), (v) => {
      version = v.version
      upgraded = v.upgraded
      notes = v.notes ?? []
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
        needs = (v).items
        needsLoaded = true
        openedAt = new Date()
      })
      .catch(ui.fail)
  }
  onMount(readNeeds)

  // What was sent and run. Read again when this window sends something, when a flow ends, and when the workspace
  // changes (a request renamed or deleted).
  let entries = $state<JournalEntry[]>([])
  let journalLoaded = $state(false)
  // What the journal held when the page first read it: an entry that is not among them has just arrived, and says so.
  let known = $state.raw<Set<string> | null>(null)
  let openEntryId = $state('')
  function readJournal() {
    WelcomeService.Journal()
      .then((v) => {
        const read: JournalEntry[] = v?.entries ?? []
        known ??= new Set(read.map((e) => e.id))
        entries = read
        journalLoaded = true
      })
      .catch(ui.fail)
  }
  const lastSent = $derived(app.panels.history[0]?.id ?? 0)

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
      if (ended) {
        readNeeds()
        readJournal()
      }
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
    WelcomeService.Since(prev).then((v) => (since = v)).catch(ui.fail)
  })
  // The schedules, for the one line about them under the journal: the same answer the Schedules screen reads.
  let schedules = $state<SchedulesView | undefined>()
  onMount(() => live<SchedulesView>('schedules', () => SchedulesService.State(), (v) => (schedules = v)))
  const scheduled = $derived(scheduleLine(schedules ?? {}))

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
  $effect(() => {
    app.tree
    lastSent
    readJournal()
  })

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

  // The start box: an address or a curl command makes a try-out request, a document is offered for import, and any
  // other words narrow the journal.
  let typed = $state('')
  const intent = $derived(startOf(typed))
  const matching = $derived(intent === 'search' ? filterJournal(entries, typed) : entries)
  let limit = $state(30)
  const days = $derived(journalDays(matching.slice(0, limit)).map((d) => ({ day: d.day, rows: foldRepeats(d.entries) })))
  // Bars run oldest to newest; the journal is newest first.
  const markOf = (e: JournalEntry) => ({ id: e.id, level: e.level, title: `${e.day} ${e.time} · ${e.title} · ${e.status}${e.took ? ' · ' + e.took : ''}` })
  const recent = $derived(entries.slice(0, 40).reverse().map(markOf))
  const todays = $derived(entries.filter((e) => e.day === 'Today').length)
  const failing = $derived(entries.filter((e) => e.day === 'Today' && e.level === 'fail').length)
  // The open row's sentence: how it went, and how long it took.
  function saidOf(e: JournalRow): string {
    const took = e.took ? ` in ${e.took}` : ''
    const when = e.since === e.time ? `at ${e.time}` : `between ${e.since} and ${e.time}`
    if (e.count > 1) return `${e.kind === 'flow' ? 'Ran' : 'Sent'} ${e.count} times ${when}, all ${e.status}.${e.took ? ` The latest took ${e.took}.` : ''}`
    if (e.kind === 'flow') return `The run ${e.status}${took}.`
    return /^\d/.test(e.status) ? `Answered ${e.status}${took}.` : `Ended ${e.status}${took}.`
  }

  async function startFrom(kind: string, text: string) {
    try {
      const secrets = await WorkspaceService.NewScratchFrom(kind, text)
      typed = ''
      if (secrets?.length) ui.toast(`A credential in the text was left out. Set ${secrets.join(', ')} in Secrets.`)
    } catch (e) {
      ui.fail(e)
    }
  }
  function offerImport(text: string) {
    const kind = recognise(text)
    if (kind) app.pasteOffer = { node: '', kind, text, http: false, field: null }
  }
  // A pasted command is taken whole here: the one-line field would drop its line breaks.
  function pasted(e: ClipboardEvent) {
    const text = e.clipboardData?.getData('text/plain') ?? ''
    const kind = recognise(text)
    if (!kind) return // an address or words go into the field as usual
    e.preventDefault()
    if (kind.id === 'curl' || kind.id === 'http') void startFrom(kind.id, text)
    else offerImport(text)
  }
  function enter() {
    if (intent === 'url' || intent === 'curl' || intent === 'http') void startFrom(intent, typed)
    else if (intent === 'import') offerImport(typed)
    else if (intent === 'search') app.openFind(typed.trim())
  }
  function newRequest() {
    if (intent === 'url' || intent === 'curl' || intent === 'http') return void startFrom(intent, typed)
    WorkspaceService.NewScratchRequest().catch(ui.fail)
  }

  const blank = $derived(journalLoaded && startsBlank(home, entries))
  const EXAMPLES = ['api.github.com/zen', 'curl https://httpbin.org/get']

  // The drafts: those never sent are listed after the journal, and any draft can be kept in a collection from here.
  const drafts = $derived<Draft[]>(home?.drafts ?? [])
  const draftNodes = $derived(new Set(drafts.map((d) => d.node)))
  // A draft flow stays where it is: its steps refer to requests of its own collection.
  const savable = $derived(drafts.filter((d) => d.kind === 'request'))
  const unsent = $derived(unsentDrafts(drafts, entries, intent === 'search' ? typed : ''))
  const UNSENT_SHOWN = 5
  let allUnsent = $state(false)
  const shownUnsent = $derived(allUnsent ? unsent : unsent.slice(0, UNSENT_SHOWN))

  // One draft is saved with its editor's own Save dialog, which offers a name.
  async function keep(node: string) {
    const n = app.find(node)
    if (!n) return
    await app.open(n)
    await tick()
    if (app.active === node) emit('keep')
  }
  function keepAll() {
    const ids = savable.map((d) => d.node)
    if (ids.length === 1) return void keep(ids[0])
    const roots = (app.tree?.roots ?? []).filter((n) => n.kind === 'collection')
    ui.place = {
      title: `Save ${ids.length} drafts`,
      action: 'Save',
      tree: 'requests',
      note: 'Each is named after its address. Choose a collection, or make one with New collection.',
      row: roots.find((n) => !n.scratch)?.id,
      omit: roots.find((n) => n.scratch)?.id,
      done: (row) => void saveDrafts(ids, row).catch(ui.fail),
    }
  }

  async function openEntry(e: Pick<JournalEntry, 'node' | 'run'>) {
    if (e.run) return void openRunInInspector(e.node, e.run)
    const n = app.find(e.node)
    if (n) await app.open(n)
  }
  // The editor does the sending or running, so a protected environment and missing inputs are asked about as ever.
  async function again(e: Pick<JournalEntry, 'node' | 'kind'>) {
    const n = app.find(e.node)
    if (!n) return
    await app.open(n)
    await tick() // the editor has to be on screen to hear it
    if (app.active !== e.node) return
    if (e.kind === 'flow') emit('run')
    else emit('send')
  }
</script>

{#snippet startBox()}
  <div class="start" class:big={blank} onpaste={pasted}>
    <TextInput bind:value={typed} mono label="Start or search" placeholder={blank ? 'Paste a URL or a curl command' : 'Paste a URL or a curl command, or search what you sent'} onenter={enter} />
    <Button variant="primary" onclick={newRequest}>New request</Button>
  </div>
  {#if intent === 'url'}<p class="hint">Press Enter to make a request to this address.</p>
  {:else if intent === 'curl' || intent === 'http'}<p class="hint">Press Enter to make a request from this.</p>
  {:else if intent === 'search' && !blank}<p class="hint">Showing what matches here. Press Enter to search saved responses and runs too.</p>{/if}
{/snippet}

<div class="page">
 <div class="inner" class:blank>
  <div class="hello">
    <h1>{greeting(openedAt)}</h1>
    <span class="muted">{#if since && (since.chips.length || since.quiet)}You were last here <strong title={since.at}>{agoText(since.at, openedAt)}</strong>.{:else if blank}Send your first request, or bring an API you already have.{:else}{app.tree?.name ?? 'Home'} · your requests and flows stay on this machine{/if}</span>
  </div>

  {#if since && (since.chips.length || since.quiet)}
    <section class="sum" aria-label="Since you were last here">
      {#each since.chips as c (c.text)}<span class="chip {c.level}">{c.text}</span>{:else}<span class="chip">No runs since</span>{/each}
    </section>
  {/if}
  {#if going.length}<p class="going" role="status"><span class="pip" aria-hidden="true"></span>{going.length === 1 ? 'A flow is running' : `${going.length} flows are running`}. This page reads the results when they end.</p>{/if}

  {#if upgraded}
    <div class="upgraded" role="status">
      <div class="head"><strong>{version.startsWith('dev') ? 'What is new' : `Updated to ${version}`}</strong><Button small onclick={() => WelcomeService.DismissUpgrade()}>Got it</Button></div>
      {#if notes.length}
        <PeekList label="What is new">
          {#each allNotes ? notes : notes.slice(0, NOTES) as n, i (i)}
            <!-- A line that opens unwraps itself: showing the same words again below would add nothing. -->
            <Peek open={openNote === i} ontoggle={() => (openNote = openNote === i ? -1 : i)}>
              {#snippet head()}
                {#if severalVersions}<span class="ver">{n.version === 'Unreleased' ? '' : n.version}</span>{/if}
                <span class="kind {n.kind}">{n.kind}</span>
                <span class="note" class:whole={openNote === i}>{#if n.scope}<strong>{n.scope}</strong>{' '}{/if}{n.text}</span>
              {/snippet}
            </Peek>
          {/each}
        </PeekList>
        {#if notes.length > NOTES}<Button variant="link" small onclick={() => (allNotes = !allNotes)}>{allNotes ? 'Show fewer' : `Show all ${notes.length}`}</Button>{/if}
      {:else}
        <Markdown text={upgraded} />
      {/if}
    </div>
  {/if}

  <!-- What is set up, on one line. Before: six boxes beside the schedules. -->
  {#if home && home.collections > 0}
    <div class="strip" role="group" aria-label="Your setup">
      {#each tiles as t (t.label)}
        {#if t.screen || t.node}
          <button class="stat" title={t.note || undefined} onclick={() => (t.screen ? open(t.screen) : app.open(t.node!))}><strong class:zero={t.n === 0} use:changed={String(t.n)}>{t.n}</strong><span>{t.label.toLowerCase()}</span></button>
        {:else}
          <div class="stat" title={t.note || undefined}><strong class:zero={t.n === 0}>{t.n}</strong><span>{t.label.toLowerCase()}</span></div>
        {/if}
      {/each}
    </div>
  {/if}

  {#if home}
    {@render startBox()}
  {/if}
  {#if blank}
    <div class="eg">for example {#each EXAMPLES as x (x)}<Button small variant="ghost" onclick={() => (typed = x)}>{x}</Button>{/each}</div>
    <div class="ways" role="group" aria-label="Other ways to start">
      <div class="way"><strong>Try the example</strong><span>A small API that runs on this machine, with requests and a flow ready to send.</span><Button small onclick={() => void tryExample()}>Try it</Button></div>
      <div class="way"><strong>Import an API</strong><span>OpenAPI, AsyncAPI, Postman, Bruno, Insomnia, HAR and more.</span><Button small onclick={() => open('screen:import')}>Import</Button></div>
      <div class="way"><strong>Open a collection</strong><span>A folder or a Git repository that already holds one.</span><Button small onclick={() => open('screen:manager')}>Open</Button></div>
    </div>
  {/if}

  {#if shownNeeds.length}
    <section class="needs" aria-label="Needs you">
      <h3><span>Needs you<span class="count">{shownNeeds.length}</span></span><span class="aside">worst first</span></h3>
      <ul>
        {#each shownNeeds as n, i (n.id)}
          <li class="need pop-in" style:--i={Math.min(i, 6)} class:fail={n.level === 'fail'} class:warn={n.level === 'warn'}>
            <span class="sym" aria-hidden="true"><Mark g={n.level === 'fail' ? '✕' : '!'} /></span>
            <div class="what">
              <div class="line"><strong>{n.title}</strong>{#if n.at}<span class="when" title={n.at}>{agoText(n.at, openedAt)}</span>{/if}</div>
              <p class="detail">{n.detail}</p>
            </div>
            <div class="acts">
              {#if n.run}<Button small variant="primary" onclick={() => void openRunInInspector(n.node, n.run)}>Open the run</Button>{/if}
              {#if n.notebook && n.node}<Button small variant="primary" onclick={() => app.openScreen(n.node, n.notebook.split('/').pop() ?? n.notebook)}>Open the notebook</Button>{/if}
              {#if n.kind === 'missing'}<Button small variant="primary" onclick={() => void app.addEnvironmentRows(n.env, rowsToAdd(n))}>Set in {n.env}…</Button>{/if}
              {#if n.schedule}<Button small onclick={() => open('screen:schedules')}>Open schedules</Button>{/if}
              <IconButton icon="close" size="xs" label="Dismiss {n.title}" hint="Hide this until something new happens" onclick={() => dismissNeed(n.id)} />
            </div>
          </li>
        {/each}
      </ul>
    </section>
  {/if}

  <!-- The schedules in one line: inside the activity card as its status strip, on its own when there is no card. -->
  {#snippet strip()}
    <section class="sched" aria-label="Schedules">
      <i class="led" class:on={!scheduled || schedules?.runner?.state === 'running'} aria-hidden="true"></i>
      {#if app.tree?.selected}<strong>{app.tree.selected}</strong>{/if}
      <span class="what">
        {#if scheduled}<strong>{scheduled.count}</strong><span>{#if scheduled.next}{' '}· {scheduled.next}{/if} · <span class:bad={scheduled.bad}>{scheduled.last}</span></span>{/if}
        {#if !scheduled}<span>{todays} today</span>{/if}
        {#if failing}<span class="bad">· {failing} failing{scheduled ? ' today' : ''}</span>{/if}
      </span>
      {#if scheduled?.history.length}<RunStrip marks={scheduled.history} />{/if}
      {#if scheduled}<Button small onclick={() => open('screen:schedules')}>Schedules</Button>{/if}
    </section>
  {/snippet}

  {#if scheduled && !(home && journalLoaded && !blank)}
    <div class="alone">{@render strip()}</div>
  {/if}

  {#if home && journalLoaded && !blank}
    <section class="journal" aria-label="Journal">
      <div class="log">
        <header class="cardhead">
          <div><strong>Activity</strong><span>{entries.length} {entries.length === 1 ? 'send or run' : 'sends and runs'}</span></div>
          <span class="aside-end">
            <span>Point to read · click to pin</span>
            {#if recent.length > 1}<ActivityBars marks={recent} label="The last {recent.length} sends and runs" />{/if}
          </span>
        </header>
        {@render strip()}
        {#if days.length}
          <PeekList>
            {#each days as d (d.day)}
              <h2>{d.day}</h2>
              {#each d.rows as e (e.id)}
                <Peek open={openEntryId === e.id} tone={e.level === 'fail' ? 'bad' : e.level === 'warn' ? 'warn' : 'ok'} fresh={!!known && !known.has(e.id)} ontoggle={() => (openEntryId = openEntryId === e.id ? '' : e.id)}>
                  {#snippet head()}
                    <time>{e.time}</time>
                    <span class="verb"><Verb verb={e.verb} short compact /></span>
                    <span class="name"><span class="title">{e.title}</span>{#if e.count > 1}<span class="times">×{e.count}</span>{/if}<span class="where">{e.where}</span></span>
                    <span class="took num">{e.took}</span>
                    <span class="end"><span class="status {e.level}">{e.status}</span></span>
                  {/snippet}
                  {#if e.address}<pre class="address sensitive">{e.address}</pre>{/if}
                  <p class="said">{saidOf(e)}</p>
                  {#if e.reason}<p class="why sensitive">{e.reason}</p>{/if}
                  {#if e.steps?.length}
                    <div class="steps" role="img" aria-label="{e.steps.filter((s) => s === 'ok').length} of {e.steps.length} steps passed">
                      {#each e.steps as s, i (i)}<i class={s}></i>{/each}
                    </div>
                  {/if}
                  <div class="acts">
                    <Button small variant="primary" aria-label="{e.run ? 'Open the run of' : 'Open'} {e.title}" onclick={() => void openEntry(e)}>{e.run ? 'Open the run' : 'Open'}</Button>
                    <Button small aria-label="{e.kind === 'flow' ? 'Run' : 'Send'} {e.title} again" onclick={() => void again(e)}>{e.kind === 'flow' ? 'Run again' : 'Send again'}</Button>
                    {#if e.kind === 'request' && draftNodes.has(e.node)}<Button small aria-label="Save {e.title}" onclick={() => void keep(e.node)}>Save…</Button>{/if}
                  </div>
                </Peek>
              {/each}
            {/each}
          </PeekList>
        {/if}
        {#if matching.length > limit}<footer><Button variant="link" small onclick={() => (limit += 30)}>Show older</Button></footer>{/if}
      </div>

      {#if unsent.length}
        <h2>Not sent yet</h2>
        <ol aria-label="Not sent yet">
          {#each shownUnsent as d (d.node)}
            <li class="entry unsent">
              <span></span>
              <span class="rail" aria-hidden="true"></span>
              <div class="card">
                <div class="head">
                  <Verb verb={d.verb} short compact />
                  <span class="name"><Button variant="link" title="Open {d.title}" onclick={() => void openEntry({ node: d.node, run: '' })}>{d.title}</Button><span class="where">Drafts</span></span>
                  <Button small aria-label="{d.kind === 'flow' ? 'Run' : 'Send'} {d.title}" onclick={() => void again(d)}>{d.kind === 'flow' ? 'Run' : 'Send'}</Button>
                  {#if d.kind === 'request'}<Button small aria-label="Save {d.title}" onclick={() => void keep(d.node)}>Save…</Button>{/if}
                </div>
              </div>
            </li>
          {/each}
        </ol>
        {#if unsent.length > shownUnsent.length}<p class="more"><Button variant="link" onclick={() => (allUnsent = true)}>Show all {unsent.length}</Button></p>{/if}
      {/if}

      {#if !days.length && !unsent.length}
        <p class="none">{intent === 'search' ? 'Nothing here matches. Press Enter to search saved responses and runs.' : 'Nothing sent or run yet. What you send and run is listed here.'}</p>
      {/if}
    </section>

    {#if savable.length && intent !== 'search'}
      <section class="tail" aria-label="Drafts">
        <span>{savable.length === 1 ? '1 draft is' : `${savable.length} drafts are`} not in a collection</span>
        <Button small variant="primary" onclick={keepAll}>{savable.length === 1 ? 'Save it…' : 'Save them together…'}</Button>
      </section>
    {/if}
  {/if}

  <div class="foot">
    <Button variant="link" title="About Flowi: the build number and the licence" onclick={() => open('screen:about')}>About Flowi</Button>
    <Button variant="link" onclick={() => open('screen:welcome')}>Welcome page</Button>
    <Button variant="link" title="A small collection with a demo server of its own: its flows run at once" onclick={() => void tryExample()}>Try the example</Button>
    <Button variant="link" onclick={() => open('screen:import')}>Import an API</Button>
    <Button variant="link" onclick={() => open('screen:telemetry')}>Usage reporting</Button>
    {#if hiddenNeedsCount}<Button variant="link" onclick={restoreNeeds}>Show {hiddenNeedsCount} hidden {hiddenNeedsCount === 1 ? 'problem' : 'problems'}</Button>{/if}
  </div>
 </div>
</div>

<style>
  .page { position: absolute; inset: 0; overflow: auto; padding: calc(var(--sp-5) + var(--sp-0-5)) calc(var(--sp-6) + var(--sp-1)) calc(var(--sp-8) + var(--sp-2)); }
  .inner { max-width: 900px; margin: 0 auto; }
  .hello { display: flex; align-items: baseline; gap: calc(var(--sp-3) + var(--sp-0-5)); flex-wrap: wrap; margin-bottom: var(--sp-1); }
  h1 { margin: 0; font-size: var(--fs-xl); font-weight: var(--fw-strong); }
  .muted { color: var(--muted); margin: 0; font-size: var(--fs-md); }
  .muted strong { color: var(--text); font-weight: var(--fw-strong); }
  /* A section label: small capitals, with a count beside it and a note or a link at the far end. */
  h3 { margin: calc(var(--sp-5) + var(--sp-0-5)) 0 var(--sp-2); font-size: var(--fs-xs); font-weight: var(--fw-bold); letter-spacing: var(--ls-caps); text-transform: uppercase; color: var(--muted); display: flex; align-items: center; gap: var(--sp-2); justify-content: space-between; }
  h3 :global(.link) { text-transform: none; letter-spacing: 0; font-weight: var(--fw-normal); font-size: var(--fs-sm); color: var(--muted); text-decoration: underline; }
  h3 :global(.link:hover) { color: var(--text); }
  .aside { text-transform: none; letter-spacing: 0; font-weight: var(--fw-normal); }
  .upgraded { border: 1px solid var(--line); border-radius: var(--r-lg); padding: var(--sp-3) var(--sp-4); margin: 0 0 var(--sp-3); background: var(--tint-accent); }
  .upgraded :global(.md) { max-height: 240px; overflow: auto; }
  .upgraded .head { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-3); margin-bottom: var(--sp-1-5); }
  .strip { display: flex; flex-wrap: wrap; margin-top: var(--sp-4); overflow: hidden; border: 1px solid var(--line); border-radius: var(--r-lg); background: var(--panel); }
  .stat { flex: 1 0 auto; display: flex; align-items: baseline; gap: var(--sp-1-5); padding: var(--sp-2) var(--sp-3); background: none; color: var(--text); border: 0; box-shadow: 1px 0 0 var(--line); border-radius: 0; font: inherit; white-space: nowrap; }
  button.stat:hover { background: var(--raised-3); }
  .stat strong { font-size: var(--fs-lg); font-weight: var(--fw-strong); font-variant-numeric: tabular-nums; }
  .stat strong.zero { color: var(--muted); }
  .stat span { color: var(--muted); font-size: var(--fs-sm); }
  /* What happened since the last visit: one chip for each fact, tinted by how much it matters. */
  .sum { display: flex; gap: var(--sp-2); margin: var(--sp-3) 0 calc(var(--sp-4) + var(--sp-0-5)); flex-wrap: wrap; }
  .chip { display: inline-flex; align-items: center; padding: 0 var(--sp-2-5); border-radius: var(--r-pill); background: color-mix(in srgb, var(--muted) 18%, transparent); color: var(--text); font-size: var(--fs-sm); line-height: 22px; white-space: nowrap; }
  .chip.fail { background: var(--fail-t); color: var(--fail-text); }
  .chip.warn { background: var(--warn-t); color: var(--warn); }
  .chip.ok { background: var(--ok-t); color: var(--ok); }
  .going { display: flex; align-items: center; gap: var(--sp-2); margin: 0 0 var(--sp-3); color: var(--muted); font-size: var(--fs-sm); }
  .going .pip { width: 7px; height: 7px; border-radius: 50%; background: var(--pending); }
  .needs h3 { margin-top: calc(var(--sp-5) + var(--sp-0-5)); }
  .needs ul { list-style: none; margin: 0; padding: 0; overflow: hidden; background: var(--panel); border: 1px solid var(--line); border-radius: var(--r-lg); }
  .count { margin-left: var(--sp-1-5); }
  /* One card, a row for each thing: a mark for how bad it is, the one reason that matters, and the next click. */
  /* The rows arrive one after another, 25 ms apart (the first seven: the rest come with the last). */
  .need { animation-delay: calc(var(--i, 0) * var(--t-stagger)); animation-fill-mode: backwards; display: grid; grid-template-columns: auto minmax(0, 1fr) auto; gap: var(--sp-3); align-items: center; padding: var(--sp-3) var(--sp-4); }
  .need + .need { border-top: 1px solid var(--line); }
  /* A cross for a failure and an exclamation mark for a warning, so the two differ by shape and not only by colour. */
  .sym { display: grid; place-items: center; width: 26px; height: 26px; border-radius: 50%; font-weight: var(--fw-bold); background: var(--tint-hover); color: var(--muted); }
  /* Solid and bright, with a ring of the same colour: these are what the eye should land on first. The mark is the window's
     own background, so it reads on the red and the amber of every theme. Before: a dim mark on a faint tint. */
  .need.fail .sym { background: var(--fail); color: var(--bg); box-shadow: 0 0 0 4px var(--fail-t); }
  .need.warn .sym { background: var(--ic-amber); color: var(--bg); box-shadow: 0 0 0 4px var(--warn-t); }
  .sym :global(svg) { stroke-width: 2.6; }
  .what { min-width: 0; }
  .line { display: flex; align-items: baseline; flex-wrap: wrap; gap: var(--sp-2); font-weight: var(--fw-strong); }
  .when { color: var(--muted); font-weight: var(--fw-normal); font-size: var(--fs-sm); }
  .detail { margin: var(--sp-0-5) 0 0; color: var(--muted); line-height: 1.45; overflow-wrap: anywhere; }
  .acts { display: flex; align-items: center; gap: var(--sp-1-5); }
  @media (max-width: 760px) { .need { grid-template-columns: auto minmax(0, 1fr); } .acts { grid-column: 2; flex-wrap: wrap; } }
  .start { display: flex; gap: var(--sp-2); align-items: center; margin-top: var(--sp-4); padding: var(--sp-2); background: var(--panel); border: 1px solid var(--line); border-radius: var(--r-lg); }
  /* Nothing here yet: the page is a start page, narrow and centred, with a larger box. */
  .inner.blank { max-width: 720px; }
  .blank .hello { flex-direction: column; align-items: center; gap: var(--sp-0-5); margin-top: var(--sp-6); text-align: center; }
  .start.big { margin-top: var(--sp-5); padding: var(--sp-3); }
  .start.big :global(.field), .start.big :global(button) { height: 42px; }
  .blank .hint { text-align: center; }
  .eg { display: flex; justify-content: center; align-items: center; flex-wrap: wrap; gap: var(--sp-1-5); margin-top: var(--sp-2); color: var(--muted); font-size: var(--fs-sm); }
  .eg :global(button) { font-family: var(--mono); font-size: var(--fs-sm); }
  .ways { display: grid; grid-template-columns: repeat(auto-fit, minmax(200px, 1fr)); gap: var(--sp-3); margin-top: calc(var(--sp-6) + var(--sp-1)); }
  .way { display: flex; flex-direction: column; align-items: flex-start; gap: var(--sp-1-5); padding: calc(var(--sp-3) + var(--sp-0-5)); background: var(--panel); border: 1px solid var(--line); border-radius: var(--r-lg); }
  .way span { flex: 1; color: var(--muted); font-size: var(--fs-sm); line-height: 1.45; }
  .entry.unsent { --mark: color-mix(in srgb, var(--muted) 55%, transparent); }
  .unsent .card { background: none; border-style: dashed; }
  .tail { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-3); margin-top: var(--sp-4); padding: var(--sp-2) var(--sp-3); background: var(--panel); border: 1px solid var(--line); border-radius: var(--r-lg); }
  .hint { margin: var(--sp-1) var(--sp-0-5) 0; color: var(--muted); font-size: var(--fs-sm); }
  /* The activity card: what it is, the state of things in one strip, then what was done, by day, on one rail. */
  .log { margin-top: var(--sp-4); background: var(--panel); border: 1px solid var(--line); border-radius: var(--r-xl); padding: var(--sp-3) var(--sp-3) var(--sp-2); }
  .cardhead { display: flex; align-items: baseline; justify-content: space-between; gap: var(--sp-3); padding: 0 var(--sp-1) var(--sp-2); }
  .cardhead div { display: flex; align-items: baseline; gap: var(--sp-2); }
  .cardhead strong { font-size: var(--fs-lg); font-weight: var(--fw-strong); }
  .cardhead span { color: var(--muted); font-size: var(--fs-sm); }
  .cardhead .aside-end { display: flex; align-items: center; gap: var(--sp-3); }
  .log footer { border-top: 1px solid var(--line); margin-top: var(--sp-2); padding-top: var(--sp-2); }
  .journal h2 { margin: var(--sp-3) 0 var(--sp-1); padding-left: var(--sp-2-5); color: var(--muted); font: var(--fw-bold) var(--fs-xs) var(--mono); letter-spacing: var(--ls-caps); text-transform: uppercase; }
  .journal ol { list-style: none; margin: 0; padding: 0; }
  .entry { display: grid; grid-template-columns: 46px 18px minmax(0, 1fr); align-items: stretch; --mark: var(--ok); }
  .entry.warn { --mark: var(--warn); }
  .entry.fail { --mark: var(--fail); }
  time { padding-top: var(--sp-3); color: var(--muted); font: var(--fs-sm) var(--mono); }
  .rail { position: relative; }
  .rail::before { content: ''; position: absolute; left: 8px; top: 0; bottom: 0; width: 1px; background: var(--line); }
  .rail::after { content: ''; position: absolute; left: 5px; top: 15px; width: 7px; height: 7px; border-radius: 50%; background: var(--mark); }
  .card { margin: var(--sp-1) 0; overflow: hidden; background: var(--panel); border: 1px solid var(--line); border-radius: var(--r-lg); }
  .head { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-1-5) var(--sp-3); }
  .name { flex: 1; min-width: 0; display: flex; align-items: baseline; gap: var(--sp-2); overflow: hidden; white-space: nowrap; }
  .name :global(.link) { color: var(--text); font-weight: var(--fw-strong); overflow: hidden; text-overflow: ellipsis; }
  .where { color: var(--muted); font-size: var(--fs-sm); overflow: hidden; text-overflow: ellipsis; }
  .status { padding: 0 var(--sp-2); border-radius: var(--r-pill); background: color-mix(in srgb, var(--mark) 16%, transparent); color: var(--mark); font-size: var(--fs-sm); font-weight: var(--fw-strong); line-height: 20px; white-space: nowrap; }
  .why { margin: 0 0 var(--sp-2); padding: var(--sp-1-5) var(--sp-3); border-radius: var(--r-md); background: var(--fail-t); color: var(--fail-text); font: var(--fs-sm) var(--mono); overflow-wrap: anywhere; user-select: text; -webkit-user-select: text; }
  .said { margin: 0 0 var(--sp-2); color: var(--muted); font-size: var(--fs-sm); }
  .address { margin: 0 0 var(--sp-2); padding: var(--sp-1-5) var(--sp-3); border: 1px solid var(--line); border-radius: var(--r-md); background: var(--sunk); font: var(--fs-sm) var(--mono); white-space: pre-wrap; overflow-wrap: anywhere; user-select: text; -webkit-user-select: text; }
  /* One flat segment for each step of the run. */
  .steps { display: flex; gap: var(--sp-0-5); max-width: 360px; margin: 0 0 var(--sp-2); transform-origin: left; animation: grow-x var(--t-slow) var(--ease-out); }
  .steps i { flex: 1; height: var(--sp-1); border-radius: var(--r-sm); background: var(--ok); }
  .steps i.bad { background: var(--fail); }
  .steps i.no { background: var(--line); }
  .took { flex: none; color: var(--muted); font: var(--fs-sm) var(--mono); }
  .end { flex: none; width: 96px; display: flex; justify-content: flex-end; }
  .journal time { flex: none; width: 46px; padding: 0; }
  .verb { flex: none; width: 46px; display: inline-flex; }
  .title { font-weight: var(--fw-strong); overflow: hidden; text-overflow: ellipsis; }
  .times { flex: none; color: var(--muted); font-size: var(--fs-sm); }
  .status.ok { --mark: var(--ok); }
  .status.warn { --mark: var(--warn); }
  /* The red itself is too faint as small text on its own tint. */
  .status.fail { --mark: var(--fail); color: var(--fail-text); }
  .t { flex: none; width: 46px; color: var(--muted); font: var(--fs-sm) var(--mono); }
  .kind { flex: none; width: 66px; text-align: center; border: 1px solid var(--line); border-radius: var(--r-sm); font: var(--fs-sm) var(--mono); color: var(--muted); }
  .kind.new { color: var(--accent); }
  .kind.fixed { color: var(--warn); }
  .ver { flex: none; min-width: 6ch; color: var(--muted); font: var(--fs-sm) var(--mono); }
  .note { min-width: 0; overflow: hidden; white-space: nowrap; text-overflow: ellipsis; }
  .note.whole { white-space: normal; }
  .led { flex: none; width: 8px; height: 8px; border-radius: 50%; background: var(--muted); }
  .led.on { background: var(--ok); box-shadow: 0 0 0 4px var(--ok-t); }
  .none { margin: calc(var(--sp-5) + var(--sp-0-5)) var(--sp-0-5) 0; color: var(--muted); }
  .more { text-align: center; margin: var(--sp-2) 0 0; }
  .sched { display: flex; align-items: center; gap: var(--sp-2); padding: var(--sp-1-5) var(--sp-3); background: var(--sunk); border: 1px solid var(--line); border-radius: var(--r-lg); font-size: var(--fs-sm); }
  .alone { margin-top: var(--sp-4); }
  .sched .what { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .sched .what span { color: var(--muted); font-size: var(--fs-sm); }
  .sched .what .bad { color: var(--fail-text); }
  .foot { display: flex; gap: var(--sp-4); flex-wrap: wrap; justify-content: center; margin-top: var(--sp-6); font-size: var(--fs-sm); }
</style>
