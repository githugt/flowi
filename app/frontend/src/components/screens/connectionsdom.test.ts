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

const connection = (name: string, url: string, uses: string[] = []) => ({ name, url, auth: '', description: '', uses, kind: 'http', protocol: 'HTTP' })
const scopes = (connections = [connection('shop', 'https://shop.test', ['orders/list'])]) => ({
  scopes: [{ scope: 'workspace', label: 'Every collection', connections, auths: ['token'] }],
})

describe('the Connections screen', () => {
  async function shown(view = scopes()) {
    fake.answer('ConnectionsService.State', () => view)
    fake.answer('ConnectionsService.Save', () => false)
    fake.answer('ConnectionsService.Guess', () => ({ kind: 'http', protocol: 'HTTP', name: 'billing' }))
    render(ConnectionsScreen)
    await screen.findByRole('button', { name: 'Add' })
    await waitFor(() => expect(fake.called('ConnectionsService.State')).toBe(true))
  }
  const add = () => screen.getByRole('button', { name: 'Add' }) as HTMLButtonElement
  const paste = (address: string) => fireEvent.input(screen.getByLabelText('Address'), { target: { value: address } })
  const openShop = async () => {
    await screen.findByText('shop')
    await fireEvent.click(screen.getByRole('button', { name: 'Edit' }))
  }

  it('lists each connection with its protocol, its address and how many requests use it', async () => {
    await shown()

    await screen.findByText('shop')
    expect(screen.getByText('HTTP')).toBeTruthy()
    expect(screen.getByText('https://shop.test')).toBeTruthy()
    expect(screen.getByText('1 request')).toBeTruthy()
  })

  it('says there is none yet when there is none', async () => {
    await shown(scopes([]))

    expect(await screen.findByText('No connections yet')).toBeTruthy()
  })

  it('reads the protocol of a pasted address and suggests a name, then adds it', async () => {
    // Before: a name, an address and a place had to be filled in before anything said what the address was.
    await shown(scopes([]))
    expect(add().disabled).toBe(true)

    await paste('https://api.billing.test')
    await screen.findByText('detects HTTP')
    expect((screen.getByLabelText('Name') as HTMLInputElement).value).toBe('billing')
    await fireEvent.click(add())

    await waitFor(() => expect(fake.called('ConnectionsService.Save')).toBe(true))
    const [scope, rows, drop] = fake.callsTo('ConnectionsService.Save')[0] as [string, { name: string; url: string }[], boolean]
    expect([scope, drop, rows.map((r) => `${r.name} ${r.url}`)]).toEqual(['workspace', false, ['billing https://api.billing.test']])
  })

  it('refuses a name already taken, and says so', async () => {
    await shown()
    await screen.findByText('shop')

    await paste('https://other.test')
    await fireEvent.input(screen.getByLabelText('Name'), { target: { value: 'shop' } })
    await fireEvent.click(add())

    expect(fake.called('ConnectionsService.Save')).toBe(false)
    expect(ui.toasts.at(-1)?.text).toBe('There is already a connection called shop here.')
  })

  it('says which services answered after Check all', async () => {
    // Before: n/a. Nothing said whether a named service was there.
    fake.answer('ConnectionsService.Check', () => [{ scope: 'workspace', name: 'shop', state: 'down', detail: 'No connection to shop.test:443.' }])
    await shown()
    await screen.findByText('shop')

    await fireEvent.click(screen.getByRole('button', { name: 'Check all' }))

    expect((await screen.findByText('no answer')).closest('[title]')?.getAttribute('title')).toBe('No connection to shop.test:443.')
  })

  it('asks before deleting one, naming the requests that use it', async () => {
    await shown()
    await openShop()

    await fireEvent.click(screen.getByRole('button', { name: 'Delete…' }))

    expect(fake.called('ConnectionsService.Save')).toBe(false)
    expect(ui.dialog).toMatchObject({ title: 'Delete connection' })
    expect(JSON.stringify(ui.dialog)).toContain('orders/list')
  })

  it('opens one for editing and saves what was typed', async () => {
    await shown()
    await openShop()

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
    const save = screen.getByRole('button', { name: 'Save and switch on' }) as HTMLButtonElement
    expect(save.disabled).toBe(true)

    await fireEvent.input(screen.getByRole('textbox', { name: 'New headers' }), { target: { value: 'x-team=a\n\n x-env=b ' } })
    await fireEvent.click(save)

    expect(fake.callsTo('TracingService.Save')[0]).toEqual(['http://localhost:4318', ['x-team=a', 'x-env=b'], false])
  })

  it('fills in the address of the collector picked', async () => {
    // Before: the address had to be known and typed.
    await shown(tracing({ endpoint: '', running: false, headerNames: [] }))

    await fireEvent.click(screen.getByRole('button', { name: /Grafana Tempo/ }))
    await fireEvent.click(screen.getByRole('button', { name: 'Save and switch on' }))

    expect(fake.callsTo('TracingService.Save')[0]).toEqual(['http://tempo:4318', [], false])
  })

  it('tries the address typed before tracing is switched on', async () => {
    // Before: the test waited for the address to be saved.
    fake.answer('TracingService.Test', () => undefined)
    await shown(tracing({ endpoint: '', running: false, headerNames: [] }))

    await fireEvent.click(screen.getByRole('button', { name: /Grafana Tempo/ }))
    await fireEvent.click(screen.getByRole('button', { name: 'Send a test trace' }))

    expect(fake.callsTo('TracingService.Test')[0]).toEqual(['http://tempo:4318', []])
    expect(fake.callsTo('TracingService.Save')).toHaveLength(0)
  })

  it('cannot send a test trace without an address, and says it is off', async () => {
    await shown(tracing({ endpoint: '', running: false, headerNames: [] }))

    expect(screen.getByText('Off')).toBeTruthy()
    expect((screen.getByRole('button', { name: 'Send a test trace' }) as HTMLButtonElement).disabled).toBe(true)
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
