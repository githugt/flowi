// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import type { WorkbenchAnswer, WorkbenchBuild, WorkbenchTables, WorkbenchView } from '$lib/app/types'
import { forgetWorkbench, workbenchDraft } from '$lib/collection/workbenchdraft.svelte'
import WorkbenchScreen from './WorkbenchScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const choice = (id: string, request: string, tableName: string) => ({ id, collection: 'Shop', collectionId: 'C1', verb: 'GET', folder: 'x', kept: 'Last answer', status: 200, ago: '2 h ago', request, path: 'x/list', what: 'last · 200', summary: `${request} · 200`, tableName, rows: 2, recent: true })
const view = (choices = [choice('a', 'List orders', 'orders'), choice('b', 'List users', 'users')]): WorkbenchView => ({ choices })
const answer = (over: Partial<WorkbenchAnswer> = {}): WorkbenchAnswer => ({
  problem: null,
  columns: ['name', 'total'], rows: [['Ada', '5.5'], ['Grace', 'null']], truncated: false, millis: 4, tables: [], chart: null, statement: 'SELECT *\nFROM orders', error: '', steps: [], kept: null, ...over,
})
const tables: Record<string, WorkbenchTables['tables'][number]> = {
  a: { name: 'orders', columns: ['user_id', 'total'], kinds: ['number', 'number'], rows: 2, note: 'from data' },
  b: { name: 'users', columns: ['id', 'name'], kinds: ['number', 'text'], rows: 2, note: '' },
}
const builds = () => fake.callsTo('WorkbenchService.Build').map((c) => c[0] as WorkbenchBuild)
const lastBuild = () => builds()[builds().length - 1]
const row = (name: RegExp) => screen.getByRole('button', { name })

// The steps Go would say for a question: the parts it has, after the response it starts from.
const steps = (asked: unknown) => {
  const q = (asked as WorkbenchBuild).question
  const step = (kind: string, label: string, text: string, count = '') => ({ kind, label, text, count })
  return [
    step('from', 'From', 'List orders', '4 rows'),
    ...q.joins.map((j) => step('join', 'Join', j.table)),
    ...(q.where.length ? [step('where', 'Where', 'total > 10', '3 rows')] : []),
    ...(q.groupBy.length ? [step('group', 'Group by', 'user_id', '2 rows')] : []),
    ...(q.show.length ? [step('show', 'Show', 'total of total', '450')] : []),
    ...(q.sortBy ? [step('sort', 'Sort by', q.sortBy)] : []),
  ]
}
const built = (asked: unknown, over: Partial<WorkbenchAnswer> = {}) => answer({ steps: steps(asked), ...over })
// A step is added from the menu "+ step" opens, and changed from its block.
const addStep = async (label: string) => {
  await fireEvent.click(await screen.findByRole('button', { name: 'step' }))
  ui.menu!.items.find((i) => i.label === label)!.run!()
  ui.closeMenu()
}

beforeEach(() => {
  fake.reset()
  ui.menu = null
  forgetWorkbench()
  fake.answer('WorkbenchService.State', () => view())
  fake.answer('WorkbenchService.Describe', (sources: unknown) => {
    const picked = sources as { choice: string }[]
    return { tables: picked.map((p) => tables[p.choice]), joins: picked.length > 1 ? [{ table: 'users', left: 'orders.user_id', right: 'id' }] : [], error: '' }
  })
  fake.answer('WorkbenchService.Build', (asked: unknown) => built(asked))
  fake.answer('WorkbenchService.Ask', () => answer({ statement: '' }))
})
afterEach(cleanup)

const start = async () => {
  render(WorkbenchScreen)
  await fireEvent.click(await screen.findByRole('button', { name: /List orders/ }))
  await screen.findByRole('button', { name: 'step' })
}

