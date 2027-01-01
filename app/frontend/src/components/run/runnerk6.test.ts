// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/svelte'
import { afterEach, describe, expect, it, vi } from 'vitest'
import RunnerK6 from './RunnerK6.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

afterEach(cleanup)

describe('the k6 script dialog', () => {
  it('shows two things the script leaves out that are worded the same', () => {
    // Before: the lines were told apart by their text, so two alike stopped the dialog from being drawn.
    render(RunnerK6, { k6: { file: 'a.js', script: '//', envVars: [], unsupported: ['a wait is left out', 'a wait is left out'] } as never, onclose: () => {} })

    expect(screen.getAllByText('a wait is left out')).toHaveLength(2)
  })
})
