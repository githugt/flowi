// Trace checks: the `trace:` entries of an HTTP request, and how a send's results for them are told apart from the
// request's assertions. The rows and their rules come from Go (vm.TraceRow); this file only reads the result lines.
export interface CheckLine {
  line: string
  verdict: string
  note: string
}

/** The results that came from `trace:` entries; the engine words each line "trace: …". */
export function traceResults(results: readonly CheckLine[] | null | undefined): CheckLine[] {
  return (results ?? []).filter((r) => r.line.trim().startsWith('trace:'))
}

/** How a verdict reads: passed, failed, or could not be judged (no backend, the trace never arrived). */
export function traceVerdictWord(verdict: string): string {
  if (verdict === 'passed') return 'Passed'
  if (verdict === 'failed') return 'Failed'
  return 'Could not be checked'
}

/** The assertion results without the trace ones, so each group is shown once. */
export function assertionResults<T extends CheckLine>(results: readonly T[] | null | undefined): T[] {
  return (results ?? []).filter((r) => !r.line.trim().startsWith('trace:'))
}
