// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'
import { fake } from '$lib/testing/fakewails'
import WelcomeScreen from './WelcomeScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The first-launch screen over a fake Go: a first request needs no collection, a pasted curl command with a credential
// says what it left out, and each step of "Get started" reads the workspace.

const tree = (patch: Record<string, unknown> = {}) => ({ name: 'Demo', folder: '', roots: [], environments: [], envColours: {}, protected: [], selected: '', ...patch })

beforeEach(() => {
  fake.reset()
  ui.toasts = []
  // The opening film plays once per session; mark it as played so the screen is simply there.
  sessionStorage.setItem('flowi.intro.played', '1')
  app.tabs = []
  app.tree = tree()
  fake.answer('WelcomeService.State', () => ({ version: '1.2.3', whatsNew: '' }))
})
afterEach(cleanup)

describe('the Welcome screen', () => {
  it('Given a new workspace When it opens Then it greets, shows the version and says nothing is done yet', async () => {
    render(WelcomeScreen)

    await screen.findByText('Version 1.2.3 · your requests and flows stay on this machine')
    expect(screen.getByRole('heading', { name: 'Welcome to Flowi' })).toBeTruthy()
    expect(screen.getByText(/^0 of \d+$/)).toBeTruthy()
  })

  it('Given a collection with an environment chosen When it opens Then the first steps are marked done', async () => {
    app.tree = tree({ roots: [{ id: 'c:C1', kind: 'collection', label: 'Shop', children: [{ id: 'r:C1:R1', kind: 'request', label: 'List orders' }] }], environments: ['staging'], selected: 'staging' })

    render(WelcomeScreen)

    await waitFor(() => expect(screen.getByText(/^[1-9] of \d+$/)).toBeTruthy())
    expect(screen.getByRole('button', { name: 'Open List orders' })).toBeTruthy()
  })

  it('Given a collection but no environment When it opens Then New environment is offered; with no collection it is off', async () => {
    render(WelcomeScreen)
    const without = (await screen.findByRole('button', { name: 'New environment…' })) as HTMLButtonElement
    expect(without.disabled).toBe(true)
    cleanup()
    app.tree = tree({ roots: [{ id: 'c:C1', kind: 'collection', label: 'Shop', children: [] }] })

    render(WelcomeScreen)

    const withOne = (await screen.findByRole('button', { name: 'New environment…' })) as HTMLButtonElement
    expect(withOne.disabled).toBe(false)
  })

  it('Given Go to Home and Import an API When they are pressed Then those screens open', async () => {
    render(WelcomeScreen)

    await fireEvent.click(await screen.findByRole('button', { name: 'Go to Home' }))
    expect(app.tabs.some((t) => t.node === 'screen:home')).toBe(true)
    await fireEvent.click(screen.getByRole('button', { name: /Import an API/ }))
    expect(app.tabs.some((t) => t.node === 'screen:import')).toBe(true)
  })

  it('Given what is new When Go has it Then it is folded below, and absent when Go has none', async () => {
    render(WelcomeScreen)
    await screen.findByText(/^Version/)
    expect(screen.queryByText("What's new in this version")).toBeNull()
    cleanup()
    fake.answer('WelcomeService.State', () => ({ version: '1.2.3', whatsNew: 'Faster runs' }))

    render(WelcomeScreen)

    await screen.findByText("What's new in this version")
  })
})

describe('the Welcome screen: the first request', () => {
  it('Given an address typed When Enter is pressed Then a try-out request is made from it and the box empties', async () => {
    fake.answer('WorkspaceService.NewScratchFrom', () => [])
    render(WelcomeScreen)
    const box = (await screen.findByLabelText('Send your first request')) as HTMLInputElement

    await fireEvent.input(box, { target: { value: 'https://api.example.test/orders' } })
    await fireEvent.keyDown(box, { key: 'Enter' })

    await waitFor(() => expect(fake.callsTo('WorkspaceService.NewScratchFrom')).toEqual([['url', 'https://api.example.test/orders']]))
    await waitFor(() => expect(box.value).toBe(''))
  })

  it('Given nothing typed When New request is pressed Then an empty try-out request opens', async () => {
    fake.answer('WorkspaceService.NewScratchRequest', () => undefined)
    render(WelcomeScreen)

    await fireEvent.click(await screen.findByRole('button', { name: 'New request' }))

    expect(fake.callsTo('WorkspaceService.NewScratchRequest')).toHaveLength(1)
    expect(fake.callsTo('WorkspaceService.NewScratchFrom')).toHaveLength(0)
  })

  it('Given text that is not an address When Enter is pressed Then nothing is made from it', async () => {
    render(WelcomeScreen)
    const box = (await screen.findByLabelText('Send your first request')) as HTMLInputElement

    await fireEvent.input(box, { target: { value: 'just some words' } })
    await fireEvent.keyDown(box, { key: 'Enter' })

    expect(fake.callsTo('WorkspaceService.NewScratchFrom')).toHaveLength(0)
    expect(box.value).toBe('just some words')
  })

  it('Given a curl command with a credential When it is made a request Then a toast names the secret that was left out, not its value', async () => {
    fake.answer('WorkspaceService.NewScratchFrom', () => ['token'])
    render(WelcomeScreen)
    const box = (await screen.findByLabelText('Send your first request')) as HTMLInputElement

    await fireEvent.input(box, { target: { value: "curl -H 'Authorization: Bearer pw-1234567' https://api.example.test/orders" } })
    await fireEvent.keyDown(box, { key: 'Enter' })

    await waitFor(() => expect(ui.toasts.map((t) => t.text)).toContain('A credential in the text was left out. Set token in Secrets.'))
    expect(ui.toasts.some((t) => t.text.includes('pw-1234567'))).toBe(false)
  })

  it('Given Go cannot make the request When Enter is pressed Then the failure is shown and what was typed stays', async () => {
    fake.answer('WorkspaceService.NewScratchFrom', () => Promise.reject(new Error('the Scratch is read-only')))
    render(WelcomeScreen)
    const box = (await screen.findByLabelText('Send your first request')) as HTMLInputElement

    await fireEvent.input(box, { target: { value: 'https://api.example.test/orders' } })
    await fireEvent.keyDown(box, { key: 'Enter' })

    await waitFor(() => expect(ui.toasts.some((t) => t.level === 'error' && t.text.includes('the Scratch is read-only'))).toBe(true))
    expect(box.value).toBe('https://api.example.test/orders')
  })
})

describe('the Welcome screen: its opening film', () => {
  // Before: a scroll did nothing while it played, and a click cut to the screen with no icon going up.
  it('Given the film is playing When the wheel turns Then it goes and the icon flies to its place once', async () => {
    sessionStorage.removeItem('flowi.intro.played')
    URL.createObjectURL ??= () => 'blob:film'
    const flight = vi.fn()
    HTMLElement.prototype.animate = flight
    const { container } = render(WelcomeScreen)
    await screen.findByRole('button', { name: 'Skip' })

    await fireEvent.wheel(window, { deltaY: 40 })
    await fireEvent.wheel(window, { deltaY: 40 })

    await waitFor(() => expect(screen.queryByRole('button', { name: 'Skip' })).toBeNull())
    expect(flight).toHaveBeenCalledTimes(1)
    expect(container.querySelector('.col')?.classList.contains('arriving')).toBe(true)
  })
})
