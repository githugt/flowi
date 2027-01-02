// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'
import RowsResult from './RowsResult.svelte'
import { dataColumns, dataRows } from '$lib/run/datarows'
import type { MatrixView } from '$lib/app/types'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const matrix: MatrixView = {
  dims: [], passed: 1, total: 2, cancelled: false,
  cells: [
    { labels: ['1'], status: 'passed', why: '', detail: '', run: 'R1' },
    { labels: ['2'], status: 'failed', why: 'status == 200, saw 401', detail: '', run: 'R2' },
  ],
  rows: { columns: ['email'], values: [['ada@example.com'], ['']], report: '1 of 2 passed' },
}

afterEach(cleanup)

// Before: rows of test data could not be run, so there was no table of which row failed and why.
describe('the table of a run of rows', () => {
  it('Given a row failed Then it shows what it filled, what failed and offers to run the failed ones again', async () => {
    const opened: string[] = []
    const again: number[][] = []
    render(RowsResult, { matrix, onopen: (r: string) => opened.push(r), onrerun: (r: number[]) => again.push(r) })

    await fireEvent.click(screen.getByRole('button', { name: '2' }))
    await fireEvent.click(screen.getByText('status == 200, saw 401'))
    await fireEvent.click(screen.getByRole('button', { name: 'Run failed rows' }))

    expect(screen.getByText('status == 200, saw 401')).toBeTruthy()
    expect(screen.getByText('(empty)')).toBeTruthy()
    expect(opened).toEqual(['R2', 'R2'])
    expect(again).toEqual([[2]])
  })

  it('Given text in the rows box Then the columns and the number of rows are read from its lines', () => {
    const text = 'email, "password"\nada@example.com,x\n\nbo@example.com,y\n'

    expect(dataColumns(text)).toEqual(['email', 'password'])
    expect(dataRows(text)).toBe(2)
    expect(dataRows('')).toBe(0)
  })
})
