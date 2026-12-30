// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import Announcements from './Announcements.svelte'
import ShortcutsDialog from './ShortcutsDialog.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(() => fake.reset())
afterEach(cleanup)

describe('the announcements banner', () => {
  const item = (patch: Record<string, unknown> = {}) => ({ id: 'a1', title: 'Version 2 is out', body: 'It runs flows faster.', url: 'https://example.test/news', level: 'info', ...patch })

  it('Given no announcement When the window opens Then nothing is drawn', async () => {
    fake.answer('WelcomeService.State', () => ({ announcements: [] }))

    const { container } = render(Announcements)

    await waitFor(() => expect(fake.called('WelcomeService.State')).toBe(true))
    expect(container.textContent?.trim()).toBe('')
  })

  it('Given several announcements When it opens Then only the first shows, as a status', async () => {
    fake.answer('WelcomeService.State', () => ({ announcements: [item(), item({ id: 'a2', title: 'Second one' })] }))

    render(Announcements)

    await screen.findByText('Version 2 is out')
    expect(screen.queryByText('Second one')).toBeNull()
    expect(screen.getByRole('status').textContent).toContain('It runs flows faster.')
  })

  it('Given a warning announcement When Got it is pressed Then that announcement is dismissed', async () => {
    fake.answer('WelcomeService.State', () => ({ announcements: [item({ level: 'warning' })] }))
    render(Announcements)

    await fireEvent.click(await screen.findByRole('button', { name: 'Got it' }))

    expect(fake.callsTo('WelcomeService.Dismiss')).toEqual([['a1']])
  })

  it('Given Turn off announcements When it is pressed Then Go is told to stop them', async () => {
    fake.answer('WelcomeService.State', () => ({ announcements: [item()] }))
    render(Announcements)

    await fireEvent.click(await screen.findByRole('button', { name: 'Turn off announcements' }))

    expect(fake.called('WelcomeService.TurnOffAnnouncements')).toBe(true)
  })

  it('Given a web link When Read more is pressed Then it opens in the system browser', async () => {
    fake.answer('WelcomeService.State', () => ({ announcements: [item()] }))
    render(Announcements)

    await fireEvent.click(await screen.findByRole('button', { name: 'Read more' }))

    expect(fake.opened).toEqual(['https://example.test/news'])
  })

  it('Given a link that is not a web address When it shows Then there is no Read more and nothing opens', async () => {
    // A feed is outside input: file: and custom handlers must not reach the system.
    fake.answer('WelcomeService.State', () => ({ announcements: [item({ url: 'file:///etc/passwd' })] }))
    render(Announcements)

    await screen.findByText('Version 2 is out')
    await fireEvent.click(screen.getByRole('button', { name: 'Read more' }))

    expect(fake.opened).toEqual([])
  })

  it('Given Go sends a new list When the event comes Then the banner follows it', async () => {
    fake.answer('WelcomeService.State', () => ({ announcements: [item()] }))
    render(Announcements)
    await screen.findByText('Version 2 is out')

    fake.emit('welcome', { announcements: [] })

    await waitFor(() => expect(screen.queryByText('Version 2 is out')).toBeNull())
  })
})

describe('the keyboard shortcuts sheet', () => {
  it('Given the sheet When it opens Then it is a named dialog with the window keys in groups and a Close button', async () => {
    const onclose = vi.fn()
    render(ShortcutsDialog, { onclose })

    expect(await screen.findByRole('dialog', { name: 'Keyboard shortcuts' })).toBeTruthy()
    expect(screen.getAllByRole('heading', { level: 4 }).length).toBeGreaterThan(1)
    expect(screen.getAllByRole('listitem').length).toBeGreaterThan(10)
    await fireEvent.click(screen.getByRole('button', { name: 'Close' }))
    expect(onclose).toHaveBeenCalledTimes(1)
  })

  it('Given a word typed When it matches Then only the lines with it stay, and a word that matches nothing says so', async () => {
    render(ShortcutsDialog, { onclose: () => {} })
    const field = (await screen.findByLabelText('Search the shortcuts')) as HTMLInputElement
    const all = screen.getAllByRole('listitem').length

    await fireEvent.input(field, { target: { value: 'save' } })

    await waitFor(() => expect(screen.getAllByRole('listitem').length).toBeLessThan(all))
    expect(screen.getAllByRole('listitem').every((li) => /save/i.test(li.textContent ?? ''))).toBe(true)
    await fireEvent.input(field, { target: { value: 'zzqqxx' } })
    await screen.findByText('No shortcut matches “zzqqxx”.')
    expect(screen.queryAllByRole('listitem')).toHaveLength(0)
  })

  it('Given Escape When it is pressed Then the sheet closes', async () => {
    const onclose = vi.fn()
    render(ShortcutsDialog, { onclose })
    const dialog = await screen.findByRole('dialog', { name: 'Keyboard shortcuts' })

    await fireEvent.keyDown(dialog, { key: 'Escape' })

    expect(onclose).toHaveBeenCalledTimes(1)
  })
})
