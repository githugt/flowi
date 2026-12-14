<script lang="ts">
  import Modal from '../ui/Modal.svelte'
  import { listKeyTarget } from '$lib/keys/listkeys'
  import { isEnter } from '$lib/keys/enterkey'
  // Cmd/Ctrl+Shift+P: every action of the window's menu by name, filtered as you type. Enter runs the highlighted one,
  // the arrows move, Escape or a click outside closes it. It also opens requests, flows and environments by name.
  // Cmd/Ctrl+K opens the same box as "Find anything" (app.findMode): what the workspace holds, in groups by kind, found
  // by name, URL, step, variable and more (lib/menu/find.ts); a leading ">" turns it into the command list.
  import { tick } from 'svelte'
  import { app } from '$lib/app/app.svelte'
  import StatusIcon from '../display/StatusIcon.svelte'
  import { commandList, filterCommands, itemCommands, overviewCommands } from '$lib/menu/commands'
  import { pageNode } from '$lib/collection/collectionpage'
  import SearchField from '../ui/SearchField.svelte'
  import Button from '../ui/Button.svelte'
  import Tabs from '../ui/Tabs.svelte'
  import Verb from '../display/Verb.svelte'
  import Icon from '../display/Icon.svelte'
  import { WorkspaceService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import { FIND_ICON, cutRanges, findAnything, flatHits, historyQuery, nodesById, pastGroups, previewOf, recentFinds, type FindEntry, type FindHit, type HistoryHit } from '$lib/menu/find'
  import { openRunInInspector } from '$lib/home/needsyou'
  import { agoText } from '$lib/format/ago'
  import { goToGroup, gotoEntries } from '$lib/menu/goto'
  import { isMac } from '$lib/menu/commands'
  import { placeSlug, typeTerm } from '$lib/tree/devstatus'

  let query = $state('')
  let index = $state(0)
  let field = $state<HTMLInputElement>()
  let list = $state<HTMLDivElement>()
  const commands = $derived(
    app.paletteOpen
      ? [...commandList((a) => app.onMenu(a), app.paletteContext()), ...overviewCommands(app.tree?.roots ?? [], (id, label) => app.openScreen(pageNode(id), label))]
      : [],
  )
  // The workspace's requests, flows and environments are reached from the same box. With no text, the items that are
  // open lead (a short "recent" list); with text, every match shows. A leading ">" asks for commands only.
  const tabIds = $derived(app.tabs.map((t) => t.node).reverse())
  const items = $derived(app.paletteOpen ? itemCommands(app.tree?.roots ?? [], tabIds, (n) => void app.open(n)) : [])
  const commandsOnly = $derived(query.trimStart().startsWith('>'))
  const text = $derived(commandsOnly ? query.trimStart().slice(1) : query)
  const problemRows = $derived(new Set(app.panels.problems.flatMap((p) => (p.node ? [p.node] : []))))
  const shown = $derived(
    commandsOnly
      ? filterCommands(commands, text, { problems: problemRows })
      : text.trim()
        ? [...filterCommands(items, text, { problems: problemRows }), ...filterCommands(commands, text, { problems: problemRows })]
        : [...items.filter((c) => tabIds.includes(c.id.slice(5))).slice(0, 5), ...commands],
  )

  // "Find anything": the index is read from Go each time the box opens (names only, built in memory), so it is never
  // out of date; the words are ranked here as they are typed.
  let entries = $state<FindEntry[]>([])
  let reading = $state(false)
  const finding = $derived(app.findMode && !commandsOnly)
  // Saved responses and runs are read from disk by Go as the words are typed (a pause first, so a keystroke does not read the
  // files), and listed after what the workspace holds. They are not part of the index: that is names, built in memory.
  let past = $state<HistoryHit[]>([])
  let reachingPast = $state(false)
  $effect(() => {
    const ask = finding ? historyQuery(query) : null
    if (!ask) {
      past = []
      reachingPast = false
      return
    }
    let current = true
    reachingPast = true
    const timer = setTimeout(() => {
      WorkspaceService.SearchHistory(ask)
        .then((found) => current && (past = (found ?? [])))
        .catch(ui.fail)
        .finally(() => current && (reachingPast = false))
    }, 200)
    return () => {
      current = false
      clearTimeout(timer)
    }
  })
  // The window's own screens and panels (Home, Settings, Trash, Replayer, Activity…) are found by the same words and listed
  // under "Go to" first; an empty box lists the main ones after what is open.
  const goto = $derived(finding ? gotoEntries(app.tree?.roots ?? []) : [])
  const groups = $derived(
    finding
      ? query.trim()
        ? [...findAnything([...goto, ...entries], query, { problems: problemRows }), ...pastGroups(past)]
        : [...recentFinds(entries, tabIds), ...goToGroup(goto)]
      : [],
  )
  // The tabs under the field narrow the list to one kind; a kind that has no hits any more falls back to all of them.
  let kind = $state('all')
  const activeKind = $derived(groups.some((g) => g.kind === kind) ? kind : 'all')
  const shownGroups = $derived(activeKind === 'all' ? groups : groups.filter((g) => g.kind === activeKind))
  const kindTabs = $derived([{ id: 'all', label: 'All', count: groups.reduce((n, g) => n + g.hits.length + g.more, 0) }, ...groups.map((g) => ({ id: g.kind as string, label: g.title, count: g.hits.length + g.more }))])
  const hits = $derived(flatHits(shownGroups))
  const firstOf = $derived(shownGroups.map((_, i) => shownGroups.slice(0, i).reduce((n, g) => n + g.hits.length, 0)))
  const total = $derived(groups.reduce((n, g) => n + g.hits.length + g.more, 0))

  // The words that narrow the list, offered as chips under the field: each adds its term to the query, so everything stays typeable.
  const TERMS = ['tag:', 'status:', 'type:', 'in:', 'uses:', 'response:', 'last:', 'has:problems']
  function addTerm(term: string) {
    query = (query.trim() + ' ' + term).trim()
    tick().then(() => field?.focus())
  }
  const hasTerm = (term: string) => query.toLowerCase().split(/\s+/).includes(term.toLowerCase())
  // Toggling a term of the side lists: the same words a person would type, added to the query or taken out of it.
  function toggleTerm(term: string) {
    const parts = query.split(/\s+/).filter(Boolean)
    const at = parts.findIndex((p) => p.toLowerCase() === term.toLowerCase())
    if (at >= 0) parts.splice(at, 1)
    else parts.push(term)
    query = parts.join(' ')
  }
  // What the hits have in common, to narrow by: where they live, what type they are, their status and tags, with how many.
  interface Facet { title: string; rows: { name: string; term: string; n: number }[] }
  const facets = $derived.by<Facet[]>(() => {
    const count = (pick: (e: FindEntry) => [string, string][]) => {
      const m = new Map<string, { name: string; term: string; n: number }>()
      for (const g of groups) for (const h of g.hits) for (const [name, term] of pick(h.entry)) m.set(term, { name, term, n: (m.get(term)?.n ?? 0) + 1 })
      return [...m.values()].sort((a, b) => b.n - a.n || a.name.localeCompare(b.name)).slice(0, 8)
    }
    return [
      { title: 'Collection', rows: count((e) => (e.where && (e.kind === 'request' || e.kind === 'flow') ? [[e.where.split(' / ')[0], 'in:' + placeSlug(e.where.split(' / ')[0])]] : [])) },
      { title: 'Type', rows: count((e) => (e.type ? [[typeTerm(e.type), 'type:' + typeTerm(e.type)]] : [])) },
      { title: 'Status', rows: count((e) => (e.status ? [[e.status, 'status:' + e.status]] : [])) },
      { title: 'Tag', rows: count((e) => (e.tags ?? []).map((t): [string, string] => [t, 'tag:' + t])) },
    ].filter((f) => f.rows.length)
  })
  const current = $derived(finding ? hits[index] : undefined)
  const rows = $derived(finding ? hits.length : shown.length)
  const nodes = $derived(finding ? nodesById(app.tree?.roots ?? []) : new Map())
  const mod = isMac() ? '⌘' : 'Ctrl+'
  $effect(() => {
    if (!app.paletteOpen || !app.findMode) return
    let current = true
    reading = true
    WorkspaceService.SearchIndex()
      .then((list) => current && (entries = list))
      .catch(ui.fail)
      .finally(() => current && (reading = false))
    return () => {
      current = false
    }
  })

  // Each time it opens: an empty field (or the words it was opened with), the first command highlighted, the cursor in the field.
  $effect(() => {
    if (!app.paletteOpen) return
    query = app.findSeed
    app.findSeed = ''
    index = 0
    tick().then(() => field?.focus())
  })
  $effect(() => {
    void query
    index = 0
  })

  function close() {
    app.paletteOpen = false
  }
  // Enter opens the hit; Cmd/Ctrl+Enter opens it behind the tab in front. A hit with no row of its own opens its screen.
  function openHit(h: FindHit, behind: boolean) {
    const e = h.entry
    const n = e.node ? nodes.get(e.node) : undefined
    close()
    if (e.past?.run) void openRunInInspector(e.node ?? '', e.past.run)
    else if (n) void app.open(n, !behind)
    else if (e.screen) app.openScreen(e.screen, e.screenLabel || e.title)
    else if (e.action) app.onMenu(e.action)
  }
  function runAt(i: number, behind = false) {
    if (finding) {
      if (hits[i]) openHit(hits[i], behind)
      return
    }
    const c = shown[i]
    if (!c) return
    close()
    c.run()
  }
  function keys(e: KeyboardEvent) {
    if (e.key === 'Escape') close()
    else if (e.key === 'ArrowDown' || e.key === 'ArrowUp') index = listKeyTarget(e.key, index, rows)!
    else if (isEnter(e)) runAt(index, e.ctrlKey || e.metaKey)
    else return
    e.preventDefault()
    tick().then(() => list?.querySelector('.on')?.scrollIntoView({ block: 'nearest' }))
  }
</script>

{#snippet marked(text: string, ranges: [number, number][])}{#each cutRanges(text, ranges) as part}{#if part.hit}<mark>{part.text}</mark>{:else}{part.text}{/if}{/each}{/snippet}

{#snippet option(i: number)}
  <button class="row" class:tall={finding} class:res={finding} class:on={i === index} role="option" aria-selected={i === index} onpointermove={() => (index = i)} onclick={(e) => runAt(i, e.ctrlKey || e.metaKey)}>
    {#if finding}
      {@const h = hits[i]}
      <span class="t">
        {#if h.entry.method}<Verb verb={h.entry.method} compact />{:else}<Icon name={h.entry.icon ?? FIND_ICON[h.entry.kind]} size="sm" />{/if}
        <span class="title nm">{@render marked(h.entry.title, h.title)}</span>
        {#if h.entry.where && (h.entry.kind === 'request' || h.entry.kind === 'flow')}<span class="crumb">{h.entry.where}</span>{/if}
        <span class="end">
          {#if h.entry.past}<span class="chip" class:bad={h.entry.past.bad} class:good={!h.entry.past.bad}>{h.entry.past.status}</span>{/if}
        </span>
      </span>
      <span class="snip"><span class="f">{#if h.why && !h.entry.past}{h.why.label}:{/if}</span>{' '}<span class="x">{#if h.why && !h.entry.past}{@render marked(h.why.text, h.why.ranges)}{:else}{previewOf(h)}{/if}</span></span>
    {:else}
      {@const c = shown[i]}
      <Icon name={c.icon} size="sm" /><span class="title">{c.title}</span>{#if c.status}<StatusIcon mark={c.status} size="xs" />{/if}{#if c.detail}<span class="detail">{c.detail}</span>{/if}{#if c.keys}<kbd>{c.keys}</kbd>{/if}
    {/if}
  </button>
{/snippet}

{#snippet commandRows()}
  {#each shown as c, i (c.id)}
    {@render option(i)}
  {:else}
    <p class="none">Nothing matches.</p>
  {/each}
{/snippet}

{#if app.paletteOpen}
  <Modal title={app.findMode ? 'Find anything' : 'Command palette'} bare placement="top" guard={false} frame={app.findMode} height={app.findMode ? 'min(640px, 84vh)' : undefined} width={app.findMode ? 'min(1040px, calc(100vw - 32px))' : 'min(520px, calc(100vw - 32px))'} maxHeight="none" onclose={close}>
    {#if app.findMode}
      <div class="qrow">
        <Icon name="search" size="lg" />
        <input bind:this={field} bind:value={query} type="search" autocomplete="off" spellcheck="false" aria-label="Find anything in the workspace" placeholder="Find a request, URL, body, flow step, variable, response, run… (> for commands)" onkeydown={keys} />
        <kbd>Esc</kbd>
      </div>
      {#if finding}
        <div class="kinds"><Tabs items={kindTabs} active={activeKind} onpick={(id) => ((kind = id), (index = 0))} label="Kinds of result" size="md" /></div>
        <div class="sbody">
          <div class="facets">
            {#each facets as f (f.title)}
              <h5>{f.title}</h5>
              {#each f.rows as r (r.term)}
                <Button variant="ghost" pressed={hasTerm(r.term)} title="Narrow to {r.term}" onclick={() => toggleTerm(r.term)}><span>{r.name}</span><span class="n">{r.n}</span></Button>
              {/each}
            {:else}
              <p class="none">Narrowing words appear with results.</p>
            {/each}
          </div>
          <div class="results list" role="listbox" aria-label="Results" bind:this={list}>
            {#each shownGroups as g, gi (g.kind)}
              <div role="group" aria-labelledby="find-head-{g.kind}">
                <p class="head grp" id="find-head-{g.kind}">{g.title}</p>
                {#each g.hits as h, hi (h.entry.id)}
                  {@render option(firstOf[gi] + hi)}
                {/each}
                {#if g.more}<p class="more">{g.more} more. Type more words to narrow them.</p>{/if}
              </div>
            {:else}
              {#if query.trim()}
                <p class="empty2">
                  {#if (reading && !entries.length) || reachingPast}Reading the workspace…
                  {:else}Nothing matches. Try fewer words, or part of a name, a URL, a step or a body.{/if}
                </p>
              {/if}
            {/each}
          </div>
          <div class="preview" aria-label="Preview">
            {#if current}
              {@const e = current.entry}
              <h3>{e.title}</h3>
              {#if e.where}<div class="crumbline">{e.where}</div>{/if}
              <div class="pm">
                {#if e.method}<Verb verb={e.method} />{/if}
                {#if e.past}<span class="chip" class:bad={e.past.bad} class:good={!e.past.bad}>{e.past.status}</span>{/if}
                {#if e.status}<span class="chip">{e.status}</span>{/if}
                {#each e.tags ?? [] as t (t)}<span class="chip">#{t}</span>{/each}
              </div>
              {#if e.detail}<p class="pdetail">{e.detail}</p>{/if}
              {#if e.fields?.length}
                <h5>{e.kind === 'flow' ? 'Steps' : e.kind === 'schedule' ? 'Schedule' : 'Request'}</h5>
                <div class="kv">{#each e.fields.slice(0, 8) as f, fi (fi)}<div>{f.label}</div><div>{f.text}</div>{/each}</div>
              {/if}
              {#if e.uses?.length}
                <h5>Reads</h5>
                <div class="reads">{#each e.uses.slice(0, 12) as u (u)}<span class="chip" class:data={u.startsWith('secret.')}>{u}</span>{/each}</div>
              {/if}
              {#if e.past}
                <h5>{e.kind === 'run' ? 'Run' : 'Saved answer'}</h5>
                <div class="kv"><div>when</div><div>{agoText(e.past.at, new Date())}</div>{#if current.why}<div>{current.why.label}</div><div>{current.why.text}</div>{/if}</div>
              {/if}
              <div class="pacts"><Button small variant="primary" onclick={() => runAt(index)}>Open <kbd>Enter</kbd></Button></div>
            {:else}
              <p class="none">Select a result to see what it is and what it reads.</p>
            {/if}
          </div>
        </div>
        <!-- After the results: they are what the box is opened for. Before: these, a paragraph and example buttons came first. -->
        <div class="tokens"><span>Narrow with:</span>{#each TERMS as t (t)}<Button small variant="ghost" aria-label="Narrow with {t}" onclick={() => addTerm(t)}>{t}</Button>{/each}</div>
        <div class="sfoot">
          <span><kbd>↑</kbd><kbd>↓</kbd> move</span><span><kbd>Enter</kbd> open</span><span><kbd>{mod}Enter</kbd> open behind</span>
          <span class="count-line">{query.trim() ? `${total} ${total === 1 ? 'result' : 'results'}` : ''}</span>
        </div>
        <p class="sr-only" role="status" aria-live="polite">{query.trim() ? `${hits.length} ${hits.length === 1 ? 'result' : 'results'}` : ''}</p>
      {:else}
        <div class="sbody"><div class="results list" role="listbox" aria-label="Commands" bind:this={list}>{@render commandRows()}</div></div>
      {/if}
    {:else}
      <SearchField
        bind:value={query}
        bind:el={field}
        placeholder="Type a command, request, flow or environment… (> for commands only; tag:x, status:y, type:grpc, in:collection or has:problems to filter)"
        label="Command or item"
        onkeydown={keys}
      />
      <div class="list" role="listbox" aria-label="Commands" bind:this={list}>{@render commandRows()}</div>
    {/if}
  </Modal>
{/if}

<style>
  .list { max-height: min(440px, 62vh); overflow: auto; display: flex; flex-direction: column; }
  .row { all: unset; box-sizing: border-box; display: flex; align-items: center; gap: var(--sp-2-5); height: var(--row-h-lg); padding: 0 var(--sp-2-5); border-radius: var(--r-sm); color: var(--text); font-size: var(--fs-md); cursor: pointer; }
  .row.on { background: var(--tint-sel); }
  .row :global(svg) { flex: none; color: var(--muted); }
  .title { flex: 1; min-width: 0; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; }
  .detail { flex: none; max-width: 40%; overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--muted); font-size: var(--fs-sm); }
  kbd { flex: none; font: var(--fs-sm) var(--mono); color: var(--muted); }
  .none { margin: var(--sp-2) var(--sp-2-5); color: var(--muted); font-size: var(--fs-sm); }
  mark { background: color-mix(in srgb, var(--warn) 38%, transparent); color: inherit; border-radius: var(--r-sm); padding: 0 1px; }
  .head { margin: var(--sp-1-5) var(--sp-2-5) var(--sp-0-5); color: var(--muted); font-size: var(--fs-xs); font-weight: var(--fw-strong); text-transform: uppercase; letter-spacing: var(--ls-caps); }
  .more { margin: var(--sp-0-5) var(--sp-2-5) var(--sp-1); color: var(--muted); font-size: var(--fs-sm); }

  /* Find anything: the field, the words that narrow, the kinds, then what narrows at the left, the hits, and a preview. */
  .qrow { display: flex; align-items: center; gap: var(--sp-2-5); padding: var(--sp-2-5) calc(var(--sp-3) + var(--sp-0-5)); border-bottom: 1px solid var(--line); }
  .qrow :global(svg) { color: var(--muted); flex: none; }
  .qrow input { flex: 1; min-width: 0; border: 0; background: none; color: var(--text); font: inherit; font-size: var(--fs-lg); padding: var(--sp-1) 0; outline: none; box-shadow: none; }
  .qrow input::-webkit-search-cancel-button { display: none; }
  .qrow kbd { padding: 0 var(--sp-1-5); border-radius: var(--r-sm); box-shadow: inset 0 0 0 1px var(--line); font-weight: var(--fw-strong); }
  .tokens { display: flex; align-items: center; gap: var(--sp-1-5); padding: var(--sp-1-5) calc(var(--sp-3) + var(--sp-0-5)); border-top: 1px solid var(--line); flex-wrap: wrap; font-size: var(--fs-sm); color: var(--muted); }
  .tokens :global(button.ghost) { min-height: 0; padding: 1px var(--sp-2); border-radius: var(--r-pill); background: var(--panel); box-shadow: inset 0 0 0 1px var(--line); font: var(--fs-sm) var(--mono); color: var(--text); }
  .tokens :global(button.ghost:hover:not(:disabled)) { background: var(--tint-accent); box-shadow: inset 0 0 0 1px var(--accent); }
  .kinds { padding: 0 var(--sp-2-5); }
  .sbody { flex: 1; min-height: 0; display: flex; }
  .sbody > .list { max-height: none; }
  .facets { width: 190px; flex: none; border-right: 1px solid var(--line); overflow: auto; padding: var(--sp-2) var(--sp-1-5); background: var(--chrome); }
  .facets h5, .preview h5 { margin: var(--sp-2-5) var(--sp-2) var(--sp-1); font-size: var(--fs-xs); color: var(--muted); text-transform: uppercase; letter-spacing: var(--ls-caps); font-weight: var(--fw-bold); }
  .facets :global(button.ghost) { display: flex; width: 100%; align-items: center; gap: var(--sp-1-5); min-height: 0; padding: var(--sp-1) var(--sp-2); text-align: left; font-weight: var(--fw-normal); color: var(--text); }
  .facets :global(button.ghost:hover:not(:disabled)) { background: var(--tint-hover); }
  .facets :global(button.ghost.pressed) { background: var(--tint-sel); box-shadow: none; }
  .facets :global(.n) { margin-left: auto; color: var(--muted); font-size: var(--fs-sm); }
  .results { flex: 1; min-width: 0; overflow: auto; padding: var(--sp-1) 0 var(--sp-2-5); }
  .grp { position: sticky; top: 0; margin: 0; padding: var(--sp-2) calc(var(--sp-3) + var(--sp-0-5)) var(--sp-1); background: var(--bg); font-weight: var(--fw-bold); letter-spacing: var(--ls-caps); }
  .res { display: block; width: 100%; height: auto; min-height: 0; border-left: 3px solid transparent; border-radius: 0; padding: var(--sp-1-5) calc(var(--sp-3) + var(--sp-0-5)) var(--sp-1-5) var(--sp-3); }
  .res:hover { background: var(--tint-hover); }
  .res.on { background: var(--tint-sel); border-left-color: var(--accent); }
  .res .t { display: flex; align-items: center; gap: var(--sp-2); min-width: 0; }
  .res .nm { flex: 0 1 auto; font-weight: var(--fw-strong); }
  .crumb { color: var(--muted); font-size: var(--fs-sm); white-space: nowrap; overflow: hidden; text-overflow: ellipsis; min-width: 0; }
  .end { margin-left: auto; display: flex; gap: var(--sp-1-5); align-items: center; }
  .chip { display: inline-flex; align-items: center; padding: 0 var(--sp-2); border-radius: var(--r-pill); font-size: var(--fs-sm); line-height: 18px; background: color-mix(in srgb, var(--muted) 18%, transparent); color: var(--text); white-space: nowrap; }
  .chip.good { background: var(--ok-t); color: var(--ok); }
  .chip.bad { background: var(--fail-t); color: var(--fail-text); }
  .chip.data { background: var(--data-t); color: var(--data); }
  .snip { display: grid; grid-template-columns: 70px 1fr; gap: var(--sp-2); margin-top: var(--sp-0-5); font: var(--fs-sm)/1.55 var(--mono); color: var(--muted); overflow: hidden; }
  .snip .f { text-align: right; }
  .snip .x { overflow: hidden; text-overflow: ellipsis; white-space: nowrap; color: var(--text); opacity: 0.85; }
  .empty2 { padding: calc(var(--sp-5) + var(--sp-0-5)) var(--sp-5); color: var(--muted); text-align: center; line-height: 1.7; margin: 0; }
  .preview { width: 320px; flex: none; border-left: 1px solid var(--line); overflow: auto; padding: var(--sp-3) calc(var(--sp-3) + var(--sp-0-5)); background: var(--panel); }
  .preview h3 { margin: 0 0 var(--sp-0-5); font-size: var(--fs-lg); }
  .crumbline { color: var(--muted); font-size: var(--fs-sm); }
  .pm { display: flex; flex-wrap: wrap; gap: var(--sp-1-5); margin: var(--sp-2) 0; }
  .pdetail { margin: 0 0 var(--sp-1); color: var(--muted); font-size: var(--fs-sm); }
  .preview h5 { margin-left: 0; margin-right: 0; }
  .kv { display: grid; grid-template-columns: 70px 1fr; gap: var(--sp-1) var(--sp-2); font-size: var(--fs-sm); }
  .kv div:nth-child(odd) { color: var(--muted); }
  .kv div:nth-child(even) { overflow-wrap: anywhere; font: var(--fs-sm) var(--mono); }
  .reads { display: flex; gap: var(--sp-1); flex-wrap: wrap; }
  .pacts { display: flex; gap: var(--sp-1-5); flex-wrap: wrap; margin-top: var(--sp-3); }
  .pacts kbd { margin-left: var(--sp-1); }
  .sfoot { display: flex; align-items: center; gap: calc(var(--sp-3) + var(--sp-0-5)); padding: var(--sp-1-5) calc(var(--sp-3) + var(--sp-0-5)); border-top: 1px solid var(--line); font-size: var(--fs-sm); color: var(--muted); background: var(--chrome); }
  .sfoot kbd { margin-right: var(--sp-0-5); padding: 0 var(--sp-1-5); border-radius: var(--r-sm); box-shadow: inset 0 0 0 1px var(--line); }
  .count-line { margin-left: auto; }
  @media (max-width: 900px) { .facets, .preview { display: none; } }
</style>
