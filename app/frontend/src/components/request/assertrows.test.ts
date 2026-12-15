// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import AssertCards from './AssertCards.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The checks in the result lane's look: a ruled row per check, a field for the next one, the suggestions below.
// Before: the lane showed the Assert tab's framed cards, with the suggestions above them and an "Add" link under.

beforeEach(() => fake.reset())
afterEach(cleanup)

const starters = [{ line: 'body.id exists', label: 'body.id exists' }]

describe('the checks as rows', () => {
  it('Given no checks When drawn as rows Then there is still a field to type the first one in, and no empty-state card', () => {
    render(AssertCards, { rows: true, checks: [], example: 'status == 200', onchange: () => {}, starters })

    expect(screen.getByLabelText('New assertion')).toBeTruthy()
    expect(screen.queryByText('No assertions')).toBeNull()
    expect(screen.getByText('From this response:')).toBeTruthy()
  })

  it('Given a check typed in the new field When Enter is pressed Then it is added and the field is empty again', async () => {
    const onchange = vi.fn()
    render(AssertCards, { rows: true, checks: ['status == 200'], example: 'status == 200', onchange })
    const field = screen.getByLabelText('New assertion') as HTMLInputElement

    await fireEvent.input(field, { target: { value: 'time < 1s' } })
    await fireEvent.keyDown(field, { key: 'Enter' })

    expect(onchange).toHaveBeenCalledWith(['status == 200', 'time < 1s'])
    expect(field.value).toBe('')
  })

  it('Given a suggestion When it is pressed Then it is added to the checks', async () => {
    const onchange = vi.fn()
    render(AssertCards, { rows: true, checks: [], example: 'status == 200', onchange, starters })

    await fireEvent.click(screen.getByRole('button', { name: '+ body.id exists' }))

    expect(onchange).toHaveBeenCalledWith(['body.id exists'])
  })

  it('Given a check When its remove button is pressed Then it is dropped', async () => {
    const onchange = vi.fn()
    render(AssertCards, { rows: true, checks: ['a == 1', 'b == 2'], example: 'status == 200', onchange })

    await fireEvent.click(screen.getAllByRole('button', { name: 'Remove assertion' })[0])

    expect(onchange).toHaveBeenCalledWith(['b == 2'])
  })

  it('Given the Assert tab When drawn as cards Then it keeps its own look: the suggestions above, no new-check field', () => {
    render(AssertCards, { checks: ['a == 1'], example: 'status == 200', onchange: () => {}, starters })

    expect(screen.queryByLabelText('New assertion')).toBeNull()
    expect(screen.getByText('From the last response:')).toBeTruthy()
  })
})
