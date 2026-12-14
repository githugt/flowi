// The line along the address bar while a send runs: it fills toward how long this request took the last time, and
// completes when the answer arrives. When Go reports the stage the request has reached (DNS, connect, TLS, waiting,
// receiving: the transport's own callbacks, sent as events while it runs) the line keeps to that stage's part of the bar
// and takes its colour; without a report (a request that is not HTTP, an old backend) it fills by the clock alone.
// Before: Send became Cancel with a time counting up and nothing else moved, so a slow request looked like a dead one,
// and the stages were known only in the finished response.

/** The longest the line fills before the answer: it never says "done" on its own. */
const CEILING = 0.96
/** Where it waits when the send takes longer than it did last time. */
const LATE = 0.95

/** How long each request's last answered send took, in this window (by request); kept for the next send. */
const lastMs = new Map<string, number>()

/** Remembers how long an answered send of a request took. A cancelled or failed one is not remembered: it says nothing of how long an answer takes. */
export function noteSendTime(node: string, ms: number) {
  if (ms > 0) lastMs.set(node, ms)
}

/** Where a finished response's time ends: its last phase, as the Timing tab counts the total; 0 when it has no phases. */
export function phasesEnd(phases: readonly { startMs: number; ms: number }[]): number {
  return phases.reduce((end, p) => Math.max(end, p.startMs + p.ms), 0)
}

/**
 * How long this request usually takes: the last send of it in this window, else the total of the response on screen
 * (a send from before the window opened), else unknown.
 */
export function expectedMs(node: string, phases: readonly { startMs: number; ms: number }[] = []): number | undefined {
  return lastMs.get(node) || phasesEnd(phases) || undefined
}

/**
 * How far along the line is, from 0 to CEILING, for `ms` into a send that is expected to take `expect` (unknown: undefined).
 * With an expectation it is the share of it used; past it the line waits just short of the end, which says "taking
 * longer than it did" without pretending to know when it ends. Without one it eases toward the end and never reaches it.
 */
export function sendFill(ms: number, expect?: number): number {
  const t = Math.max(0, ms)
  if (expect && expect > 0) return Math.min(LATE, t / expect)
  return CEILING * (1 - 1 / (1 + t / 800))
}

/** The stages of an HTTP send, as Go reports them (RequestView.sendPhase). */
export const PHASES = ['dns', 'connect', 'tls', 'waiting', 'receiving'] as const
export type SendPhase = (typeof PHASES)[number]

/** Whether text is a stage the line knows. */
export function isPhase(text: string | undefined): text is SendPhase {
  return !!text && (PHASES as readonly string[]).includes(text)
}

/**
 * The part of the line each stage fills, as [from, to]. Connecting is short and the wait for the server is where a slow
 * send spends its time, so the wait has the widest part; receiving begins near the end.
 */
const SPAN: Record<SendPhase, [number, number]> = {
  dns: [0.03, 0.12],
  connect: [0.12, 0.24],
  tls: [0.24, 0.36],
  waiting: [0.36, 0.88],
  receiving: [0.88, CEILING],
}

/** What the stage is called while it runs, for the Cancel button's label and a screen reader. */
export const phaseWords: Record<SendPhase, string> = {
  dns: 'looking up the host',
  connect: 'connecting',
  tls: 'securing the connection',
  waiting: 'waiting for the server',
  receiving: 'receiving the answer',
}

/**
 * How far along the line is when the request has reached `phase`: the clock's fill (sendFill) held inside that stage's
 * part of the bar. A stage that lasts a moment moves the line from where the last one ended, and one that lasts longer
 * than the clock expected waits at its end, so the line never goes back and never runs ahead of the stage.
 */
export function phaseFill(phase: SendPhase, ms: number, expect?: number): number {
  const [from, to] = SPAN[phase]
  return Math.min(to, Math.max(from, sendFill(ms, expect)))
}
