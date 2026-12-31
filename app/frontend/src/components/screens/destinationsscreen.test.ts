// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import type { DestinationsView } from '$lib/app/types'
import DestinationsScreen from './DestinationsScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const kinds = [
  { kind: 'slack', label: 'Slack', short: 'Slack', hint: 'An incoming webhook address.', fields: ['url'], opens: false },
  { kind: 'pagerduty', label: 'PagerDuty', short: 'PagerDuty', hint: 'The routing key of an integration.', fields: ['key', 'severity', 'url'], opens: true },
  { kind: 'request', label: 'A saved request', short: 'Saved request', hint: 'Sends a request of this collection.', fields: ['request'], opens: false },
]
const team = { name: 'team-chat', description: 'The alerts channel', kind: 'slack', url: '{{secret.slack_hook}}', key: '', request: '', severity: '', uses: ['checkout (Tell the team)'], note: '', flows: 1, lastTest: null }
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
  const listed = async () => {
    render(DestinationsScreen)
    await waitFor(() => expect(screen.getByText('team-chat')).toBeTruthy())
  }
  const nameField = () => screen.getByPlaceholderText('team-chat') as HTMLInputElement
  const addressField = () => screen.getByPlaceholderText('{{secret.slack_hook}}') as HTMLInputElement
  const button = (name: string | RegExp) => screen.getByRole('button', { name }) as HTMLButtonElement

  it('lists each destination with its kind, its description and how many flows report to it', async () => {
    await listed()

    expect(screen.getByText('Slack · The alerts channel')).toBeTruthy()
    expect(screen.getByText('1 flow reports here')).toBeTruthy()
    expect(screen.getByText('never tested')).toBeTruthy()
  })

  it('shows the empty state when there are none', async () => {
    fake.answer('DestinationsService.State', () => view([]))

    render(DestinationsScreen)

    await waitFor(() => expect(screen.getByText('No destinations yet')).toBeTruthy())
  })

  const addOncall = async () => {
    await listed()
    await fireEvent.input(nameField(), { target: { value: 'oncall' } })
    return addressField()
  }

  it('refuses a name the file would not take, and one already taken', async () => {
    await listed()

    await fireEvent.input(nameField(), { target: { value: 'my team' } })
    // Before: a name with a space was sent to Go and refused there, after the form had already cleared.
    expect(button('Save').disabled).toBe(true)
    await fireEvent.input(nameField(), { target: { value: 'team-chat' } })
    expect(button('Save').disabled).toBe(true)
    expect(screen.getByRole('alert').textContent).toContain('already a destination called team-chat')
  })

  // Before: the new destination was written at once, with no address, which Go refuses, so none could be added.
  it('writes a new destination only when its form is saved, with what the kind needs, then tests it', async () => {
    fake.answer('DestinationsService.Test', () => ({ sent: true, problem: '' }))
    const address = await addOncall()
    expect(fake.callsTo('DestinationsService.Save')).toHaveLength(0)

    await fireEvent.input(address, { target: { value: '{{secret.oncall_hook}}' } })
    await fireEvent.click(button(/Save and send a test/))

    await waitFor(() => expect(fake.callsTo('DestinationsService.Test')).toEqual([['C1', 'oncall']]))
    const [scope, rows, drop] = fake.callsTo('DestinationsService.Save')[0] as [string, { name: string; kind: string; url: string }[], boolean]
    expect(scope).toBe('C1')
    expect(rows.map((r) => [r.name, r.kind, r.url])).toEqual([['team-chat', 'slack', '{{secret.slack_hook}}'], ['oncall', 'slack', '{{secret.oncall_hook}}']])
    expect(drop).toBe(false)
  })

  it('keeps the form, and what was typed, when Go refuses the new destination', async () => {
    fake.answer('DestinationsService.Save', () => Promise.reject(new Error('this kind needs an address')))
    const address = await addOncall()
    await fireEvent.input(address, { target: { value: 'hooks.example' } })

    await fireEvent.click(button('Save'))

    await waitFor(() => expect(fake.callsTo('DestinationsService.Save')).toHaveLength(1))
    expect(addressField().value).toBe('hooks.example')
    expect(fake.callsTo('DestinationsService.Test')).toHaveLength(0)
  })

  it('closes the form on Cancel without writing anything, and a tile opens a fresh one', async () => {
    await addOncall()

    await fireEvent.click(button('Cancel'))
    expect(screen.queryByPlaceholderText('team-chat')).toBeNull()
    expect(fake.callsTo('DestinationsService.Save')).toHaveLength(0)

    await fireEvent.click(button('PagerDuty'))
    expect(screen.getByRole('heading', { name: 'New PagerDuty destination' })).toBeTruthy()
    expect(nameField().value).toBe('')
    expect(screen.getByPlaceholderText('{{secret.pagerduty_key}}')).toBeTruthy()
  })

  it('says whether the secret an address reads exists', async () => {
    // Before: a mistyped secret name showed only when a report failed to send.
    fake.answer('DestinationsService.SecretState', (value) => (value === '{{secret.typo}}' ? 'unknown' : 'found'))
    const address = await addOncall()

    await fireEvent.input(address, { target: { value: '{{secret.typo}}' } })

    await waitFor(() => expect(screen.getByText('no such secret')).toBeTruthy())
  })

  it('tests what is saved and says how it went, with the problem when it did not work', async () => {
    fake.answer('DestinationsService.Test', () => ({ sent: false, problem: 'the receiver answered 403' }))
    await listed()

    await fireEvent.click(button('Test'))

    await waitFor(() => expect(screen.getByRole('status').textContent).toContain('team-chat did not accept the test: the receiver answered 403'))
    expect(fake.callsTo('DestinationsService.Test')[0]).toEqual(['C1', 'team-chat'])
  })

  it('shows how the last test went on the card', async () => {
    fake.answer('DestinationsService.State', () => view([{ ...team, lastTest: { sent: true, problem: '' } } as never]))
    await listed()

    expect(screen.getByText('test ok')).toBeTruthy()
  })

  it('saves an edited address and leaves the name as it was', async () => {
    await listed()

    await fireEvent.click(button('Edit'))
    expect(nameField().disabled).toBe(true)
    await fireEvent.input(addressField(), { target: { value: '{{secret.other_hook}}' } })
    await fireEvent.click(button('Save'))

    await waitFor(() => expect(fake.callsTo('DestinationsService.Save')).toHaveLength(1))
    const rows = fake.callsTo('DestinationsService.Save')[0][1] as { name: string; url: string }[]
    expect(rows).toEqual([expect.objectContaining({ name: 'team-chat', url: '{{secret.other_hook}}' })])
  })

  it('asks for what the kind needs: a request to send for a request kind, no address', async () => {
    fake.answer('DestinationsService.State', () => view([{ ...team, kind: 'request', url: '', request: 'orders/create' }]))
    await listed()

    await fireEvent.click(button('Edit'))

    await waitFor(() => expect(screen.getByText('Request to send')).toBeTruthy())
    expect(screen.queryByText('Webhook address')).toBeNull()
    expect(screen.queryByText('Severity of a failure')).toBeNull()
  })

  it('shows a warning Go gave about a credential written out in the file', async () => {
    fake.answer('DestinationsService.State', () => view([{ ...team, url: 'https://hooks.example/fake-token', note: 'This address is a credential and would be committed with the collection.' }]))

    render(DestinationsScreen)

    await waitFor(() => expect(screen.getByRole('note').textContent).toContain('credential'))
  })
})
