// The Run window's view from Go (bridge.RunWindow) and the small pure helpers that draw it. Go decides every step, order,
// count and sentence; nothing here works a run out.
import { millisText } from '$lib/flow/chain'
import { runCommand } from '$lib/ui/cliline'
import { plural } from '$lib/format/plural'
import type * as bridge from '../../../bindings/github.com/githugt/flowi/app/internal/bridge/models.js'
import type { Opt } from '$lib/app/types'

export type RunnerRowResult = Opt<bridge.RunnerRowResult, 'since'>

export type RunnerRow = bridge.RunnerRow

export type RunnerGroup = bridge.RunnerGroup

export type RunnerWarning = bridge.RunnerWarningView

export type RunnerInput = bridge.RunnerInput

export type RunnerKept = bridge.RunnerKept

export type RunnerSchedule = bridge.RunnerSchedule

export type RunnerResult = Opt<bridge.RunnerResultView, 'since'>

export type RunnerAction = bridge.RunnerAction

export type RunnerCallRow = bridge.RunnerCallRow

export type RunnerSeqRow = bridge.RunnerSeqRow

export type RunnerCallView = Opt<bridge.RunnerCallView, 'response'>

export type RunWindow = bridge.RunWindow

export type RunnerNeed = bridge.RunnerNeed

export type RunnerSuggestions = bridge.RunnerSuggestions

/** Where the window was opened from: a tree row and the way to run it first ("here", "schedule" or "cli"). */
export interface RunAsk {
  row: string
  mode: string
}

/** The ways to run, in the order the window offers them. */
export const runMethods = [
  { id: 'here', label: 'Here, now' },
  { id: 'schedule', label: 'On a schedule' },
  { id: 'cli', label: 'Command line' },
  { id: 'load', label: 'Load test' },
  { id: 'fuzz', label: 'Fuzz the bodies' },
]

export const failChoices = [
  { id: 'stop', label: 'Stop the run' },
  { id: 'folder', label: 'Skip the rest of the folder' },
  { id: 'go', label: 'Keep going' },
]

export const everyChoices = [
  { id: 'hourly', label: 'Every hour' },
  { id: 'daily', label: 'Every day' },
  { id: 'weekdays', label: 'Weekdays' },
  { id: 'weekly', label: 'On chosen days' },
]

export const dayNames = ['Su', 'Mo', 'Tu', 'We', 'Th', 'Fr', 'Sa']

/** Whether a tree row can be run from the window: a collection, a folder of requests, a request or a flow. */
export function runnableRow(row: { kind: string; tree?: string; scratch?: boolean } | undefined): boolean {
  if (!row) return false
  if (row.kind === 'folder') return row.tree !== 'flows'
  return row.kind === 'collection' || row.kind === 'request' || row.kind === 'flow'
}

/** Whether all, some or none of a group's steps are ticked. */
export function groupState(g: RunnerGroup): 'all' | 'some' | 'none' {
  if (g.ticked === 0) return 'none'
  return g.ticked === g.steps.length ? 'all' : 'some'
}

/** The groups with only the steps whose name holds the filter (case does not matter); a group with none left is dropped. */
export function filterGroups(groups: RunnerGroup[], query: string): RunnerGroup[] {
  const q = query.trim().toLowerCase()
  if (!q) return groups
  return groups.map((g) => ({ ...g, steps: g.steps.filter((s) => s.name.toLowerCase().includes(q)) })).filter((g) => g.steps.length > 0)
}

/** The dot beside a step's result. */
export function resultTone(state: string): '' | 'ok' | 'bad' | 'info' {
  switch (state) {
    case 'passed':
      return 'ok'
    case 'failed':
      return 'bad'
    case 'running':
      return 'info'
    default:
      return ''
  }
}

