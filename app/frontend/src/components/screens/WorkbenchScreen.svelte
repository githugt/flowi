<script lang="ts">
  // Ask a response a question. A response a request kept (its last answer, a saved one, a pinned example) becomes a table: its
  // list of records, one row each. The builder is the way in: choose a response, then filter, group, total, sort and join
  // from lists, and Go writes the SQL. Custom is for writing it: the responses on the left, SQL over up to four of them or a
  // JSONPath over one. Nothing is changed or sent: the responses are read from what is already saved.
  import { onMount } from 'svelte'
  import { WorkbenchService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import { MAX_SOURCES, canAsk, columnOptions, columnRef, dropTable, emptyQuestion, freeName, newCondition, newGroup, newShow, renameTable, rowCount, sqlParts, starter, syncJoins, tableNameFrom, toggle } from '$lib/collection/workbench'
  import { workbenchDraft, workbenchTurns } from '$lib/collection/workbenchdraft.svelte'
  import AnswerView from '../workbench/AnswerView.svelte'
  import Builder from '../workbench/Builder.svelte'
  import ResponsePicker from '../workbench/ResponsePicker.svelte'
  import RowsTable from '../workbench/RowsTable.svelte'
  import ToolPage from '../display/ToolPage.svelte'
  import Tile from '../display/Tile.svelte'
  import Button from '../ui/Button.svelte'
  import Popover from '../ui/Popover.svelte'
  import Segmented from '../ui/Segmented.svelte'
  import TextInput from '../ui/TextInput.svelte'
  import EmptyState from '../display/EmptyState.svelte'
  import Icon from '../display/Icon.svelte'
  import type { WorkbenchChoice, WorkbenchJoin, WorkbenchQuestion, WorkbenchTable, WorkbenchView } from '$lib/app/types'

  // The picks, choices and answers are the draft's, so they are still there after another tab.
  const draft = workbenchDraft
  let view = $state<WorkbenchView>({ choices: [] })
  let loaded = $state(false)
  // The picks and their tables are the same in both views: the first pick is what the builder starts from.
  let tables = $state<WorkbenchTable[]>([])
  let likely: WorkbenchJoin[] = []
  let problem = $state('')
  let busy = $state(false)
  let choosing = $state<{ x: number; y: number; join: boolean } | null>(null)
  let box = $state<HTMLTextAreaElement>()
  let pause: ReturnType<typeof setTimeout> | undefined

  const say = (e: unknown) => ui.toast(String((e as Error)?.message ?? e).replace(/^Error: /, ''), 'error')

  onMount(() => {
    void (async () => {
      try {
        view = await WorkbenchService.State()
      } catch (e) {
        say(e)
        loaded = true
        return
      }
      forgetGone()
      loaded = true
      if (draft.picked.length) await reload()
    })()
    return () => clearTimeout(pause)
  })

  // A response kept from last time may have been deleted, or its request now answers with something else.
  function forgetGone() {
    const there = new Set(view.choices.map((c) => c.id))
    const gone = draft.picked.filter((p) => !there.has(p.choice))
    if (!gone.length) return
    // Without the response it started from, the question means nothing.
    const first = gone.includes(draft.picked[0])
    draft.question = first ? emptyQuestion() : gone.reduce((q, p) => dropTable(q, p.name), draft.question)
    draft.picked = draft.picked.filter((p) => there.has(p.choice))
    draft.built = draft.answer = null
  }

  const choiceOf = (id: string) => view.choices.find((c) => c.id === id)
  const columns = $derived(columnOptions(tables))

  async function describe() {
    const asked = JSON.stringify(draft.picked)
    if (!draft.picked.length) {
      tables = []
      likely = []
      problem = ''
      return
    }
    const got = await WorkbenchService.Describe($state.snapshot(draft.picked))
    if (asked !== JSON.stringify(draft.picked)) return
    tables = got.tables
    likely = got.joins
    problem = got.error
    draft.question = { ...draft.question, joins: syncJoins(draft.question.joins, draft.picked.map((p) => p.name), likely) }
  }

  // The builder runs on every choice: it only reads what is saved. The last one asked for is the one shown.
  async function run() {
    clearTimeout(pause)
    if (!draft.picked.length) {
      draft.built = null
      return
    }
    const mine = ++workbenchTurns.build
    try {
      const got = await WorkbenchService.Build({ sources: $state.snapshot(draft.picked), question: $state.snapshot(draft.question) })
      if (mine === workbenchTurns.build) draft.built = got
    } catch (e) {
      say(e)
    }
  }
  function change(next: WorkbenchQuestion, typing = false) {
    // A step whose last part was taken out is gone, so its choices close with it.
    const parts = { join: 'joins', where: 'where', group: 'groupBy', show: 'show' } as const
    if (editing && editing !== 'sort' && draft.question[parts[editing]].length && !next[parts[editing]].length) editing = ''
    draft.question = next
    clearTimeout(pause)
    if (typing) pause = setTimeout(() => void run(), 250)
    else void run()
  }
  async function reload() {
    try {
      await describe()
    } catch (e) {
      say(e)
    }
    if (draft.screen === 'builder') await run()
  }

  // The builder's picker: the response to start from, or one more to join.
  function choose(c: WorkbenchChoice) {
    const join = choosing?.join
    choosing = null
    if (join) {
      draft.picked = [...draft.picked, { choice: c.id, name: freeName(c.tableName, draft.picked.map((p) => p.name)) }]
      editing = 'join'
    } else {
      editing = ''
      draft.picked = [{ choice: c.id, name: c.tableName }]
      draft.question = emptyQuestion()
      tables = []
      draft.built = null
    }
    void reload()
  }
  function unjoin(table: string) {
    draft.picked = draft.picked.filter((p) => p.name !== table)
    draft.question = dropTable(draft.question, table)
    void reload()
  }
  // Custom: picking and unpicking in the list on the left.
  async function pick(c: WorkbenchChoice) {
    const first = draft.picked.length === 0
    const gone = draft.picked.find((p) => p.choice === c.id)
    draft.picked = toggle(draft.picked, c)
    if (gone) draft.question = dropTable(draft.question, gone.name)
    // The first pick fills in a statement and runs it, unless one has been written.
    const fill = first && draft.picked.length > 0 && !draft.statement.trim()
    if (fill) draft.statement = draft.given = starter(draft.mode, draft.picked[0].name)
    await reload()
    if (fill) await ask()
  }
  // A new name is taken once it is typed, not at each key: on the way it can be another table's name.
  let renaming: { i: number; typed: string } | null = null
  function rename() {
    const asked = renaming
    renaming = null
    const pick = asked && draft.picked[asked.i]
    if (!asked || !pick) return
    const was = pick.name
    const name = tableNameFrom(asked.typed, draft.picked.filter((p) => p !== pick).map((p) => p.name))
    if (!name || name === was) return
    // A statement nobody has edited follows the name.
    if (draft.statement === draft.given && draft.statement === starter(draft.mode, was)) draft.statement = draft.given = starter(draft.mode, name)
    draft.question = renameTable(draft.question, was, name)
    pick.name = name
    void reload()
  }
  function insert(column: string) {
    const from = box?.selectionStart ?? draft.statement.length
    const to = box?.selectionEnd ?? from
    draft.statement = draft.statement.slice(0, from) + column + draft.statement.slice(to)
    queueMicrotask(() => {
      box?.focus()
      box?.setSelectionRange(from + column.length, from + column.length)
    })
  }
  function setMode(next: string) {
    const was = draft.mode
    draft.mode = next === 'path' ? 'path' : 'sql'
    // A statement still as it was given follows the mode; a written one stays.
    if (!draft.statement.trim() || draft.statement === draft.given || draft.statement === starter(was, draft.picked[0]?.name ?? '')) draft.statement = draft.given = draft.picked.length ? starter(draft.mode, draft.picked[0].name) : ''
  }

  const ready = $derived(canAsk(draft.picked, draft.statement) && !busy)

  async function ask() {
    if (!canAsk(draft.picked, draft.statement)) return
    busy = true
    const mine = ++workbenchTurns.ask
    try {
      const got = await WorkbenchService.Ask({ sources: $state.snapshot(draft.picked), mode: draft.mode, statement: draft.statement })
      if (mine === workbenchTurns.ask) draft.answer = got
    } catch (e) {
      say(e)
    } finally {
      busy = false
    }
  }

  // Custom starts from what the builder wrote, unless something else has been typed there.
  async function toCustom(edit: boolean) {
    draft.screen = 'custom'
    const sql = draft.built?.statement ?? ''
    if (sql && (edit || !draft.statement.trim() || draft.statement === draft.given)) {
      draft.mode = 'sql'
      draft.statement = draft.given = sql
      await ask()
    }
  }
  // Back to the blocks, a statement that was changed is read into them when they can say it.
  async function toBuilder() {
    const typed = draft.mode === 'sql' && draft.statement.trim() && draft.statement !== draft.given && draft.picked.length > 0
    if (!typed) draft.unread = false
    else {
      try {
        const read = await WorkbenchService.Read({ sources: $state.snapshot(draft.picked), mode: draft.mode, statement: draft.statement })
        draft.unread = !read.readable
        if (read.readable) {
          const names = [read.from, ...read.question.joins.map((j) => j.table)]
          draft.picked = names.flatMap((n) => draft.picked.filter((p) => p.name === n))
          draft.question = read.question
          draft.given = draft.statement
          draft.builtShown = ''
          editing = ''
        }
      } catch (e) {
        say(e)
      }
    }
    draft.screen = 'builder'
    await reload()
  }
  function switchTo(next: string) {
    if (next === draft.screen) return
    if (next === 'custom') void toCustom(false)
    else void toBuilder()
  }
  // "Edit as SQL" writes the blocks' statement into the box, over whatever was typed there.
  function editAsSQL() {
    if (!draft.unread) return void toCustom(true)
    ui.confirm('Replace your SQL?', 'The box holds SQL of your own that these blocks cannot show. Editing the blocks’ SQL replaces it.', () => {
      draft.unread = false
      void toCustom(true)
    }, 'Replace')
  }
  // The part of the statement at fault: replaced by the suggested words, or selected.
  function fix() {
    const p = draft.answer?.problem
    if (!p) return
    draft.statement = draft.statement.slice(0, p.start) + p.fix + draft.statement.slice(p.end)
    void ask()
  }
  function show() {
    const p = draft.answer?.problem
    if (!p) return
    box?.focus()
    box?.setSelectionRange(p.start, p.end)
  }
  // The builder's question drawn as blocks, one for each step, and the step that is open to be changed.
  type Part = 'join' | 'where' | 'group' | 'show' | 'sort'
  let editing = $state<Part | ''>('')
  const BLOCKS: Record<string, { icon: string; tone: string }> = {
    from: { icon: 'database', tone: 'var(--c-blue)' },
    join: { icon: 'binding', tone: 'var(--c-teal)' },
    where: { icon: 'filter', tone: 'var(--c-amber)' },
    group: { icon: 'layers', tone: 'var(--c-purple)' },
    show: { icon: 'chart', tone: 'var(--c-green)' },
    sort: { icon: 'down', tone: 'var(--c-pink)' },
  }
  const TITLES: Record<Part, string> = { join: 'Join', where: 'Where', group: 'Group by', show: 'Show', sort: 'Sort by' }
  const at = (el: EventTarget | null) => {
    const r = (el as HTMLElement).getBoundingClientRect()
    return { x: r.left, y: r.bottom }
  }
  function openBlock(kind: string, e: MouseEvent) {
    if (kind === 'from') choosing = { ...at(e.currentTarget), join: false }
    else editing = editing === kind ? '' : (kind as Part)
  }
  function startOver() {
    draft.picked = []
    draft.question = emptyQuestion()
    draft.built = null
    tables = []
    editing = ''
    choosing = null
  }
  // Takes the step drawn at i out of the question.
  function removeStep(kind: string, i: number) {
    if (kind === 'from') return startOver()
    if (editing === kind) editing = ''
    const q = draft.question
    if (kind === 'join') {
      const nth = (draft.built?.steps ?? []).slice(0, i).filter((s) => s.kind === 'join').length
      const join = q.joins[nth]
      if (join) unjoin(join.table)
    } else if (kind === 'where') change({ ...q, where: [] })
    // The order may be by a column that goes with them.
    else if (kind === 'group') change({ ...q, groupBy: [], sortBy: '' })
    else if (kind === 'show') change({ ...q, show: [], sortBy: '' })
    else change({ ...q, sortBy: '', descending: false })
  }
  // What the question does not do yet, offered by "+ step" (and in the open while it does nothing); what it does is
  // changed from its own block.
  function stepChoices(where: { x: number; y: number }) {
    const has = new Set((draft.built?.steps ?? []).map((s) => s.kind))
    const step = (part: Part, label: string, next?: () => WorkbenchQuestion) => ({
      part,
      label,
      run: () => {
        if (next) change(next())
        editing = part
      },
    })
    return [
      ...(draft.picked.length < MAX_SOURCES ? [{ part: 'join' as Part, label: 'Join…', run: () => void (choosing = { ...where, join: true }) }] : []),
      ...(has.has('where') ? [] : [step('where', TITLES.where, () => newCondition(draft.question, columns))]),
      ...(has.has('group') ? [] : [step('group', TITLES.group, () => newGroup(draft.question, columns))]),
      ...(has.has('show') ? [] : [step('show', TITLES.show, () => newShow(draft.question, columns))]),
      ...(has.has('sort') ? [] : [step('sort', TITLES.sort)]),
    ]
  }
  function addStep(e: MouseEvent) {
    const where = at(e.currentTarget)
    ui.openMenu(where.x, where.y, stepChoices(where).map(({ label, run }) => ({ label, run })))
  }
  const first = $derived(draft.picked.length ? choiceOf(draft.picked[0]!.choice) : undefined)
  const unasked = $derived(draft.built?.steps?.length === 1 && !editing && tables.length > 0)
  // A heading of the kept rows offers what can be done with its column.
  function onhead(name: string, numeric: boolean, where: { x: number; y: number }) {
    const column = columnRef(name, draft.picked[0]?.name ?? '', columns)
    if (!column) return
    const then = (part: Part, next: WorkbenchQuestion) => {
      change(next)
      editing = part
    }
    ui.openMenu(where.x, where.y, [
      { label: 'Where…', run: () => then('where', newCondition(draft.question, columns, column.value)) },
      { label: 'Group by this', run: () => then('group', newGroup(draft.question, columns, column.value)) },
      ...(numeric ? [{ label: 'Total of this', run: () => then('show', { ...draft.question, show: [...draft.question.show, { func: 'sum', column: column.value }] }) }] : []),
    ])
  }
  const summary = $derived(draft.screen === 'builder' && first ? `${first.collection} · ${first.summary}` : '')

  function onkey(e: KeyboardEvent) {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault()
      void ask()
    }
  }
