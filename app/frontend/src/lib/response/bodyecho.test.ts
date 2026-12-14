import { beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

const view = (json: string, text: string, bodyKept?: 'json' | 'text') => ({ node: 'r:1', bodyKept, current: { Body: { JSON: json, Text: text } } })

describe('body echo', () => {
  beforeEach(() => {
    fake.reset()
    vi.resetModules()
  })

  // Before: the echo of each keystroke carried the whole body, and the editor took it as the new value.
  it('completes the echo of an edit with the text last sent', async () => {
    const { setBodyText, keepBody } = await import('./bodyecho')
    setBodyText('r:1', '{"a":1}')

    const got = keepBody(view('', '', 'json'), view('{"old":true}', ''))

    expect(got.current.Body.JSON).toBe('{"a":1}')
    expect(fake.called('RequestService.SetBodyText', 'r:1', '{"a":1}')).toBe(true)
  })

  it('uses the newest text when the window typed on before the echo came', async () => {
    const { setBodyText, keepBody } = await import('./bodyecho')
    setBodyText('r:1', 'a')
    setBodyText('r:1', 'ab')

    const got = keepBody(view('', '', 'text'), undefined)

    expect(got.current.Body.Text).toBe('ab')
  })

  it('leaves every other view as Go sent it, undo and revert included', async () => {
    const { setBodyText, keepBody } = await import('./bodyecho')
    setBodyText('r:1', 'typed')

    const got = keepBody(view('{"saved":1}', ''), undefined)

    expect(got.current.Body.JSON).toBe('{"saved":1}')
  })

  it('falls back to the text it holds when this window sent none', async () => {
    const { keepBody } = await import('./bodyecho')

    const got = keepBody(view('', '', 'json'), view('{"held":1}', ''))

    expect(got.current.Body.JSON).toBe('{"held":1}')
  })

  it('forgets a closed request', async () => {
    const { setBodyText, forgetBodyText, keepBody } = await import('./bodyecho')
    setBodyText('r:1', 'gone')
    forgetBodyText('r:1')

    const got = keepBody(view('', '', 'text'), undefined)

    expect(got.current.Body.Text).toBe('')
  })
})
