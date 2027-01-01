// @vitest-environment happy-dom
import { describe, expect, it, vi } from 'vitest'
import { fireEvent, render, waitFor } from '@testing-library/svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

import TrafficLog from './TrafficLog.svelte'
import type { TrafficRow } from '$lib/run/traffic'

const call = (seq: number, path: string): TrafficRow => ({
  seq, at: '10:00:00', method: 'GET', path, status: 200, match: 'saved', request: '', version: '', example: '', source: '', sourceNote: '', synthesized: false, delay: '', duration: '1ms', remote: '',
}) as TrafficRow

describe('the replayer log while a call is open', () => {
  // Before: every call that arrived pushed the one being read down the list.
  it('holds the list, counts what arrived, and shows it when asked', async () => {
    const page = render(TrafficLog, { rows: [call(1, '/first')] })
    await fireEvent.click(page.getByText('/first').closest('button')!)

    await page.rerender({ rows: [call(2, '/second'), call(1, '/first')] })
    const heldBack = page.queryByText('/second')
    await fireEvent.click(page.getByText('1 new call'))

    expect(heldBack).toBeNull()
    expect(page.getByText('/second')).toBeTruthy()
  })

  // Before: only a clicked call held the list, so one being read under the pointer still moved.
  it('holds the list while the pointer rests on a call', async () => {
    const page = render(TrafficLog, { rows: [call(1, '/first')] })
    await fireEvent.pointerMove(page.getByText('/first').closest('[data-row]')!, { pointerType: 'mouse' })
    await waitFor(() => expect(page.getByText('/first').closest('button')!.getAttribute('aria-expanded')).toBe('true'))

    await page.rerender({ rows: [call(2, '/second'), call(1, '/first')] })

    expect(page.queryByText('/second')).toBeNull()
    expect(page.getByText('1 new call')).toBeTruthy()
  })
})
