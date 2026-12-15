// Where the request editor puts the response (the appearance.request_layout setting).

// Widths in characters of the text size, so a big text size narrows a window as much as a small window does.
const NARROW = 72
const HARDLY_ANY = 50

/** Whether the response goes under the request in an editor this wide. A width of 0 is not measured yet. */
export function stacksResponse(layout: string | undefined, width: number, fontSize: number | undefined): boolean {
  if (layout === 'stacked') return true
  const chars = layout === 'side-by-side' ? HARDLY_ANY : NARROW
  return width > 0 && width < chars * (fontSize || 13)
}
