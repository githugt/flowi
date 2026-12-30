// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor, within } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import type { WorkbenchAnswer, WorkbenchBuild, WorkbenchTables, WorkbenchView } from '$lib/app/types'
import { forgetWorkbench, workbenchDraft } from '$lib/collection/workbenchdraft.svelte'
import WorkbenchScreen from './WorkbenchScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const choice = (id: string, request: string, tableName: string) => ({ id, collection: 'Shop', request, path: 'x/list', what: 'last · 200', tableName, rows: 2 })
const view = (choices = [choice('a', 'List orders', 'orders'), choice('b', 'List users', 'users')]): WorkbenchView => ({ choices })
const answer = (over: Partial<WorkbenchAnswer> = {}): WorkbenchAnswer => ({
  columns: ['name', 'total'], rows: [['Ada', '5.5'], ['Grace', 'null']], truncated: false, millis: 4, tables: [], chart: null, statement: 'SELECT *\nFROM orders', error: '', ...over,
})
const tables: Record<string, WorkbenchTables['tables'][number]> = {
  a: { name: 'orders', columns: ['user_id', 'total'], kinds: ['number', 'number'], rows: 2, note: 'from data' },
  b: { name: 'users', columns: ['id', 'name'], kinds: ['number', 'text'], rows: 2, note: '' },
}
const builds = () => fake.callsTo('WorkbenchService.Build').map((c) => c[0] as WorkbenchBuild)
const lastBuild = () => builds()[builds().length - 1]
const row = (name: RegExp) => screen.getByRole('button', { name })

beforeEach(() => {
  fake.reset()
  forgetWorkbench()
  fake.answer('WorkbenchService.State', () => view())
  fake.answer('WorkbenchService.Describe', (sources: unknown) => {
    const picked = sources as { choice: string }[]
    return { tables: picked.map((p) => tables[p.choice]), joins: picked.length > 1 ? [{ table: 'users', left: 'orders.user_id', right: 'id' }] : [], error: '' }
  })
  fake.answer('WorkbenchService.Build', () => answer())
  fake.answer('WorkbenchService.Ask', () => answer({ statement: '' }))
})
afterEach(cleanup)

const start = async () => {
  render(WorkbenchScreen)
  await fireEvent.click(await screen.findByRole('button', { name: /List orders/ }))
  await screen.findByRole('group', { name: 'Where' })
}

describe('the Workbench builder', () => {
  it('starts from one response and shows its rows and the SQL without anything being typed', async () => {
    // Before: a list of checkboxes filled the screen, and nothing showed until a statement had been written and run.
    await start()

    expect(await screen.findByText('2 rows · 4 ms')).toBeTruthy()
    expect(screen.getByLabelText('The SQL of these choices').textContent).toBe('SELECT *\nFROM orders')
    expect(lastBuild()).toEqual({ sources: [{ choice: 'a', name: 'orders' }], question: { joins: [], where: [], groupBy: [], show: [], sortBy: '', descending: false } })
  })

  it('runs again on each choice: a condition, a group and a sort', async () => {
    await start()

    await fireEvent.click(row(/\+ condition/))
    const where = screen.getByRole('group', { name: 'Where' })
    await fireEvent.change(within(where).getByRole('combobox', { name: 'Column to test' }), { target: { value: 'orders.total' } })
    await fireEvent.change(within(where).getByRole('combobox', { name: 'Test' }), { target: { value: 'gt' } })
    await fireEvent.input(within(where).getByRole('textbox', { name: 'Value' }), { target: { value: '10' } })
    await waitFor(() => expect(lastBuild().question.where).toEqual([{ column: 'orders.total', op: 'gt', value: '10' }]))

    await fireEvent.click(row(/\+ group/))
    await fireEvent.click(row(/\+ column or total/))
    await waitFor(() => expect(lastBuild().question.show).toEqual([{ func: 'sum', column: 'orders.total' }]))
    await fireEvent.change(screen.getByRole('combobox', { name: 'Column to sort by' }), { target: { value: 'total' } })
    await waitFor(() => expect(lastBuild().question.sortBy).toBe('total'))
    expect(lastBuild().question.groupBy).toHaveLength(1)
  })

  it('joins another response on the likely columns, and can take it out again', async () => {
    await start()

    await fireEvent.click(row(/\+ join another/))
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
    await fireEvent.click(await screen.findByRole('radio', { name: 'Custom' }))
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
    fake.answer('WorkbenchService.Build', () => answer({ chart: { labelColumn: 'name', valueColumn: 'total', labels: ['Ada'], values: ['5.5'], share: [1] } }))
    await start()
    await fireEvent.click(row(/\+ group/))
    await fireEvent.click(await screen.findByRole('radio', { name: 'Chart' }))
    const asked = lastBuild()
    const before = builds().length

    await leaveAndReturn()

    await waitFor(() => expect(builds().length).toBe(before + 1))
    expect(lastBuild()).toEqual(asked)
    expect(await screen.findByRole('group', { name: 'Group by' })).toBeTruthy()
    expect(screen.getByText('total by name')).toBeTruthy()
  })

  it('keeps the Custom view with what was typed there', async () => {
    render(WorkbenchScreen)
    await fireEvent.click(await screen.findByRole('radio', { name: 'Custom' }))
    await fireEvent.click(row(/List orders/))
    await fireEvent.input(screen.getByRole('textbox', { name: 'Statement' }), { target: { value: 'SELECT total FROM orders' } })

    await leaveAndReturn()

    expect((await screen.findByRole('textbox', { name: 'Statement' }) as HTMLTextAreaElement).value).toBe('SELECT total FROM orders')
    expect(row(/List orders/).getAttribute('aria-pressed')).toBe('true')
    expect(screen.getByRole('table')).toBeTruthy()
  })

  it('drops a response that is gone, and the choices about it', async () => {
    await start()
    await fireEvent.click(row(/\+ join another/))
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
    await fireEvent.click(row(/\+ join another/))
    await fireEvent.click(within(await screen.findByRole('dialog', { name: 'Join another response' })).getByRole('button', { name: /List users/ }))
    await waitFor(() => expect(workbenchDraft.question.joins).toHaveLength(1))
    await fireEvent.click(screen.getByRole('radio', { name: 'Custom' }))
    const name = await screen.findByRole('textbox', { name: 'Table name for List users' })

    for (const typed of ['order', 'orders', 'my orders']) await fireEvent.input(name, { target: { value: typed } })
    expect(workbenchDraft.picked.map((p) => p.name)).toEqual(['orders', 'users'])
    await fireEvent.blur(name)

    expect(workbenchDraft.picked.map((p) => p.name)).toEqual(['orders', 'my_orders'])
    expect(workbenchDraft.question.joins).toEqual([{ table: 'my_orders', left: 'orders.user_id', right: 'id' }])
  })
})
