// @vitest-environment happy-dom
import { cleanup, render, screen } from '@testing-library/svelte'
import { afterEach, describe, expect, it } from 'vitest'
import TraceResults from './TraceResults.svelte'

afterEach(cleanup)

describe('the trace check results', () => {
  it('Given the same trace check written twice When the results show Then both rows are drawn', () => {
    // Before: the rows were keyed by the check's text, so a check written twice gave two equal keys and the response
    // pane failed to display.
    const line = 'trace: span("*") no_errors'
    const results = [{ line, verdict: 'passed', note: '' }, { line, verdict: 'passed', note: '' }]

    render(TraceResults, { results })

    expect(screen.getAllByText(line)).toHaveLength(2)
  })
})
