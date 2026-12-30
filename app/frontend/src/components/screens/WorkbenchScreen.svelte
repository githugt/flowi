<script lang="ts">
  // Ask a response a question. A response a request kept (its last answer, a saved one, a pinned example) becomes a table: its
  // list of records, one row each. The builder is the way in: choose a response, then filter, group, total, sort and join
  // from lists, and Go writes the SQL. Custom is for writing it: the responses on the left, SQL over up to four of them or a
  // JSONPath over one. Nothing is changed or sent: the responses are read from what is already saved.
  import { onMount } from 'svelte'
  import { WorkbenchService } from '../../../bindings/github.com/githugt/flowi/app/internal/bridge'
  import { ui } from '$lib/app/ui.svelte'
  import { MAX_SOURCES, canAsk, columnOptions, dropTable, emptyQuestion, freeName, renameTable, rowCount, starter, syncJoins, tableNameFrom, toggle } from '$lib/collection/workbench'
  import { workbenchDraft, workbenchTurns } from '$lib/collection/workbenchdraft.svelte'
  import AnswerView from '../workbench/AnswerView.svelte'
  import Builder from '../workbench/Builder.svelte'
  import ResponsePicker from '../workbench/ResponsePicker.svelte'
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
    if (join) draft.picked = [...draft.picked, { choice: c.id, name: freeName(c.tableName, draft.picked.map((p) => p.name)) }]
    else {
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
  const open = (e: MouseEvent & { currentTarget: EventTarget & HTMLButtonElement }, join: boolean) => {
    const r = e.currentTarget.getBoundingClientRect()
    choosing = { x: r.left, y: r.bottom, join }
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
  function switchTo(next: string) {
    if (next === 'custom') void toCustom(false)
    else {
      draft.screen = 'builder'
      void reload()
    }
  }
  function onkey(e: KeyboardEvent) {
    if (e.key === 'Enter' && (e.ctrlKey || e.metaKey)) {
      e.preventDefault()
      void ask()
    }
  }
</script>

<div class="page wb">
  <header>
    <div>
      <h1>Workbench</h1>
      <p class="muted">Ask a saved response a question: filter, total, group and join its rows. Nothing is sent again.</p>
    </div>
    <Segmented label="How to ask" items={[{ id: 'builder', label: 'Builder' }, { id: 'custom', label: 'Custom' }]} value={draft.screen} onpick={switchTo} />
  </header>

  {#if !loaded}
    <!-- Kept choices are drawn once the responses they name are known to be there. -->
  {:else if !view.choices.length}
    <EmptyState icon="table" title="No saved responses yet" hint="Send a request whose answer is JSON: it is kept, and shows up here." />
  {:else if draft.screen === 'builder'}
    <div class="builder">
      {#if !draft.picked.length}
        <div class="start">
          <h2>Start from a response</h2>
          <p class="muted">Its list of records becomes a table. For example: which orders are over 100, or what each customer spent.</p>
          <div class="startlist"><ResponsePicker choices={view.choices} onpick={choose} /></div>
        </div>
      {:else}
        {@const from = choiceOf(draft.picked[0].choice)}
        <div class="column">
          <div class="from">
            <span class="key">From</span>
            <Button aria-haspopup="dialog" aria-expanded={!!choosing && !choosing.join} onclick={(e) => open(e, false)}>{from?.request || from?.path || draft.picked[0].name}{from ? ` · ${rowCount(from.rows)}` : ''} <Icon name="chevd" size="xs" /></Button>
            <Button variant="link" aria-haspopup="dialog" disabled={draft.picked.length >= MAX_SOURCES} onclick={(e) => open(e, true)}>+ join another</Button>
          </div>
          {#if problem}<p class="bad" role="alert">{problem}</p>{/if}
          {#if tables.length}
            <Builder question={draft.question} {tables} {columns} sortable={draft.built && !draft.built.error ? draft.built.columns : []} onchange={change} onunjoin={unjoin} />
          {/if}
          {#if draft.built?.statement}
            <div class="sql">
              <pre aria-label="The SQL of these choices">{draft.built.statement}</pre>
              <Button small onclick={() => void toCustom(true)}>Edit as SQL</Button>
            </div>
          {/if}
          {#if draft.built}<AnswerView answer={draft.built} bind:shown={draft.builtShown} />{/if}
        </div>
      {/if}
    </div>
  {:else}
    <div class="custom">
      <aside aria-label="Responses to ask about">
        <ResponsePicker choices={view.choices} picked={draft.picked.map((p) => p.choice)} full={draft.picked.length >= MAX_SOURCES} onpick={(c) => void pick(c)} />
      </aside>
      <div class="work" onkeydown={onkey} role="presentation">
        {#if !draft.picked.length}<p class="muted">Pick up to {MAX_SOURCES} responses on the left. Each becomes a table.</p>{/if}
        {#if problem}<p class="bad" role="alert">{problem}</p>{/if}
        {#each draft.picked as p, i (p.choice)}
          {@const table = tables[i]}
          <div class="table" role="group" aria-label={`Table ${p.name}`}>
            <TextInput mono label={`Table name for ${choiceOf(p.choice)?.request ?? p.name}`} style="width: 14em" value={p.name} ontext={(typed) => (renaming = { i, typed })} onblur={rename} onenter={rename} />
            {#if table}
              <span class="muted">{rowCount(table.rows)}{table.note ? ` (${table.note})` : ''}</span>
              {#each table.columns as column (column)}
                <Button small title="Put into the statement" onmousedown={(e) => e.preventDefault()} onclick={() => insert(column)}><code>{column}</code></Button>
              {/each}
            {/if}
          </div>
        {/each}
        <textarea bind:this={box} bind:value={draft.statement} rows="6" spellcheck="false" aria-label="Statement" placeholder={draft.mode === 'sql' ? 'SELECT * FROM … JOIN …' : '$.data[*].id'}></textarea>
        <div class="tools">
          <Segmented label="How to read the statement" items={[{ id: 'sql', label: 'SQL' }, { id: 'path', label: 'JSONPath' }]} value={draft.mode} onpick={setMode} />
          {#if draft.mode === 'path' && draft.picked.length > 1}<span class="muted">A JSONPath reads the first table.</span>{/if}
          <span class="shell-spacer"></span>
          <span class="muted">Ctrl+Enter</span>
          <Button variant="primary" disabled={!ready} aria-busy={busy} onclick={() => void ask()}>{busy ? 'Running…' : 'Run'}</Button>
        </div>
        {#if draft.answer}<AnswerView answer={draft.answer} bind:shown={draft.answerShown} />{/if}
      </div>
    </div>
  {/if}
</div>

{#if choosing}
  <Popover x={choosing.x} y={choosing.y} width={360} height={420} label={choosing.join ? 'Join another response' : 'Start from a response'} onclose={() => (choosing = null)}>
    <div class="pop">
      <ResponsePicker choices={choosing.join ? view.choices.filter((c) => !draft.picked.some((p) => p.choice === c.id)) : view.choices} onpick={choose} />
    </div>
  </Popover>
{/if}

<style>
  .wb { position: absolute; inset: 0; display: flex; flex-direction: column; min-height: 0; }
  header { display: flex; align-items: center; justify-content: space-between; gap: var(--sp-3); padding: var(--sp-3) var(--sp-5); border-bottom: 1px solid var(--line); }
  h1 { margin: 0; font-size: var(--fs-lg); }
  h2 { margin: 0; font-size: var(--fs-md); }
  .muted { color: var(--muted); font-size: var(--fs-sm); margin: 0; }
  .bad { color: var(--fail-text); font-size: var(--fs-sm); margin: 0; overflow-wrap: anywhere; }
  .builder { flex: 1; min-height: 0; overflow: auto; padding: var(--sp-4) var(--sp-5); }
  .start { display: flex; flex-direction: column; gap: var(--sp-2); max-width: 34em; }
  .startlist { display: flex; flex-direction: column; max-height: 60vh; border: 1px solid var(--line); border-radius: var(--r-lg); padding: var(--sp-2); background: var(--panel); }
  .column { display: flex; flex-direction: column; gap: var(--sp-3); max-width: 70em; }
  .from { display: grid; grid-template-columns: 6em auto auto; justify-content: start; align-items: center; gap: var(--sp-2); }
  .key { color: var(--muted); font-size: var(--fs-sm); }
  .sql { display: flex; align-items: flex-start; gap: var(--sp-2); border-top: 1px solid var(--line); padding-top: var(--sp-2); }
  pre { flex: 1; margin: 0; white-space: pre-wrap; overflow-wrap: anywhere; font: var(--fs-sm) var(--mono); color: var(--muted); }
  .custom { flex: 1; min-height: 0; display: grid; grid-template-columns: minmax(14em, 21em) minmax(0, 1fr); }
  aside { display: flex; flex-direction: column; min-height: 0; padding: var(--sp-2); border-right: 1px solid var(--line); }
  .work { min-height: 0; overflow: auto; padding: var(--sp-3) var(--sp-4); display: flex; flex-direction: column; gap: var(--sp-2); }
  .table { display: flex; flex-wrap: wrap; align-items: center; gap: var(--sp-1-5); }
  code { font: var(--fs-sm) var(--mono); }
  textarea { flex: none; min-height: 7em; resize: vertical; background: var(--bg); color: var(--text); border: 1px solid var(--line); border-radius: var(--r-md); padding: var(--sp-2); font: var(--fs-sm)/1.45 var(--mono); -webkit-user-select: text; user-select: text; }
  textarea:focus { border-color: var(--accent); }
  .tools { display: flex; align-items: center; gap: var(--sp-2-5); }
  .pop { display: flex; flex-direction: column; height: min(420px, 60vh); }
</style>
