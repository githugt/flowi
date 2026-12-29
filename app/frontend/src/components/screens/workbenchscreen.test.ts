// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import type { WorkbenchAnswer, WorkbenchView } from '$lib/app/types'
import WorkbenchScreen from './WorkbenchScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const choice = (id: string, request: string, tableName: string) => ({ id, collection: 'Shop', request, path: 'x/list', what: 'last · 200', tableName })
const view = (choices = [choice('a', 'List orders', 'list_orders'), choice('b', 'List users', 'list_users')]): WorkbenchView => ({ choices })
const answer = (over: Partial<WorkbenchAnswer> = {}): WorkbenchAnswer => ({
  columns: ['name', 'total'], rows: [['Ada', '5.5'], ['Grace', 'null']], truncated: false, millis: 4,
  tables: [{ name: 'orders', columns: ['id'], rows: 2, note: 'from data' }], chart: null, error: '', ...over,
})

beforeEach(() => {
  fake.reset()
  fake.answer('WorkbenchService.State', () => view())
  fake.answer('WorkbenchService.Ask', () => answer())
})
afterEach(cleanup)

describe('the Workbench screen', () => {
  it('offers the stored responses, fills a starter statement on the first pick and runs it with the table name', async () => {
    // Before: a response could be read as text only; asking it anything meant copying it somewhere else.
    render(WorkbenchScreen)

    await fireEvent.click(await screen.findByRole('checkbox', { name: 'List orders, last · 200' }))
    expect((screen.getByRole('textbox', { name: 'Statement' }) as HTMLTextAreaElement).value).toBe('SELECT * FROM list_orders LIMIT 50')
    await fireEvent.click(screen.getByRole('button', { name: 'Run' }))

    await waitFor(() => expect(fake.callsTo('WorkbenchService.Ask')).toHaveLength(1))
    expect(fake.callsTo('WorkbenchService.Ask')[0]).toEqual([{ sources: [{ choice: 'a', name: 'list_orders' }], mode: 'sql', statement: 'SELECT * FROM list_orders LIMIT 50' }])
    expect(await screen.findByText('2 rows · 4 ms')).toBeTruthy()
    expect(screen.getByRole('columnheader', { name: 'total' })).toBeTruthy()
    expect(screen.getByText('orders: 2 rows (from data), columns id')).toBeTruthy()
  })

  it('keeps Run off until something is picked and names two picks apart', async () => {
    render(WorkbenchScreen)
    const run = await screen.findByRole('button', { name: 'Run' })
    expect((run as HTMLButtonElement).disabled).toBe(true)

    await fireEvent.click(screen.getByRole('checkbox', { name: 'List orders, last · 200' }))
    await fireEvent.click(screen.getByRole('checkbox', { name: 'List users, last · 200' }))

    expect((run as HTMLButtonElement).disabled).toBe(false)
    expect((screen.getByRole('textbox', { name: 'Table name for List orders' }) as HTMLInputElement).value).toBe('list_orders')
    expect((screen.getByRole('textbox', { name: 'Table name for List users' }) as HTMLInputElement).value).toBe('list_users')
  })

  it('shows an error beside the statement instead of rows, and a chart on request when the rows suit one', async () => {
    fake.answer('WorkbenchService.Ask', () => answer({ rows: [], columns: [], error: 'no such column: nme' }))
    render(WorkbenchScreen)
    await fireEvent.click(await screen.findByRole('checkbox', { name: 'List orders, last · 200' }))
    await fireEvent.click(screen.getByRole('button', { name: 'Run' }))
    expect((await screen.findByRole('alert')).textContent).toBe('no such column: nme')
    expect(screen.queryByRole('status')).toBeNull()

    fake.answer('WorkbenchService.Ask', () => answer({ chart: { labelColumn: 'name', valueColumn: 'total', labels: ['Ada', 'Grace'], values: ['5.5', '20'], share: [0.275, 1] } }))
    await fireEvent.click(screen.getByRole('button', { name: 'Run' }))
    await fireEvent.click(await screen.findByRole('radio', { name: 'Chart' }))

    expect(await screen.findByText('total by name')).toBeTruthy()
    expect(screen.getByText('Grace')).toBeTruthy()
    expect(screen.queryByRole('columnheader', { name: 'total' })).toBeNull()
  })

  it('says there is nothing to ask when no response is saved', async () => {
    fake.answer('WorkbenchService.State', () => view([]))
    render(WorkbenchScreen)

    expect(await screen.findByText('No saved responses yet')).toBeTruthy()
  })
})