describe('the Workbench builder', () => {
  it('starts from one response and shows its rows and the SQL without anything being typed', async () => {
    // Before: a list of checkboxes filled the screen, and nothing showed until a statement had been written and run.
    await start()

    expect(await screen.findByText('2 rows · 4 ms')).toBeTruthy()
    expect(screen.getByLabelText('The SQL of these choices').textContent).toBe('SELECT *\nFROM orders')
    expect(lastBuild()).toEqual({ sources: [{ choice: 'a', name: 'orders' }], question: { joins: [], where: [], groupBy: [], show: [], sortBy: '', descending: false } })
  })

  // Before: the choices were a form of dropdowns, with nothing to say how many rows each left.
  it('draws each step as a block with what is left after it, and the kept rows beside the result', async () => {
    fake.answer('WorkbenchService.Build', (asked: unknown) => built(asked, { kept: { columns: ['user_id', 'status'], rows: [['1', 'paid']], total: '3' } }))
    await start()
    await addStep('Where')

    expect(await screen.findByRole('button', { name: /Where total > 10 3 rows/ })).toBeTruthy()
    const kept = screen.getByRole('group', { name: 'The rows kept' })
    expect(within(kept).getByText('paid')).toBeTruthy()
    expect(within(kept).getByText('The first 1 of 3 rows.')).toBeTruthy()
    await fireEvent.click(within(kept).getByRole('button', { name: /user_id/ }))
    ui.menu!.items.find((i) => i.label === 'Group by this')!.run!()
    await waitFor(() => expect(lastBuild().question.groupBy).toEqual(['orders.user_id']))
  })

  it('runs again on each choice: a condition, a group and a sort', async () => {
    await start()

    await addStep('Where')
    const where = await screen.findByRole('group', { name: 'Where step' })
    await fireEvent.change(within(where).getByRole('combobox', { name: 'Column to test' }), { target: { value: 'orders.total' } })
    await fireEvent.change(within(where).getByRole('combobox', { name: 'Test' }), { target: { value: 'gt' } })
    await fireEvent.input(within(where).getByRole('textbox', { name: 'Value' }), { target: { value: '10' } })
    await waitFor(() => expect(lastBuild().question.where).toEqual([{ column: 'orders.total', op: 'gt', value: '10' }]))

    await addStep('Group by')
    await addStep('Show')
    await waitFor(() => expect(lastBuild().question.show).toEqual([{ func: 'sum', column: 'orders.total' }]))
    await addStep('Sort by')
    await fireEvent.change(await screen.findByRole('combobox', { name: 'Column to sort by' }), { target: { value: 'total' } })
    await waitFor(() => expect(lastBuild().question.sortBy).toBe('total'))
    expect(lastBuild().question.groupBy).toHaveLength(1)
  })

  it('joins another response on the likely columns, and can take it out again', async () => {
    await start()

    await addStep('Join…')
    await fireEvent.click(within(await screen.findByRole('dialog', { name: 'Join another response' })).getByRole('button', { name: /List users/ }))

    await waitFor(() => expect(lastBuild().question.joins).toEqual([{ table: 'users', left: 'orders.user_id', right: 'id' }]))
    expect(lastBuild().sources.map((s) => s.name)).toEqual(['orders', 'users'])
    await fireEvent.click(screen.getByRole('button', { name: 'Remove users' }))
    await waitFor(() => expect(lastBuild().sources).toHaveLength(1))
    expect(lastBuild().question.joins).toEqual([])
  })

  it('hands its SQL to Custom to be changed, with the same response picked', async () => {
    await start()

    await fireEvent.click(await screen.findByRole('button', { name: 'Edit as SQL' }))

    expect((screen.getByRole('textbox', { name: 'Statement' }) as HTMLTextAreaElement).value).toBe('SELECT *\nFROM orders')
    expect(screen.getByRole('button', { name: /List orders/ }).getAttribute('aria-pressed')).toBe('true')
    await waitFor(() => expect(fake.callsTo('WorkbenchService.Ask')[0]).toEqual([{ sources: [{ choice: 'a', name: 'orders' }], mode: 'sql', statement: 'SELECT *\nFROM orders' }]))
  })
})

