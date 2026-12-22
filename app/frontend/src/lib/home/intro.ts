// The film the Welcome screen opens with (components/screens/welcome-intro.svg): when it plays, how long it runs,
// and where its icon stands at the end, so the screen's own logo can take over from that spot.

/** How long the film runs, the same as the durations inside the drawing. */
export const INTRO_MS = 11200

/** How long the logo takes to move from the middle to its place at the top. */
export const FLIGHT_MS = 700

const PLAYED_KEY = 'flowi.intro.played'

export interface Box {
  left: number
  top: number
  width: number
  height: number
}

/**
 * Says whether to play the film now, and remembers that it has: it plays once each time the app is run, and not at all
 * with animations off (Settings) or reduced motion (the system), where the screen is simply there.
 */
export function takeIntro(root: { dataset: { animations?: string } }, reducedMotion: boolean, seen: Pick<Storage, 'getItem' | 'setItem'> | undefined): boolean {
  if (root.dataset.animations === 'off' || reducedMotion || !seen) return false
  if (seen.getItem(PLAYED_KEY)) return false
  seen.setItem(PLAYED_KEY, '1')
  return true
}

/** The box of the film's icon on its last frame, given the box the film is drawn in: 200 of 1200 wide, in the middle. */
export function iconIn(film: Box): Box {
  const unit = film.width / 1200
  return { left: film.left + 500 * unit, top: film.top + 150 * unit, width: 200 * unit, height: 200 * unit }
}

/** The CSS transform that puts an element lying at `to` over the box `from`, scaled about its middle. */
export function transformOnto(from: Box, to: Box): string {
  const dx = from.left + from.width / 2 - (to.left + to.width / 2)
  const dy = from.top + from.height / 2 - (to.top + to.height / 2)
  return `translate(${dx}px, ${dy}px) scale(${to.width ? from.width / to.width : 1})`
}
