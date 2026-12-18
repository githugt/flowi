// The hooks timeline as cards: each section heading ("Pre-hooks", "Post-hooks", "After the post-hooks") starts a
// card with the steps under it. The request itself has no heading, so it stands in a card of its own.
export interface PipelineStep {
  kind: string
  title: string
  state: string
}
export interface PipelineGroup<T extends PipelineStep = PipelineStep> {
  title: string
  steps: T[]
  // How the card as a whole went: every step passed, one failed, one is running, or it has not run (or is off).
  tone: 'passed' | 'failed' | 'running' | 'off' | ''
}

export function toneOf(steps: PipelineStep[]): PipelineGroup['tone'] {
  if (steps.some((s) => s.state === 'failed')) return 'failed'
  if (steps.some((s) => s.state === 'running')) return 'running'
  if (steps.length && steps.every((s) => s.state === 'passed')) return 'passed'
  if (steps.length && steps.every((s) => s.state === 'not-run')) return 'off'
  return ''
}

export function groupPipeline<T extends PipelineStep>(rows: T[]): PipelineGroup<T>[] {
  const groups: { title: string; steps: T[] }[] = []
  for (const row of rows) {
    if (row.kind === 'section') groups.push({ title: row.title, steps: [] })
    else if (row.kind === 'api' || !groups.length) groups.push({ title: '', steps: [row] })
    else if (groups[groups.length - 1].title === '') groups.push({ title: '', steps: [row] })
    else groups[groups.length - 1].steps.push(row)
  }
  return groups.filter((g) => g.steps.length).map((g) => ({ ...g, tone: toneOf(g.steps) }))
}

const DONE = ['passed', 'running']

// How far the green fill of the run's line reaches, given each visible step's state in order: to the last step that
// passed or is running; when a step failed, to the step before it, with a red stretch from there to the failed one
// (bad is its index, or -1). ok is -1 when nothing has run, and then there is no fill at all.
export function flowFill(states: string[]): { ok: number; bad: number } {
  const bad = states.indexOf('failed')
  if (bad >= 0) return { ok: bad > 0 ? states.slice(0, bad).findLastIndex((s) => DONE.includes(s)) : -1, bad }
  return { ok: states.findLastIndex((s) => DONE.includes(s)), bad: -1 }
}
