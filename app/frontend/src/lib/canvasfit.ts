// Where the flow canvas puts its view when Fit is pressed.
// Before: Fit zoomed out until the whole width showed, so an 11-step row came out near 29%: step names unreadable
// and most of the canvas empty. Now it stops at a readable zoom and starts at the left end of the flow.

import type { Box } from './minimap'

export interface FitView {
  x: number
  y: number
  k: number
}

/** Fit never zooms out further than this, so step names stay readable; the minimap still shows the whole flow. */
export const FIT_MIN_K = 0.75
/** Fit never zooms in further than this. */
export const FIT_MAX_K = 3
/** The margin Fit leaves round the flow, in screen points. */
export const FIT_MARGIN = 40

/**
 * The view that shows `extent` (the flow's bounds, in flow units) in a viewport of `width` x `height` screen points.
 * The zoom is the one that shows all of it, held between minK and FIT_MAX_K. A side that fits is centred; a side
 * that does not is anchored at its start (the left or top end of the flow), so the person sees the first steps.
 * An empty or unmeasured extent gives the neutral view.
 */
export function fitView(extent: Box, width: number, height: number, minK = FIT_MIN_K): FitView {
  if (extent.w <= 0 || extent.h <= 0 || width <= 0 || height <= 0) return { x: FIT_MARGIN, y: FIT_MARGIN, k: 1 }
  const room = { w: Math.max(1, width - 2 * FIT_MARGIN), h: Math.max(1, height - 2 * FIT_MARGIN) }
  const whole = Math.min(room.w / extent.w, room.h / extent.h)
  const k = Math.min(FIT_MAX_K, Math.max(minK, whole))
  return { k, x: place(extent.x, extent.w, width, k), y: place(extent.y, extent.h, height, k) }
}

/** The offset of one axis: centred when the flow fits the room, otherwise its start at the margin. */
function place(start: number, length: number, viewport: number, k: number): number {
  const shown = length * k
  return shown <= viewport - 2 * FIT_MARGIN ? (viewport - shown) / 2 - start * k : FIT_MARGIN - start * k
}