describe('the Workbench Custom view', () => {
  const custom = async () => {
    render(WorkbenchScreen)
    await fireEvent.click(await screen.findByRole('radio', { name: 'Custom SQL' }))
  }

  it('runs a starter on the first pick and shows the columns before anything is typed', async () => {
    // Before: column names showed only after a statement had run, so they had to be guessed.
    await custom()
    const run = screen.getByRole('button', { name: 'Run' }) as HTMLButtonElement
    expect(run.disabled).toBe(true)

    await fireEvent.click(row(/List orders/))

    await waitFor(() => expect(fake.callsTo('WorkbenchService.Ask')[0]).toEqual([{ sources: [{ choice: 'a', name: 'orders' }], mode: 'sql', statement: 'SELECT * FROM orders LIMIT 50' }]))
    const table = screen.getByRole('group', { name: 'Table orders' })
    expect(within(table).getByText('2 rows (from data)')).toBeTruthy()
    const box = screen.getByRole('textbox', { name: 'Statement' }) as HTMLTextAreaElement
    box.setSelectionRange(box.value.length, box.value.length)
    await fireEvent.click(within(table).getByRole('button', { name: 'total' }))
    expect(box.value).toBe('SELECT * FROM orders LIMIT 50total')
  })

  it('shows an error instead of rows, and a chart on request when the rows suit one', async () => {
    fake.answer('WorkbenchService.Ask', () => answer({ rows: [], columns: [], error: 'no such column: nme' }))
    await custom()
    await fireEvent.click(row(/List orders/))
    expect((await screen.findByRole('alert')).textContent).toBe('no such column: nme')

    fake.answer('WorkbenchService.Ask', () => answer({ chart: { labelColumn: 'name', valueColumn: 'total', labels: ['Ada', 'Grace'], values: ['5.5', '20'], share: [0.275, 1] } }))
    await fireEvent.click(screen.getByRole('button', { name: 'Run' }))
    await fireEvent.click(await screen.findByRole('radio', { name: 'Chart' }))

    expect(await screen.findByText('total by name')).toBeTruthy()
    expect(screen.queryByRole('columnheader', { name: 'total' })).toBeNull()
  })

  it('filters the responses by what is typed', async () => {
    await custom()

    await fireEvent.input(screen.getByRole('searchbox', { name: 'Search responses' }), { target: { value: 'users' } })

    expect(screen.queryByRole('button', { name: /List orders/ })).toBeNull()
    expect(row(/List users/)).toBeTruthy()
  })
})

describe('taking a step out', () => {
  it('has a cross on each block, and one on the first that starts over', async () => {
    // Before: a step could only be emptied from inside its choices, and there was no way back to the start.
    await start()
    await addStep('Where')

    await fireEvent.click(await screen.findByRole('button', { name: 'Remove Where' }))

    await waitFor(() => expect(lastBuild().question.where).toEqual([]))
    expect(screen.queryByRole('group', { name: 'Where step' })).toBeNull()
    await fireEvent.click(screen.getByRole('button', { name: 'Start over' }))
    expect(screen.getByRole('searchbox', { name: 'Search responses' })).toBeTruthy()
  })

  it('has a button for it in the step that is open', async () => {
    await start()
    await addStep('Group by')

    await fireEvent.click(await screen.findByRole('button', { name: 'Remove Group by' }))

    await waitFor(() => expect(lastBuild().question.groupBy).toEqual([]))
  })
})

