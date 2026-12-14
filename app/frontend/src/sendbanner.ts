// What the banner over the response says when the last send did not go through. Go says whether the response below it
// is an older one kept on screen (`older`) and whether the send left nothing of an answer (`noReply`); this only words it.
// Before: the banner always said "Below is the previous response, from 10:42." and dimmed the response, even when the
// response was the failed send's own record, or when it was an empty "error · 134 µs" card.
import { sendBanner, type SendBanner } from './lib/whyfailed'
import type { ResponseView } from './lib/types'

type Shown = Pick<ResponseView, 'at' | 'older' | 'noReply'>

/** True when the response under the banner is a previous one that is really shown: older, and with something to see. */
export function showsPrevious(r: Shown | null | undefined): boolean {
  return !!r?.older && !r.noReply
}

/**
 * The banner for a failed send, or null when there is nothing to say. Its note about "the previous response" is there
 * only when that response is shown below it; the reason, code and hint are in `error` either way.
 */
export function bannerOver(sendError: string | undefined, cardShows: boolean, r: Shown | null | undefined): SendBanner | null {
  const banner = sendBanner(sendError, cardShows, r?.at)
  if (!banner) return null
  const note = showsPrevious(r) ? banner.note : ''
  return banner.error || note ? { ...banner, note } : null
}
