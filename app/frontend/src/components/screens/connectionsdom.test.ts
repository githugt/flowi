// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import AboutScreen from './AboutScreen.svelte'
import ConnectionsScreen from './ConnectionsScreen.svelte'
import TracingScreen from './TracingScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(() => {
  fake.reset()
  ui.dialog = null
  ui.toasts = []
  app.tree = null
})
afterEach(cleanup)

const connection = (name: string, url: string, uses: string[] = []) => ({ name, url, auth: '', description: '', uses })
const scopes = (connections = [connection('shop', 'https://shop.test', ['orders/list'])]) => ({
  scopes: [{ scope: 'workspace', label: 'Every collection', connections, auths: ['token'] }],
})

describe('the Connections screen', () => {
  async function shown(view = scopes()) {
    fake.answer('ConnectionsService.State', () => view)
    fake.answer('ConnectionsService.Save', () => false)
    render(ConnectionsScreen)
    await screen.findByRole('button', { name: 'Add connection' })
  }

  it('lists each connection with its address and how many requests use it', async () => {
    await shown()

    await screen.findByText('shop')
    expect(screen.getByText('https://shop.test')).toBeTruthy()
    expect(screen.getByText('Used by 1 request')).toBeTruthy()
  })

  it('says there is none yet when there is none', async () => {
    await shown(scopes([]))

    expect(await screen.findByText('No connections yet')).toBeTruthy()
  })

  it('adds a connection once both a name and an address are typed', async () => {
    await shown(scopes([]))
    const add = screen.getByRole('button', { name: 'Add connection' }) as HTMLButtonElement
    expect(add.disabled).toBe(true)

    await fireEvent.input(screen.getByPlaceholderText('shop'), { target: { value: 'billing' } })
    await fireEvent.input(screen.getByPlaceholderText(/api\.example\.com/), { target: { value: 'https://billing.test' } })
    await fireEvent.click(add)

    await waitFor(() => expect(fake.called('ConnectionsService.Save')).toBe(true))
    const [scope, rows, drop] = fake.callsTo('ConnectionsService.Save')[0] as [string, { name: string; url: string }[], boolean]
    expect([scope, drop, rows.map((r) => `${r.name} ${r.url}`)]).toEqual(['workspace', false, ['billing https://billing.test']])
  })

  it('refuses a name already taken, and says so', async () => {
    await shown()
    await screen.findByText('shop')

    await fireEvent.input(screen.getByPlaceholderText('shop'), { target: { value: 'shop' } })
    await fireEvent.input(screen.getByPlaceholderText(/api\.example\.com/), { target: { value: 'https://other.test' } })
    await fireEvent.click(screen.getByRole('button', { name: 'Add connection' }))

    expect(fake.called('ConnectionsService.Save')).toBe(false)
    expect(ui.toasts.at(-1)?.text).toBe('There is already a connection called shop here.')
  })

  it('asks before deleting one, naming the requests that use it', async () => {
    await shown()
    await screen.findByText('shop')

    await fireEvent.click(screen.getByRole('button', { name: 'Delete…' }))

    expect(fake.called('ConnectionsService.Save')).toBe(false)
    expect(ui.dialog).toMatchObject({ title: 'Delete connection' })
    expect(JSON.stringify(ui.dialog)).toContain('orders/list')
  })

  it('opens one for editing and saves what was typed', async () => {
    await shown()
    await screen.findByText('shop')

    await fireEvent.click(screen.getByRole('button', { name: 'Edit' }))
    await fireEvent.input(screen.getByDisplayValue('https://shop.test'), { target: { value: 'https://shop2.test' } })
    expect(screen.getByText('Unsaved changes')).toBeTruthy()
    await fireEvent.click(screen.getByRole('button', { name: 'Save' }))

    await waitFor(() => expect(fake.called('ConnectionsService.Save')).toBe(true))
    expect((fake.callsTo('ConnectionsService.Save')[0]![1] as { url: string }[])[0]!.url).toBe('https://shop2.test')
  })
})

const tracing = (over: object = {}) => ({
  endpoint: 'http://localhost:4318', headerNames: ['Authorization'], propagate: false, running: true,
  sent: 4, failed: 1, dropped: 0, lastError: 'connection refused', test: { state: '', message: '' }, ...over,
})

describe('the Tracing screen', () => {
  async function shown(view = tracing()) {
    fake.answer('TracingService.State', () => view)
    fake.answer('TracingService.Save', () => undefined)
    render(TracingScreen)
    await screen.findByRole('heading', { name: 'Tracing' })
  }

  it('shows that traces are sent, the counts, the last failure and header names without their values', async () => {
    await shown()

    expect(screen.getByText('Sending traces')).toBeTruthy()
    expect(screen.getByText(/4 sent · 1 failed/)).toBeTruthy()
    expect(screen.getByText('The last export failed: connection refused')).toBeTruthy()
    expect(screen.getByText('••••')).toBeTruthy()
    expect((screen.getByRole('textbox', { name: 'New headers' }) as HTMLTextAreaElement).value).toBe('')
  })

  it('saves only once something changed, with each header on its own line', async () => {
    await shown()
    const save = screen.getByRole('button', { name: 'Save' }) as HTMLButtonElement
    expect(save.disabled).toBe(true)

    await fireEvent.input(screen.getByRole('textbox', { name: 'New headers' }), { target: { value: 'x-team=a\n\n x-env=b ' } })
    await fireEvent.click(save)

    expect(fake.callsTo('TracingService.Save')[0]).toEqual(['http://localhost:4318', ['x-team=a', 'x-env=b'], false])
  })

  it('cannot send a test trace until an address is saved, and says it is off', async () => {
    await shown(tracing({ endpoint: '', running: false, headerNames: [] }))

    expect(screen.getByText('Off')).toBeTruthy()
    expect((screen.getByRole('button', { name: 'Send test trace' }) as HTMLButtonElement).disabled).toBe(true)
  })
})

describe('the About screen', () => {
  it('shows the version and copies the diagnostics Go wrote', async () => {
    fake.answer('WelcomeService.State', () => ({ version: '9.9.9' }))
    fake.answer('SystemService.Diagnostics', () => 'flowi 9.9.9 linux')
    render(AboutScreen)

    await screen.findByText('Version 9.9.9')
    await fireEvent.click(screen.getByRole('button', { name: 'Copy diagnostics' }))

    await waitFor(() => expect(fake.copied).toEqual(['flowi 9.9.9 linux']))
    expect((screen.getByRole('button', { name: 'Open workspace folder' }) as HTMLButtonElement).disabled).toBe(true)
  })

  it('opens the source repository in the system browser, not in the window', async () => {
    fake.answer('WelcomeService.State', () => ({ version: '1' }))
    render(AboutScreen)

    await fireEvent.click(screen.getByRole('link', { name: 'https://github.com/githugt/flowi' }))

    await waitFor(() => expect(fake.opened).toEqual(['https://github.com/githugt/flowi']))
  })
})
