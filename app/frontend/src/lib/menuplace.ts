// Where a suggestion list sits when it is fixed to the window: under its field, or above it when there is no room
// below and more room above. Before: the list was absolute inside the field, so a panel that scrolls clipped it.

export interface Box {
  left: number
  width: number
  top?: number
  bottom?: number
}

/** The room a list of up to this many pixels needs, plus the gap to the field. */
export const MENU_ROOM = 240

/** `field` is the field's rectangle in window coordinates; `windowHeight` the window's inner height. */
export function menuPlace(field: { left: number; top: number; bottom: number; width: number }, windowHeight: number): Box {
  const below = windowHeight - field.bottom
  if (below < MENU_ROOM && field.top > below) return { left: field.left, width: field.width, bottom: windowHeight - field.top + 2 }
  return { left: field.left, width: field.width, top: field.bottom + 2 }
}
