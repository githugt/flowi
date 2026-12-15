// What the banner over the response says when the last send did not go through. Go says whether the response below it
// is a previous one that is really shown (`showsPrevious`, see vm.ShowsPreviousResponse); this only words it.
// Before: the banner always said "Below is the previous response, from 10:42." and dimmed the response, even when the
// response was the failed send's own record, or when it was an empty "error · 134 µs" card.
import { sendBanner, type SendBanner } from '$lib/response/whyfailed'
import type { ResponseView } from '$lib/app/types'

type Shown = Pick<ResponseView, 'at' | 'showsPrevious'>

/**
 * The banner for a failed send, or null when there is nothing to say. Its note about "the previous response" is there
 * only when that response is shown below it; the reason, code and hint are in `error` either way.
 */
export function bannerOver(sendError: string | undefined, cardShows: boolean, r: Shown | null | undefined): SendBanner | null {
  const banner = sendBanner(sendError, cardShows, r?.at)
  if (!banner) return null
  const note = r?.showsPrevious ? banner.note : ''
  return banner.error || note ? { ...banner, note } : null
}