/** What a step's result says at its right: how long, or that it was not run. */
export function resultText(r: RunnerRowResult): string {
  switch (r.state) {
    case 'skipped':
      return 'not run'
    case 'running':
      return 'running'
    default: {
      const time = r.millis > 0 ? millisText(r.millis) : ''
      const times = r.passed + r.failed > 1 ? `${r.passed} of ${r.passed + r.failed} passed` : ''
      return [times, time].filter(Boolean).join(' · ')
    }
  }
}

/** How long something has been going, in whole seconds; "" for the first second, so a quick step does not flicker. */
export function elapsedText(since: number | undefined, now: number): string {
  const s = since ? Math.floor((now - since) / 1000) : 0
  if (!since || !(s >= 1)) return ''
  return s < 60 ? `${s} s` : `${Math.floor(s / 60)} min ${s % 60} s`
}

/** The big line of the result: how the run ended. */
export function headline(r: RunnerResult): string {
  if (r.status === 'cancelled' || r.status === 'aborted') return 'Stopped'
  if (r.failed > 0) return `${plural(r.failed, 'step')} failed`
  if (r.status === 'passed') return 'All passed'
  return r.problem || 'It did not finish'
}

export function failed(r: RunnerResult): boolean {
  return r.failed > 0 || (r.status !== 'passed' && r.status !== 'cancelled' && r.status !== '')
}

/** The `flowi run` command for the kept flow, with the environment chosen and the inputs given. */
export function commandFor(v: RunWindow): string {
  if (!v.kept.saved) return ''
  const inputs: Record<string, string> = {}
  for (const i of v.inputs) if (i.value !== '') inputs[i.name] = i.value
  return runCommand({ path: v.kept.path, collection: v.collectionName, env: v.env, inputs, seed: '' })
}

/** The words under the main button when it cannot be pressed, or the summary of what it does. */
export function footerLine(v: RunWindow): string {
  if (!v.action.enabled && v.action.reason) return v.action.reason
  return v.summary
}

/** Whether the order can be changed with the mouse and the keyboard now: the list is not filtered, nothing runs. */
export function canReorder(v: RunWindow, query: string): boolean {
  return v.phase === 'setup' && v.canMove && query.trim() === ''
}

/** The id the row of step `id` would move before when it is dragged onto `onto`: dropping on oneself changes nothing. */
export function dropTarget(id: string, onto: string): string | null {
  return id === onto ? null : onto
}

/** The tab's name: the last part of what is run ("Run · orders" for a folder). */
export function tabTitle(title: string): string {
  const last = title.split(' › ').pop()?.trim()
  return last ? `Run · ${last}` : 'Run'
}

/** A whole number from what was typed, kept within [min, max]; the fallback when it is not a number. */
export function wholeNumber(text: string, min: number, max: number, fallback: number): number {
  const n = Math.trunc(Number(text.trim()))
  if (text.trim() === '' || !Number.isFinite(n)) return fallback
  return Math.min(max, Math.max(min, n))
}

/** The step to open once a run has ended: the first that failed, so the answer to "what went wrong" is on screen; "" when none did. */
export function firstToShow(view: RunWindow): string {
  return view.groups.flatMap((g) => g.steps).find((s) => s.on && s.result?.state === 'failed')?.id ?? ''
}

/**
 * The call of the sequence that is open: the one picked, else, for a step picked in the list, its first that failed or its
 * last; undefined when nothing is picked or the step has not run yet.
 */
export function openCall(rows: readonly RunnerSeqRow[], step: string, call: number): RunnerSeqRow | undefined {
  if (!step) return undefined
  const mine = rows.filter((r) => r.step === step)
  if (call >= 0) return mine.find((r) => r.index === call)
  return mine.find((r) => r.state === 'failed') ?? mine[mine.length - 1]
}

/** What a call's row says after its name: the code it came back with and how long it took. */
export function callText(c: RunnerCallRow): string {
  const tries = c.tries > 1 ? `${c.tries} tries` : ''
  return [c.code, tries, c.millis > 0 ? millisText(c.millis) : ''].filter(Boolean).join(' · ')
}
