// The words of a recording of a live message feed: what the bar says while it records and after, what each line of a
// send says, and how a count typed in the setup form is read. Go decides what is recorded, edited and sent; this only
// says it in plain words.
// Before: a live feed could be read and cleared, but a set of its messages could not be kept, changed or sent on.
import type { CaptureLine, CaptureReport, CaptureView } from '$lib/app/types'
import { noun, plural } from '$lib/format/plural'

/** The words of the first bar: "37 of 100 messages". */
export function countText(v: Pick<CaptureView, 'count' | 'max'>): string {
  return `${v.count} of ${v.max} ${noun(v.max, 'message')}`
}

/** The time of a recording: "12 s of 30 s", or "12 s" when it has no time limit. */
export function timeText(v: Pick<CaptureView, 'elapsed' | 'forSeconds'>): string {
  return v.forSeconds > 0 ? `${v.elapsed} s of ${v.forSeconds} s` : `${v.elapsed} s`
}

/** "Recorded 100 messages (stopped at the count)". */
export function recordedText(v: Pick<CaptureView, 'count' | 'stoppedText'>): string {
  return `Recorded ${plural(v.count, 'message')}${v.stoppedText ? ` (${v.stoppedText})` : ''}`
}

/** The line under the title of the edit and send dialogs: "captures/orders.csv · 101 messages · 1 edited · 1 added". */
export function recordingSummary(v: Pick<CaptureView, 'file' | 'count' | 'edited' | 'added'>): string {
  const parts = [plural(v.count, 'message')]
  if (v.edited) parts.push(`${v.edited} edited`)
  if (v.added) parts.push(`${v.added} added`)
  return [v.file, ...parts].filter(Boolean).join(' · ')
}

/** A whole number from what was typed, or the fallback when it is not one. */
export function wholeNumber(text: string, fallback: number): number {
  const n = Number(text.trim())
  return text.trim() !== '' && Number.isInteger(n) && n >= 0 ? n : fallback
}

/** What a line of a send says it did, in the words of the Result column. */
export function resultText(line: Pick<CaptureLine, 'result' | 'why'>): string {
  switch (line.result) {
    case 'would':
      return 'would send'
    case 'sent':
      return 'sent'
    case 'skipped':
    case 'invalid':
      return `skipped: ${line.why}`
    case 'failed':
      return `failed: ${line.why}`
    default:
      return 'not sent'
  }
}

/** The tone of a line: a failure is red, a skipped message a warning, the rest plain. */
export function resultTone(line: Pick<CaptureLine, 'result'>): 'fail' | 'warn' | 'plain' {
  if (line.result === 'failed') return 'fail'
  if (line.result === 'skipped' || line.result === 'invalid' || line.result === 'not') return 'warn'
  return 'plain'
}

/** The one sentence after a send or a dry run: how many went, were skipped, were not valid for the destination and failed. */
export function reportText(r: Pick<CaptureReport, 'dry' | 'to' | 'sent' | 'skipped' | 'invalid' | 'failed' | 'left'>): string {
  const total = r.sent + r.skipped + r.invalid + r.failed + r.left
  const tail: string[] = []
  if (r.skipped) tail.push(`${r.skipped} skipped (holds a masked secret)`)
  if (r.invalid) tail.push(`${r.invalid} skipped (not valid for the destination)`)
  tail.push(`${r.failed} failed`)
  if (r.left) tail.push(`${r.left} not reached`)
  if (r.dry) return `${r.sent} of ${plural(total, 'message')} would be sent to ${r.to}. ${tail.join(', ')}.`
  return `Sent ${r.sent} of ${total} to ${r.to}. ${tail.join(', ')}.`
}

/** How far a send has come: "Sent 12 of 100", or "Checked 12 of 100" for a dry run, "" before its size is known. */
export function progressText(v: Pick<CaptureView, 'busy' | 'sentDone' | 'sentOf'>): string {
  if (!v.sentOf) return ''
  return `${v.busy === 'checking' ? 'Checked' : 'Sent'} ${v.sentDone} of ${v.sentOf}`
}

/** The share of a send that is done, 0 to 100. */
export function progressPercent(v: Pick<CaptureView, 'sentDone' | 'sentOf'>): number {
  return v.sentOf ? Math.min(100, Math.round((v.sentDone * 100) / v.sentOf)) : 0
}

/** One line of a message for a list: the whole text on one line. */
export function oneLine(body: string): string {
  return body.replace(/\s+/g, ' ').trim()
}
