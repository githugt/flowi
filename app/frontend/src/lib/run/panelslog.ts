// The run log arrives as lines added ("panelslog"), not as a whole view for every line. This puts them behind the lines
// the window holds, and keeps the log as Go keeps it: at most 5000 lines in the newest 30 sections.
import type { LogAppend, LogSection, Panels } from '$lib/app/types'

/** Go's cap on the run log's lines (vm.maxLogLines); a section's title line counts as one. */
export const MAX_LOG_LINES = 5000
/** Go's cap on the sections the panel shows (bridge.maxLogSections). */
export const MAX_LOG_SECTIONS = 30

/**
 * The panels with the lines of delta behind the log, or null when the delta does not continue what is held (the
 * window missed an event): the caller then reads the whole view again. A delta already held (it ends where the held
 * log does) changes nothing and returns the panels themselves.
 */
export function appendLog(panels: Panels, delta: LogAppend): Panels | null {
  if (delta.to <= panels.logSeq) return panels
  if (delta.from !== panels.logSeq) return null
  const log = panels.log.slice()
  delta.sections.forEach((sec, i) => {
    const last = log.length - 1
    if (i === 0 && !sec.title && last >= 0) log[last] = { title: log[last].title, lines: log[last].lines.concat(sec.lines) }
    else log.push({ title: sec.title, lines: sec.lines })
  })
  return { ...panels, log: capLog(log), logSeq: delta.to }
}

function sizeOf(sec: LogSection): number {
  return sec.lines.length + (sec.title ? 1 : 0)
}

/** The newest MAX_LOG_LINES lines in the newest MAX_LOG_SECTIONS sections; a section cut in the middle loses its title, as in Go. */
export function capLog(log: LogSection[]): LogSection[] {
  let out = log.length > MAX_LOG_SECTIONS ? log.slice(log.length - MAX_LOG_SECTIONS) : log
  let over = out.reduce((n, sec) => n + sizeOf(sec), 0) - MAX_LOG_LINES
  if (over <= 0) return out
  out = out.slice()
  while (over > 0 && out.length) {
    const first = out[0]
    if (sizeOf(first) <= over) {
      over -= sizeOf(first)
      out.shift()
      continue
    }
    // the title goes first, then the lines, so what is left starts as Go's log does after its cut
    const drop = over - (first.title ? 1 : 0)
    out[0] = { title: '', lines: first.lines.slice(drop) }
    over = 0
  }
  return out
}
