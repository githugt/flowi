// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { app } from '$lib/app/app.svelte'
import { fake } from '$lib/testing/fakewails'
import type { SettingView, SettingsView } from '$lib/app/types'
import SettingsScreen from './SettingsScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The Settings screen over a fake Go: the page renders what Go says, writes each change through SettingsService, shows
// a refused value next to its field, and says which safety choices are weaker than the built-in ones.

const field = (name: string, value: string, patch: Partial<SettingView> = {}): SettingView => ({ name, description: `About ${name}.`, kind: 'string', value, source: 'default', userSet: false, ...patch }) as SettingView
const view = (fields: SettingView[]): SettingsView => ({ groups: [{ name: 'All', fields }], appearance: {} } as unknown as SettingsView)

const SECURITY = [
  field('ui.snippet_exclude_secrets', 'true', { kind: 'bool' }),
  field('secrets.host_check', 'block', { kind: 'enum', enum: ['block', 'warn', 'off'] }),
]

function show(fields: SettingView[], tab = 'Security') {
  localStorage.setItem('flowi.settings.tab', tab)
  app.settings = view(fields)
  return render(SettingsScreen)
}

beforeEach(() => {
  fake.reset()
  localStorage.clear()
  app.settings = null
})
afterEach(cleanup)

describe('the Settings screen: layout', () => {
  it('Given the settings When it opens Then the sections are tabs and the remembered one is in front', async () => {
    show(SECURITY, 'Security')

    const tabs = await screen.findByRole('tablist', { name: 'Settings sections' })
    expect(tabs.querySelectorAll('[role="tab"]').length).toBeGreaterThanOrEqual(8)
    expect(screen.getByRole('tab', { name: /^Security/ }).getAttribute('aria-selected')).toBe('true')
    expect(screen.getByRole('heading', { name: 'Security' })).toBeTruthy()
  })

  it('Given another tab When it is picked Then that section shows and the choice is remembered', async () => {
    show([...SECURITY, field('http.timeout', '30s', { kind: 'duration' })], 'Security')
    await screen.findByRole('heading', { name: 'Security' })

    await fireEvent.click(screen.getByRole('tab', { name: /^Network/ }))

    await screen.findByRole('heading', { name: 'Network' })
    expect(localStorage.getItem('flowi.settings.tab')).toBe('Network')
  })

  it('Given a search When it is typed Then settings of every section that match show, and nothing matching says so', async () => {
    show([...SECURITY, field('http.timeout', '30s', { kind: 'duration' })])
    await screen.findByRole('heading', { name: 'Security' })

    await fireEvent.input(screen.getByLabelText('Search settings'), { target: { value: 'timeout' } })

    await screen.findByRole('heading', { name: 'Network' })
    expect(screen.queryByRole('heading', { name: 'Security' })).toBeNull()
    await fireEvent.input(screen.getByLabelText('Search settings'), { target: { value: 'zzzz-nothing' } })
    await waitFor(() => expect(screen.queryByRole('heading', { name: 'Network' })).toBeNull())
  })

  it('Given a changed setting When the screen shows Then Modified filters to it', async () => {
    show([SECURITY[0], field('secrets.host_check', 'warn', { kind: 'enum', enum: ['block', 'warn', 'off'], userSet: true })])
    await screen.findByRole('heading', { name: 'Security' })

    await fireEvent.click(screen.getByRole('button', { name: 'Modified (1)' }))

    expect(screen.getByRole('button', { name: 'Modified (1)' }).getAttribute('aria-pressed')).toBe('true')
    expect(screen.getAllByText('Reset').length).toBe(1)
  })
})

