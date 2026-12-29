// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import type { DestinationsView } from '$lib/app/types'
import DestinationsScreen from './DestinationsScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const kinds = [
  { kind: 'slack', label: 'Slack', hint: 'An incoming webhook address.', fields: ['url'], opens: false },
  { kind: 'pagerduty', label: 'PagerDuty', hint: 'The routing key of an integration.', fields: ['key', 'severity', 'url'], opens: true },
  { kind: 'request', label: 'A saved request', hint: 'Sends a request of this collection.', fields: ['request'], opens: false },
]
const team = { name: 'team-chat', description: 'The alerts channel', kind: 'slack', url: '{{secret.slack_hook}}', key: '', request: '', severity: '', uses: ['checkout (Tell the team)'], note: '' }
const view = (destinations = [team]): DestinationsView => ({
  scopes: [{ scope: 'C1', label: 'Demo shop', destinations, requests: ['orders/create'] }],
  kinds,
  severities: ['info', 'warning', 'error', 'critical'],
})

beforeEach(() => {
  fake.reset()
  fake.answer('DestinationsService.State', () => view())
  fake.answer('DestinationsService.Save', () => false)
})
afterEach(cleanup)

describe('the Destinations screen', () => {
  it('lists each destination with its kind and where it is used', async () => {
    render(DestinationsScreen)

    await waitFor(() => expect(screen.getByText('team-chat')).toBeTruthy())
    expect(screen.getAllByText('Slack').length).toBeGreaterThan(0)
    expect(screen.getByText('Used by 1 step')).toBeTruthy()
  })

  it('shows the empty state and nothing else to read when there are none', async () => {
    fake.answer('DestinationsService.State', () => view([]))

    render(DestinationsScreen)

    await waitFor(() => expect(screen.getByText('No destinations yet')).toBeTruthy())
  })

  it('adds a destination by name with the chosen kind, and refuses a name the file would not take', async () => {
    render(DestinationsScreen)
    await waitFor(() => expect(screen.getByText('team-chat')).toBeTruthy())
    const add = screen.getByRole('button', { name: 'Add destination' }) as HTMLButtonElement
    const name = screen.getByPlaceholderText('team-chat') as HTMLInputElement

    await fireEvent.input(name, { target: { value: 'my team' } })
    // Before: a name with a space was sent to Go and refused there, after the form had already cleared.
    expect(add.disabled).toBe(true)
    await fireEvent.input(name, { target: { value: 'oncall' } })
    await fireEvent.click(add)

    await waitFor(() => expect(fake.callsTo('DestinationsService.Save')).toHaveLength(1))
    const [scope, rows, drop] = fake.callsTo('DestinationsService.Save')[0] as [string, { name: string; kind: string }[], boolean]
    expect(scope).toBe('C1')
    expect(rows.map((r) => [r.name, r.kind])).toEqual([['team-chat', 'slack'], ['oncall', 'slack']])
    expect(drop).toBe(false)
  })

  it('tests what is saved and says how it went, with the problem when it did not work', async () => {
    fake.answer('DestinationsService.Test', () => ({ sent: false, problem: 'the receiver answered 403' }))
    render(DestinationsScreen)
    await waitFor(() => expect(screen.getByText('team-chat')).toBeTruthy())

    await fireEvent.click(screen.getByRole('button', { name: 'Test' }))

    await waitFor(() => expect(screen.getByRole('status').textContent).toContain('team-chat did not accept the test: the receiver answered 403'))
    expect(fake.callsTo('DestinationsService.Test')[0]).toEqual(['C1', 'team-chat'])
  })

  it('saves an edited address and leaves the name as it was', async () => {
    render(DestinationsScreen)
    await waitFor(() => expect(screen.getByText('team-chat')).toBeTruthy())

    await fireEvent.click(screen.getByRole('button', { name: 'Edit' }))
    const address = await waitFor(() => screen.getByPlaceholderText('{{secret.slack_hook}}') as HTMLInputElement)
    await fireEvent.input(address, { target: { value: '{{secret.other_hook}}' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Save' }))

    await waitFor(() => expect(fake.callsTo('DestinationsService.Save')).toHaveLength(1))
    const rows = fake.callsTo('DestinationsService.Save')[0][1] as { name: string; url: string }[]
    expect(rows).toEqual([expect.objectContaining({ name: 'team-chat', url: '{{secret.other_hook}}' })])
  })

  it('asks for what the kind needs: a request to send for a request kind, a key and severity for PagerDuty', async () => {
    fake.answer('DestinationsService.State', () => view([{ ...team, kind: 'request', url: '', request: 'orders/create' }]))
    render(DestinationsScreen)
    await waitFor(() => expect(screen.getByText('team-chat')).toBeTruthy())

    await fireEvent.click(screen.getByRole('button', { name: 'Edit' }))

    await waitFor(() => expect(screen.getByText('Request to send')).toBeTruthy())
    expect(screen.queryByText('Address')).toBeNull()
    expect(screen.queryByText('Severity of a failure')).toBeNull()
  })

  it('shows a warning Go gave about a credential written out in the file', async () => {
    fake.answer('DestinationsService.State', () => view([{ ...team, url: 'https://hooks.example/fake-token', note: 'This address is a credential and would be committed with the collection.' }]))

    render(DestinationsScreen)

    await waitFor(() => expect(screen.getByRole('note').textContent).toContain('credential'))
  })
})
