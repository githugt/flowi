import { describe, expect, it } from 'vitest'
import { answerLine, canAsk, freeName, starter, tableLine, toggle, MAX_SOURCES } from './workbench'
import type { WorkbenchAnswer, WorkbenchChoice } from '$lib/app/types'

const choice = (id: string, tableName: string): WorkbenchChoice => ({ id, collection: 'Shop', request: 'List', path: 'list', what: 'last · 200', tableName })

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
  const answer = (over: Partial<WorkbenchAnswer>): WorkbenchAnswer => ({ columns: [], rows: [], truncated: false, millis: 3, tables: [], chart: null, error: '', ...over })
  it('should say rows, whether there were more, and the time', () => {
    expect(answerLine(answer({ rows: [['a']] }))).toBe('1 row · 3 ms')
    expect(answerLine(answer({ rows: [['a'], ['b']], truncated: true }))).toBe('2 rows · more not shown · 3 ms')
  })
  it('should say where a table found its rows', () => {
    expect(tableLine({ name: 'orders', columns: ['id', 'total'], rows: 4, note: 'from data' })).toBe('orders: 4 rows (from data), columns id, total')
    expect(tableLine({ name: 'users', columns: ['id'], rows: 1, note: '' })).toBe('users: 1 row, columns id')
  })
})
