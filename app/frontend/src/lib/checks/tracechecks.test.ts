import { describe, expect, it } from 'vitest'
import { assertionResults, traceResults, traceVerdictWord } from './tracechecks'
import { sectionConfigured, sectionCounts } from '$lib/request/tabcounts'
import section from '../../components/request/TraceChecksSection.svelte?raw'
import results from '../../components/response/TraceResults.svelte?raw'
import editor from '../../components/request/RequestEditor.svelte?raw'
import panel from '../../components/response/ResultsPanel.svelte?raw'
import type { RequestView } from '$lib/app/types'

const lines = [
  { line: 'status == 200', verdict: 'passed', note: '' },
  { line: 'trace: span "POST /orders" duration <= 300ms', verdict: 'failed', note: 'took 412ms' },
  { line: 'trace: no span has error status', verdict: 'error', note: 'trace.url is not set' },
]

describe('trace check results', () => {
  it('Given a send with both kinds of check Then trace results are told apart from assertions', () => {
    expect(traceResults(lines).map((r) => r.verdict)).toEqual(['failed', 'error'])
    expect(assertionResults(lines).map((r) => r.line)).toEqual(['status == 200'])
  })
  it('Given no results Then there are none of either kind', () => {
    expect(traceResults(undefined)).toEqual([])
    expect(assertionResults(null)).toEqual([])
  })
  it('Given a check that could not be judged Then it is not called failed', () => {
    expect(traceVerdictWord('failed')).toBe('Failed')
    expect(traceVerdictWord('error')).toBe('Could not be checked')
  })
})

describe('the Trace section', () => {
  it('Given a request with trace checks Then its tab counts them and shows the dot', () => {
    const view = { current: { Trace: [{ Span: 'a' }, { Span: 'b' }], Query: [], Headers: [], Variables: [], Extract: [], Assert: [] }, hookChain: [] } as unknown as RequestView
    expect(sectionCounts(view).Trace).toBe(2)
    expect(sectionConfigured(view, 'Trace')).toBe(true)
  })
  // Which kinds of request list the section is decided in Go (vm.Sections, requestrules_test.go).
  it('Given the editor Then it mounts the new component', () => {
    expect(editor).toContain('<TraceChecksSection')
  })
  it('Given the form Then it reads and writes through Go and points to Settings when no backend is set', () => {
    expect(section).toContain('RequestService.TraceChecks(node)')
    expect(section).toContain('RequestService.SetTraceChecks(node, rows)')
    expect(section).toContain("app.onMenu('settings')")
  })
  it('Given the results panel Then trace results show under the assertions', () => {
    expect(panel).toContain('<TraceResults results={r?.checkResults} />')
    expect(results).toContain('Trace checks')
  })
})