</script>

<ToolPage title="Workbench" sub={summary || 'Ask a saved response a question: filter, total, group and join its rows. Nothing is sent again.'} tone="var(--c-green)">
  {#snippet actions()}
    <Segmented label="How to ask" items={[{ id: 'builder', label: 'Builder' }, { id: 'custom', label: 'Custom SQL' }]} value={draft.screen} onpick={switchTo} />
  {/snippet}

  {#if !loaded}
    <!-- Kept choices are drawn once the responses they name are known to be there. -->
  {:else if !view.choices.length}
    <EmptyState icon="table" title="No saved responses yet" hint="Send a request whose answer is JSON: it is kept, and shows up here." />
  {:else if draft.screen === 'builder'}
    {#if !draft.picked.length}
      <div class="card start">
        <h3>Start from a response</h3>
        <small>Its list of records becomes a table. For example: which orders are over 100, or what each customer spent.</small>
        <div class="startlist"><ResponsePicker choices={view.choices} bind:from={draft.from} onpick={choose} /></div>
      </div>
    {:else}
      <div class="flowline" role="group" aria-label="The steps of the question">
        {#each draft.built?.steps ?? [] as s, i (i)}
          {#if i}<i class="arrow" aria-hidden="true"></i>{/if}
          <span class="held">
          <button type="button" class="block" class:sel={editing === s.kind} style:--c={BLOCKS[s.kind]?.tone} aria-expanded={s.kind === 'from' ? undefined : editing === s.kind} onclick={(e) => openBlock(s.kind, e)}>
            <Tile icon={BLOCKS[s.kind]?.icon ?? 'table'} tone={BLOCKS[s.kind]?.tone ?? 'var(--accent)'} size={30} />
            <span><small>{s.kind === 'from' && first ? `${s.label} · ${first.collection}` : s.label}</small><b>{s.text}</b></span>
            {#if s.count}<em>{s.count}</em>{/if}
            {#if s.kind === 'from'}<Icon name="chevd" size="xs" />{/if}
          </button>
          <button type="button" class="out" aria-label={s.kind === 'from' ? 'Start over' : `Remove ${s.label}`} title={s.kind === 'from' ? 'Start over' : `Remove ${s.label}`} onclick={() => removeStep(s.kind, i)}><Icon name="close" size="xs" /></button>
          </span>
        {/each}
        {#if tables.length}
          <i class="arrow" aria-hidden="true"></i>
          <button type="button" class="block add" onclick={addStep}><Icon name="plus" /> step</button>
        {/if}
      </div>
      {#if problem}<p class="banner bad" role="alert">{problem}</p>{/if}
      {#if draft.unread}
        <div class="banner warn unread" role="status">
          <span>Your SQL does something these blocks cannot show, or has a mistake, so they are not your SQL. It is kept as you wrote it.</span>
          <Button small onclick={() => void toCustom(false)}>Back to my SQL</Button>
        </div>
      {/if}
      {#if unasked && first}
        {#if first.rows > 1}
          <div class="row wrap asks" role="group" aria-label="What to ask">
            <small>What do you want to know?</small>
            {#each stepChoices({ x: 0, y: 0 }) as c (c.part)}
              <button type="button" class="ask" style:--c={BLOCKS[c.part]!.tone} onclick={(e) => stepChoices(at(e.currentTarget)).find((s) => s.part === c.part)?.run()}><Icon name={BLOCKS[c.part]!.icon} size="sm" />{c.label.replace('…', '')}</button>
            {/each}
          </div>
        {:else}
          <p class="banner info">This answer is one record, so there is nothing to filter or total. Press the first block to pick a response that is a list.</p>
        {/if}
      {/if}
      {#if editing && tables.length}
        <div class="card" role="group" aria-label={`${TITLES[editing]} step`}>
          <Builder only={editing} question={draft.question} {tables} {columns} sortable={draft.built && !draft.built.error ? draft.built.columns : []} onchange={change} onunjoin={unjoin} />
          <div class="row between">
            <Button variant="danger" small onclick={() => removeStep(editing, (draft.built?.steps ?? []).findIndex((s) => s.kind === editing))}>Remove {TITLES[editing]}</Button>
            <Button variant="ghost" onclick={() => (editing = '')}>Done</Button>
          </div>
        </div>
      {/if}
      {#if draft.built}
        {#if draft.built.kept && !draft.built.error}
          <div class="split s2">
            <div class="card flush" role="group" aria-label="The rows kept">
              <RowsTable columns={draft.built.kept.columns} rows={draft.built.kept.rows} {onhead} />
              {#if String(draft.built.kept.rows.length) !== draft.built.kept.total}<small class="more">The first {draft.built.kept.rows.length} of {draft.built.kept.total} rows.</small>{/if}
            </div>
            <div class="card" role="group" aria-label="Result">
              <AnswerView answer={draft.built} heading="Result" bind:shown={draft.builtShown} />
            </div>
          </div>
        {:else}
          <div class="card" role="group" aria-label="Result">
            <AnswerView answer={draft.built} bind:shown={draft.builtShown} />
          </div>
        {/if}
      {/if}
      {#if draft.built?.statement}
        <div class="sql mono query">
          <code aria-label="The SQL of these choices">{#each sqlParts(draft.built.statement) as p}{#if p.keyword}<span>{p.text}</span>{:else}{p.text}{/if}{/each}</code>
          <Button variant="link" onclick={editAsSQL}>Edit as SQL</Button>
        </div>
      {/if}
    {/if}
  {:else}
    <div class="split s13">
      <aside class="card" aria-label="Responses to ask about">
        <ResponsePicker bind:from={draft.from} choices={view.choices} picked={draft.picked.map((p) => p.choice)} full={draft.picked.length >= MAX_SOURCES} onpick={(c) => void pick(c)} />
      </aside>
      <div class="card work" onkeydown={onkey} role="presentation">
        {#if !draft.picked.length}<small>Pick up to {MAX_SOURCES} responses on the left. Each becomes a table.</small>{/if}
        {#if problem}<p class="banner bad" role="alert">{problem}</p>{/if}
        {#each draft.picked as p, i (p.choice)}
          {@const table = tables[i]}
          <div class="row wrap" role="group" aria-label={`Table ${p.name}`}>
            <TextInput mono label={`Table name for ${choiceOf(p.choice)?.request ?? p.name}`} style="width: 14em" value={p.name} ontext={(typed) => (renaming = { i, typed })} onblur={rename} onenter={rename} />
            {#if table}
              <small>{rowCount(table.rows)}{table.note ? ` (${table.note})` : ''}</small>
              {#each table.columns as column (column)}
                <Button small title="Put into the statement" onmousedown={(e) => e.preventDefault()} onclick={() => insert(column)}><code>{column}</code></Button>
              {/each}
            {/if}
          </div>
        {/each}
        <textarea bind:this={box} bind:value={draft.statement} rows="6" spellcheck="false" aria-label="Statement" placeholder={draft.mode === 'sql' ? 'SELECT * FROM … JOIN …' : '$.data[*].id'}></textarea>
        <div class="row">
          <Segmented label="How to read the statement" items={[{ id: 'sql', label: 'SQL' }, { id: 'path', label: 'JSONPath' }]} value={draft.mode} onpick={setMode} />
          {#if draft.mode === 'path' && draft.picked.length > 1}<small>A JSONPath reads the first table.</small>{/if}
          <span class="grow"></span>
          <small>Ctrl+Enter</small>
          <Button variant="primary" disabled={!ready} aria-busy={busy} onclick={() => void ask()}>{busy ? 'Running…' : 'Run'}</Button>
        </div>
        {#if draft.answer}<AnswerView answer={draft.answer} bind:shown={draft.answerShown} onfix={fix} onshow={show} />{/if}
      </div>
    </div>
  {/if}
</ToolPage>

{#if choosing}
  <Popover x={choosing.x} y={choosing.y} width={460} height={420} label={choosing.join ? 'Join another response' : 'Start from a response'} onclose={() => (choosing = null)}>
    <div class="pop">
      <ResponsePicker bind:from={draft.from} choices={choosing.join ? view.choices.filter((c) => !draft.picked.some((p) => p.choice === c.id)) : view.choices} onpick={choose} />
    </div>
  </Popover>
{/if}

<style>
  .start { max-width: 56em; }
  .startlist { display: flex; flex-direction: column; max-height: 50vh; }
  .held { position: relative; display: inline-flex; }
  .out { position: absolute; top: -7px; right: -7px; width: 20px; height: 20px; display: inline-flex; align-items: center; justify-content: center; padding: 0; border-radius: var(--r-pill); border: 1px solid var(--line); background: var(--panel); color: var(--muted); cursor: pointer; }
  .out:hover { background: var(--fail); border-color: var(--fail); color: var(--on-accent); }
  .unread { display: flex; gap: var(--sp-3); align-items: center; justify-content: space-between; }
  .asks small { margin-right: var(--sp-1); }
  .ask { display: inline-flex; gap: var(--sp-1-5); align-items: center; padding: var(--sp-1-5) var(--sp-2-5); border-radius: var(--r-md); border: 1px solid color-mix(in srgb, var(--c) 45%, transparent); background: color-mix(in srgb, var(--c) 14%, transparent); color: var(--text); font: inherit; font-size: var(--fs-sm); cursor: pointer; }
  .ask:hover { background: color-mix(in srgb, var(--c) 26%, transparent); }
  .ask :global(svg.ic) { color: var(--c); }
  .more { padding: var(--sp-2) var(--sp-3); }
  .query { display: flex; align-items: center; gap: var(--sp-3); }
  .query code { flex: 1; overflow-wrap: anywhere; font: var(--fs-sm) var(--mono); }
  aside { max-height: 70vh; min-height: 0; }
  .work { min-width: 0; }
  textarea { flex: none; min-height: 7em; resize: vertical; background: var(--bg); color: var(--text); border: 1px solid var(--line); border-radius: var(--r-md); padding: var(--sp-2); font: var(--fs-sm)/1.45 var(--mono); -webkit-user-select: text; user-select: text; }
  textarea:focus { border-color: var(--accent); }
  .pop { display: flex; flex-direction: column; height: min(420px, 60vh); }
</style>
