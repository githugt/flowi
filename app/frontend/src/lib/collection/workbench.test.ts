import { describe, expect, it } from 'vitest'
import { answerLine, canAsk, columnOptions, dropTable, emptyQuestion, freeName, groupChoices, opsFor, renameTable, showColumns, starter, syncJoins, tableLine, toggle, MAX_SOURCES } from './workbench'
import type { WorkbenchAnswer, WorkbenchChoice } from '$lib/app/types'

const choice = (id: string, tableName: string): WorkbenchChoice => ({ id, collection: 'Shop', request: 'List', path: 'list', what: 'last · 200', tableName, rows: 2 })

describe('starter', () => {
  it('should start SQL with a select of the first table and a path with its list', () => {
    // Before: the statement box started empty, so a first Run did nothing and the table name had to be guessed.
    expect(starter('sql', 'orders')).toBe('SELECT * FROM orders LIMIT 50')
    expect(starter('path', 'orders')).toBe('$.data[*]')
    expect(starter('sql', '')).toBe('SELECT * FROM table_name LIMIT 50')
  })
})

describe('freeName', () => {
  it('should number a name another pick already has', () => {
    expect(freeName('orders', [])).toBe('orders')
    expect(freeName('orders', ['orders'])).toBe('orders_2')
    expect(freeName('orders', ['orders', 'orders_2'])).toBe('orders_3')
  })
})

describe('toggle', () => {
  it('should pick in order, drop a picked one, name two of the same request apart and stop at the limit', () => {
    let picked = toggle([], choice('a', 'orders'))
    picked = toggle(picked, choice('b', 'orders'))
    expect(picked.map((p) => p.name)).toEqual(['orders', 'orders_2'])
    expect(toggle(picked, choice('a', 'orders')).map((p) => p.choice)).toEqual(['b'])
    let many = picked
    for (let i = 0; i < MAX_SOURCES + 2; i++) many = toggle(many, choice(`c${i}`, `t${i}`))
    expect(many).toHaveLength(MAX_SOURCES)
  })
})

describe('canAsk', () => {
  it('should need a pick, a statement, and a distinct non-empty name for each pick', () => {
    const one = [{ choice: 'a', name: 'orders' }]
    expect(canAsk(one, 'SELECT 1')).toBe(true)
    expect(canAsk([], 'SELECT 1')).toBe(false)
    expect(canAsk(one, '   ')).toBe(false)
    expect(canAsk([{ choice: 'a', name: ' ' }], 'SELECT 1')).toBe(false)
    expect(canAsk([...one, { choice: 'b', name: 'orders' }], 'SELECT 1')).toBe(false)
  })
})

describe('answerLine and tableLine', () => {
  const answer = (over: Partial<WorkbenchAnswer>): WorkbenchAnswer => ({ columns: [], rows: [], truncated: false, millis: 3, tables: [], chart: null, statement: '', error: '', ...over })
  it('should say rows, whether there were more, and the time', () => {
    expect(answerLine(answer({ rows: [['a']] }))).toBe('1 row · 3 ms')
    expect(answerLine(answer({ rows: [['a'], ['b']], truncated: true }))).toBe('2 rows · more not shown · 3 ms')
  })
  it('should say where a table found its rows', () => {
    expect(tableLine({ name: 'orders', columns: ['id', 'total'], rows: 4, note: 'from data', kinds: ['number', 'number'] })).toBe('orders: 4 rows (from data), columns id, total')
    expect(tableLine({ name: 'users', columns: ['id'], rows: 1, note: '', kinds: ['number'] })).toBe('users: 1 row, columns id')
  })
})

// Before: a question could only be written, as SQL or a JSONPath.
describe('the builder', () => {
  const table = (name: string, columns: string[], kinds: string[]) => ({ name, columns, kinds, rows: 1, note: '' })
  const question = () => ({
    ...emptyQuestion(), joins: [{ table: 'users', left: 'orders.user_id', right: 'id' }], where: [{ column: 'users.name', op: 'is', value: 'Ada' }],
    groupBy: ['users.name'], show: [{ func: 'sum', column: 'orders.total' }], sortBy: 'sum_total',
  })

  it('names a column with its table only when there are two', () => {
    const orders = table('orders', ['total'], ['number'])
    expect(columnOptions([orders])).toEqual([{ value: 'orders.total', label: 'total', kind: 'number' }])
    expect(columnOptions([orders, table('users', ['name'], ['text'])]).map((c) => c.label)).toEqual(['orders.total', 'users.name'])
  })

  it('offers the tests and totals a column of its kind can take', () => {
    expect(opsFor('number').map((o) => o.id)).toContain('gt')
    expect(opsFor('text').map((o) => o.id)).not.toContain('gt')
    expect(opsFor('bool').map((o) => o.id)).not.toContain('contains')
    const columns = columnOptions([table('t', ['n', 's'], ['number', 'text'])])
    expect(showColumns('sum', columns).map((c) => c.value)).toEqual(['t.n'])
    expect(showColumns('min', columns)).toHaveLength(2)
  })

  it('keeps a chosen join, takes the likely one for a new table and forgets one that left', () => {
    const likely = [{ table: 'users', left: 'orders.user_id', right: 'id' }]
    expect(syncJoins([], ['orders', 'users'], likely)).toEqual(likely)
    const mine = [{ table: 'users', left: 'orders.id', right: 'name' }]
    expect(syncJoins(mine, ['orders', 'users'], likely)).toEqual(mine)
    expect(syncJoins(mine, ['orders'], likely)).toEqual([])
    expect(syncJoins([], ['orders', 'other'], [])).toEqual([{ table: 'other', left: '', right: '' }])
  })

  it('follows a renamed table and drops everything of a removed one', () => {
    const renamed = renameTable(question(), 'users', 'people')
    expect([renamed.joins[0].table, renamed.where[0].column, renamed.groupBy[0]]).toEqual(['people', 'people.name', 'people.name'])
    expect(dropTable(question(), 'users')).toEqual({ ...emptyQuestion(), show: [{ func: 'sum', column: 'orders.total' }] })
  })

  it('lists the responses that match the filter under their collection', () => {
    const list = [{ ...choice('a', 'x'), request: 'List orders' }, { ...choice('b', 'y'), collection: 'Other', request: 'List users' }]
    expect(groupChoices(list, '').map((g) => g.collection)).toEqual(['Shop', 'Other'])
    expect(groupChoices(list, 'USERS other').map((g) => g.choices.map((c) => c.id))).toEqual([['b']])
    expect(groupChoices(list, 'nothing')).toEqual([])
  })
})