describe('the Settings screen: changing a setting', () => {
  it('Given a switch When it is toggled Then Go gets the new value as text', async () => {
    fake.answer('SettingsService.Set', () => undefined)
    show(SECURITY)

    const toggle = await screen.findByRole('switch', { name: 'Leave secrets out of code snippets' })
    expect(toggle.getAttribute('aria-checked')).toBe('true')

    await fireEvent.click(toggle)

    expect(fake.callsTo('SettingsService.Set')).toEqual([['ui.snippet_exclude_secrets', 'false']])
  })

  it('Given a changed setting When Reset is pressed Then Go resets that one', async () => {
    fake.answer('SettingsService.Reset', () => undefined)
    show([field('secrets.host_check', 'warn', { kind: 'enum', enum: ['block', 'warn', 'off'], userSet: true })])

    await fireEvent.click(await screen.findByRole('button', { name: 'Reset' }))

    expect(fake.callsTo('SettingsService.Reset')).toEqual([['secrets.host_check']])
  })

  it('Given a text setting When it is typed and Enter is pressed Then Go gets the text once; an unchanged text is not sent', async () => {
    fake.answer('SettingsService.Set', () => undefined)
    show([field('http.user_agent', 'flowi', { kind: 'string' })], 'Network')
    const box = (await screen.findByLabelText('User agent')) as HTMLInputElement

    await fireEvent.blur(box)
    expect(fake.callsTo('SettingsService.Set')).toHaveLength(0)
    await fireEvent.input(box, { target: { value: 'flowi-test' } })
    await fireEvent.keyDown(box, { key: 'Enter' })

    expect(fake.callsTo('SettingsService.Set')).toEqual([['http.user_agent', 'flowi-test']])
  })

  it('Given a text setting When it is typed and the field loses focus Then Go gets the text', async () => {
    fake.answer('SettingsService.Set', () => undefined)
    show([field('http.user_agent', 'flowi', { kind: 'string' })], 'Network')
    const box = (await screen.findByLabelText('User agent')) as HTMLInputElement

    await fireEvent.input(box, { target: { value: 'flowi-test' } })
    await fireEvent.blur(box)

    expect(fake.callsTo('SettingsService.Set')).toEqual([['http.user_agent', 'flowi-test']])
  })

  it('Given Go refused a value When the screen shows it Then the problem is an alert tied to the field', async () => {
    show([field('http.timeout', 'banana', { kind: 'duration', problem: 'not a duration: "banana"' })], 'Network')

    const alert = await screen.findByRole('alert')
    const box = screen.getByLabelText('Timeout') as HTMLInputElement
    expect(alert.textContent).toBe('not a duration: "banana"')
    expect(box.getAttribute('aria-invalid')).toBe('true')
    expect(box.getAttribute('aria-describedby')).toBe(alert.id)
  })
})

describe('the Settings screen: security', () => {
  it('Given a weaker choice When the posture shows Then it is flagged and Fix puts back the safe value', async () => {
    fake.answer('SettingsService.Set', () => undefined)
    show([field('ui.snippet_exclude_secrets', 'false', { kind: 'bool', userSet: true }), SECURITY[1]])

    const posture = await screen.findByRole('list', { name: 'Security posture' })
    expect(posture.textContent).toContain('Code snippets include real secrets')
    expect(posture.textContent).toContain('A request that would send a secret to an untrusted host is stopped')
    await fireEvent.click(screen.getByRole('button', { name: 'Fix' }))

    expect(fake.callsTo('SettingsService.Set')).toEqual([['ui.snippet_exclude_secrets', 'true']])
  })

  it('Given several weaker choices When Reset to safe defaults is pressed Then every one is put back', async () => {
    fake.answer('SettingsService.Set', () => undefined)
    show([field('ui.snippet_exclude_secrets', 'false', { kind: 'bool' }), field('secrets.host_check', 'off', { kind: 'enum', enum: ['block', 'warn', 'off'] }), field('http.redirect_credentials', 'keep', { kind: 'enum', enum: ['strip', 'keep'] })])

    await fireEvent.click(await screen.findByRole('button', { name: 'Reset to safe defaults' }))

    expect(fake.callsTo('SettingsService.Set')).toEqual([['ui.snippet_exclude_secrets', 'true'], ['secrets.host_check', 'block'], ['http.redirect_credentials', 'strip']])
  })

  it('Given every choice is safe When the posture shows Then nothing offers a fix', async () => {
    show(SECURITY)

    await screen.findByRole('list', { name: 'Security posture' })
    expect(screen.queryByRole('button', { name: 'Fix' })).toBeNull()
    expect(screen.queryByRole('button', { name: 'Reset to safe defaults' })).toBeNull()
  })
})