describe('typed SQL and the blocks', () => {
  const typed = async (statement: string) => {
    await start()
    await fireEvent.click(screen.getByRole('radio', { name: 'Custom SQL' }))
    await fireEvent.input(screen.getByRole('textbox', { name: 'Statement' }), { target: { value: statement } })
    await fireEvent.click(screen.getByRole('radio', { name: 'Builder' }))
  }
  const question = { joins: [], where: [{ column: 'orders.total', op: 'gt', value: '10' }], groupBy: [], show: [], sortBy: '', descending: false }

  it('shows an edit made to the statement', async () => {
    // Before: going back to the builder showed the question from before the edit.
    fake.answer('WorkbenchService.Read', () => ({ readable: true, from: 'orders', question }))

    await typed('SELECT * FROM orders WHERE total > 10')

    await waitFor(() => expect(lastBuild().question.where).toEqual(question.where))
    expect(await screen.findByRole('button', { name: /Where total > 10/ })).toBeTruthy()
    expect(screen.queryByText(/these blocks are not your SQL|they are not your SQL/)).toBeNull()
  })

  it('says so when the blocks cannot show it, and asks before writing over it', async () => {
    fake.answer('WorkbenchService.Read', () => ({ readable: false, from: '', question }))

    await typed('SELECT * FROM orders LIMIT 1')

    expect(await screen.findByText(/they are not your SQL/)).toBeTruthy()
    await fireEvent.click(screen.getByRole('button', { name: 'Edit as SQL' }))
    expect(workbenchDraft.statement).toBe('SELECT * FROM orders LIMIT 1')
    await fireEvent.click(screen.getByRole('button', { name: 'Back to my SQL' }))
    expect((screen.getByRole('textbox', { name: 'Statement' }) as HTMLTextAreaElement).value).toBe('SELECT * FROM orders LIMIT 1')
  })

  it('marks where the statement is wrong, and puts the suggested word in', async () => {
    // Before: the database's own words, with no place in the statement.
    const problem = { message: '"FORM" is not a word SQL knows.', hint: 'Did you mean FROM?', fix: 'FROM', line: 1, column: 10, before: 'SELECT * ', at: 'FORM', after: ' orders', start: 9, end: 13 }
    fake.answer('WorkbenchService.Ask', (asked: unknown) => answer((asked as { statement: string }).statement.includes('FORM') ? { error: problem.message, problem } : { statement: '' }))
    await start()
    await fireEvent.click(screen.getByRole('radio', { name: 'Custom SQL' }))
    await fireEvent.input(screen.getByRole('textbox', { name: 'Statement' }), { target: { value: 'SELECT * FORM orders' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Run' }))

    expect(await screen.findByText('Line 1, column 10')).toBeTruthy()
    const box = screen.getByRole('textbox', { name: 'Statement' }) as HTMLTextAreaElement
    await fireEvent.click(screen.getByRole('button', { name: 'Show in statement' }))
    expect([box.selectionStart, box.selectionEnd]).toEqual([9, 13])
    await fireEvent.click(screen.getByRole('button', { name: 'Use “FROM”' }))

    expect(box.value).toBe('SELECT * FROM orders')
    await waitFor(() => expect(screen.queryByRole('alert')).toBeNull())
  })
})

describe('picking a response', () => {
  const many = () => view([
    choice('a', 'List orders', 'orders'),
    { ...choice('b', 'List users', 'users'), collection: 'Other', collectionId: 'C2' },
    { ...choice('c', 'Ping', 'ping'), rows: 1 },
  ])

  it('narrows to a collection and keeps single records folded until asked for', async () => {
    // Before: every collection and every one-row answer were in one list.
    fake.answer('WorkbenchService.State', many)
    render(WorkbenchScreen)

    expect(await screen.findByRole('button', { name: /List users/ })).toBeTruthy()
    expect(screen.queryByRole('button', { name: /Ping/ })).toBeNull()
    await fireEvent.click(screen.getByRole('button', { name: /^Single records/ }))
    expect(row(/Ping/)).toBeTruthy()
    await fireEvent.change(screen.getByRole('combobox', { name: 'Collection' }), { target: { value: 'C2' } })

    expect(screen.queryByRole('button', { name: /List orders/ })).toBeNull()
    expect(row(/List users/).textContent).toContain('Other')
  })

  it('opens on the recent requests, with every response one press away', async () => {
    // Before: it opened on everything, with a chip for each collection.
    fake.answer('WorkbenchService.State', () => view([choice('a', 'List orders', 'orders'), { ...choice('b', 'List users', 'users'), recent: false }]))
    render(WorkbenchScreen)

    const recent = await screen.findByRole('button', { name: /^Recent/ })
    expect(recent.getAttribute('aria-pressed')).toBe('true')
    expect(screen.queryByRole('button', { name: /List users/ })).toBeNull()
    await fireEvent.click(screen.getByRole('button', { name: /^All/ }))

    expect(row(/List users/)).toBeTruthy()
  })

  it('offers what can be asked as soon as a list is picked, and shows its rows as a table', async () => {
    // Before: the next move was behind a block that only said "step", and plain rows were drawn as a chart.
    fake.answer('WorkbenchService.Build', (asked: unknown) => built(asked, { chart: { labelColumn: 'name', valueColumn: 'total', labels: ['Ada'], values: ['1'], share: [1] } }))
    render(WorkbenchScreen)

    await fireEvent.click(await screen.findByRole('button', { name: /List orders/ }))

    expect(await screen.findByRole('columnheader', { name: 'total' })).toBeTruthy()
    await fireEvent.click(within(screen.getByRole('group', { name: 'What to ask' })).getByRole('button', { name: 'Where' }))
    await waitFor(() => expect(lastBuild().question.where).toHaveLength(1))
  })

  it('says why there is nothing to ask of an answer that is one record', async () => {
    fake.answer('WorkbenchService.State', () => view([{ ...choice('a', 'Ping', 'orders'), rows: 1 }]))
    fake.answer('WorkbenchService.Build', (asked: unknown) => built(asked, { columns: ['ok', 'id'], rows: [['true', '7']] }))
    render(WorkbenchScreen)

    await fireEvent.click(await screen.findByRole('button', { name: /Ping/ }))

    expect(await screen.findByText(/This answer is one record/)).toBeTruthy()
    expect(screen.queryByRole('group', { name: 'What to ask' })).toBeNull()
    expect(screen.getByRole('columnheader', { name: 'Field' })).toBeTruthy()
  })
})

describe('the Workbench with nothing saved', () => {
  it('says how to get something to ask', async () => {
    fake.answer('WorkbenchService.State', () => view([]))
    render(WorkbenchScreen)

    expect(await screen.findByText('No saved responses yet')).toBeTruthy()
  })
})

// Before: going to another tab and back started the question over.
describe('the Workbench after another tab', () => {
  const leaveAndReturn = async () => {
    cleanup()
    render(WorkbenchScreen)
    await screen.findByRole('radiogroup', { name: 'How to ask' })
  }

  it('keeps the response, the choices and the chart, and runs the question again', async () => {
    fake.answer('WorkbenchService.Build', (asked: unknown) => built(asked, { chart: { labelColumn: 'name', valueColumn: 'total', labels: ['Ada'], values: ['5.5'], share: [1] } }))
    await start()
    await addStep('Group by')
    await fireEvent.click(await screen.findByRole('radio', { name: 'Chart' }))
    const asked = lastBuild()
    const before = builds().length

    await leaveAndReturn()

    await waitFor(() => expect(builds().length).toBe(before + 1))
    expect(lastBuild()).toEqual(asked)
    expect(await screen.findByRole('button', { name: /Group by user_id/ })).toBeTruthy()
    expect(screen.getByText('total by name')).toBeTruthy()
  })

  it('keeps the Custom view with what was typed there', async () => {
    render(WorkbenchScreen)
    await fireEvent.click(await screen.findByRole('radio', { name: 'Custom SQL' }))
    await fireEvent.click(row(/List orders/))
    await fireEvent.input(screen.getByRole('textbox', { name: 'Statement' }), { target: { value: 'SELECT total FROM orders' } })

    await leaveAndReturn()

    expect((await screen.findByRole('textbox', { name: 'Statement' }) as HTMLTextAreaElement).value).toBe('SELECT total FROM orders')
    expect(row(/List orders/).getAttribute('aria-pressed')).toBe('true')
    expect(screen.getByRole('table')).toBeTruthy()
  })

  it('drops a response that is gone, and the choices about it', async () => {
    await start()
    await addStep('Join…')
    await fireEvent.click(within(await screen.findByRole('dialog', { name: 'Join another response' })).getByRole('button', { name: /List users/ }))
    await waitFor(() => expect(lastBuild().sources).toHaveLength(2))

    fake.answer('WorkbenchService.State', () => view([choice('a', 'List orders', 'orders')]))
    await leaveAndReturn()

    await waitFor(() => expect(lastBuild().sources).toEqual([{ choice: 'a', name: 'orders' }]))
    expect(lastBuild().question.joins).toEqual([])

    fake.answer('WorkbenchService.State', () => view([choice('b', 'List users', 'users')]))
    await leaveAndReturn()

    expect(await screen.findByText('Start from a response')).toBeTruthy()
    expect(workbenchDraft.picked).toEqual([])
  })
})

describe('renaming a table', () => {
  // Before: each key renamed it, so passing through the other table's name merged the two tables' conditions for good,
  // and a name with a space was not one SQL or the builder could find.
  it('takes the name once it is typed, as SQL can use it, and leaves the other table alone', async () => {
    await start()
    await addStep('Join…')
    await fireEvent.click(within(await screen.findByRole('dialog', { name: 'Join another response' })).getByRole('button', { name: /List users/ }))
    await waitFor(() => expect(workbenchDraft.question.joins).toHaveLength(1))
    await fireEvent.click(screen.getByRole('radio', { name: 'Custom SQL' }))
    const name = await screen.findByRole('textbox', { name: 'Table name for List users' })

    for (const typed of ['order', 'orders', 'my orders']) await fireEvent.input(name, { target: { value: typed } })
    expect(workbenchDraft.picked.map((p) => p.name)).toEqual(['orders', 'users'])
    await fireEvent.blur(name)

    expect(workbenchDraft.picked.map((p) => p.name)).toEqual(['orders', 'my_orders'])
    expect(workbenchDraft.question.joins).toEqual([{ table: 'my_orders', left: 'orders.user_id', right: 'id' }])
  })
})
