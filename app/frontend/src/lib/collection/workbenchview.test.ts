import { describe, expect, it } from 'vitest'
import { columnOptions, columnRef, emptyQuestion, newCondition, newGroup, newShow, numberColumns, sqlParts, standingTone } from './workbench'

const columns = columnOptions([{ name: 'orders', columns: ['id', 'customer', 'amount'], kinds: ['text', 'text', 'number'], rows: 4, note: '' }])

describe('the pipeline of a question', () => {
  // Before: these were inside the builder, so no other part of the screen could add a step.
  it('adds a condition, a group and a total as the next step', () => {
    const kept = newCondition(emptyQuestion(), columns, 'orders.customer')
    const grouped = newGroup(kept, columns, 'orders.customer')

    expect(grouped.where).toEqual([{ column: 'orders.customer', op: 'contains', value: '' }])
    expect(newShow(grouped, columns).show).toEqual([{ func: 'sum', column: 'orders.amount' }])
    expect(newGroup(grouped, columns).groupBy).toEqual(['orders.customer', 'orders.id'])
    expect(newCondition(emptyQuestion(), [])).toEqual(emptyQuestion())
  })

  // Before: the table of an answer had names only, with no way back to the column they came from.
  it('finds the column a heading came from, a joined one by its two names', () => {
    const two = columnOptions([{ name: 'orders', columns: ['id'], kinds: ['number'], rows: 1, note: '' }, { name: 'users', columns: ['name'], kinds: ['text'], rows: 1, note: '' }])

    expect([columnRef('id', 'orders', two)?.value, columnRef('users_name', 'orders', two)?.value, columnRef('sum_id', 'orders', two)]).toEqual(['orders.id', 'users.name', undefined])
  })

  // Before: the statement was one grey block.
  it('marks the words of SQL and keeps the statement whole', () => {
    const parts = sqlParts('SELECT customer, SUM(amount)\nFROM orders')

    expect(parts.map((p) => p.text).join('')).toBe('SELECT customer, SUM(amount)\nFROM orders')
    expect(parts.filter((p) => p.keyword).map((p) => p.text)).toEqual(['SELECT', 'SUM', 'FROM'])
  })

  // Before: a number was text like any other, and a status said nothing at a glance.
  it('knows which columns are numbers and colours how something stands', () => {
    expect(numberColumns([['a', '10'], ['b', '-30'], ['c', 'null']], 2)).toEqual([null, 30])
    expect([standingTone('status', 'paid'), standingTone('order_state', 'failed'), standingTone('name', 'paid')]).toEqual(['var(--c-green)', 'var(--c-pink)', ''])
  })
})
