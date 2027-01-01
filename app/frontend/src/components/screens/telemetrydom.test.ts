// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen, waitFor } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import TelemetryScreen from './TelemetryScreen.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The usage-reporting screen over a fake Go. It is a consent screen: it says what each level sends, shows the exact
// payload before anything is chosen, and the level in force is the one that is marked.

const view = (level = 'off', patch: Record<string, unknown> = {}) => ({
  explanation: 'Flowi can report anonymous usage.',
  level,
  previews: { off: '', minimal: '{"app":"flowi","version":"1.0.0"}', full: '{"app":"flowi","command":"run"}' },
  ...patch,
})

beforeEach(() => {
  fake.reset()
  fake.answer('WelcomeService.Telemetry', () => view())
})
afterEach(cleanup)

describe('the usage reporting screen', () => {
  it('Given the default When it opens Then Off is the level marked and the other two are not', async () => {
    render(TelemetryScreen)

    const group = await screen.findByRole('radiogroup', { name: 'Usage reporting level' })
    const radios = [...group.querySelectorAll('[role="radio"]')]
    expect(radios.map((r) => [r.textContent?.includes('Off'), r.getAttribute('aria-checked')])).toEqual([[true, 'true'], [false, 'false'], [false, 'false']])
    expect(screen.getByText('Nothing is sent. This is the default.')).toBeTruthy()
    // Before: the page printed the command line's explanation, raw markdown and commands to type included.
    expect(screen.getByText(/Off unless you turn it on/)).toBeTruthy()
    expect(screen.queryByText('Flowi can report anonymous usage.')).toBeNull()
  })

  it('Given a level When it is pressed Then Go is told that level and no other', async () => {
    fake.answer('WelcomeService.ChooseTelemetry', () => undefined)
    render(TelemetryScreen)

    await fireEvent.click(await screen.findByRole('radio', { name: /^Minimal/ }))

    expect(fake.callsTo('WelcomeService.ChooseTelemetry')).toEqual([['minimal']])
  })

  it('Given Go confirms a level When the event comes Then the mark moves to it', async () => {
    render(TelemetryScreen)
    await screen.findByRole('radio', { name: /^Full/ })

    fake.emit('telemetry', view('full'))

    await waitFor(() => expect(screen.getByRole('radio', { name: /^Full/ }).getAttribute('aria-checked')).toBe('true'))
    expect(screen.getByRole('radio', { name: /^Off/ }).getAttribute('aria-checked')).toBe('false')
  })

  it('Given a level When its payload is asked for Then the exact text is shown, and Off says Nothing', async () => {
    const { container } = render(TelemetryScreen)
    await screen.findByRole('radio', { name: /^Minimal/ })

    const text = container.textContent ?? ''

    expect(text).toContain('{"app":"flowi","version":"1.0.0"}')
    expect(text).toContain('{"app":"flowi","command":"run"}')
    expect(screen.getAllByText('Show exactly what is sent')).toHaveLength(3)
    expect(screen.getByText('Nothing.')).toBeTruthy()
  })

  it('Given Go could not keep the choice When the view says why Then the problem is shown', async () => {
    fake.answer('WelcomeService.Telemetry', () => view('off', { problem: 'could not write the settings file' }))

    render(TelemetryScreen)

    await screen.findByText('could not write the settings file')
  })

  it('Given Go has not answered yet When the screen opens Then nothing is drawn rather than a wrong level', () => {
    fake.answer('WelcomeService.Telemetry', () => new Promise(() => {}))

    const { container } = render(TelemetryScreen)

    expect(container.querySelector('[role="radio"]')).toBeNull()
  })
})
