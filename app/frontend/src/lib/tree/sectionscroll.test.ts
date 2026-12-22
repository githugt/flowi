import { describe, expect, it } from 'vitest'
import { rowsInView, scrollByToRows } from './sectionscroll'
import section from '../../components/shell/SidebarSection.svelte?raw'

// Three sections in a list 600 high, headings 30 high: the second one's rows show between 60 and 570.
const pinned = { list: { top: 0, bottom: 600 }, index: 1, total: 3, head: 30 }

describe('a click on a sidebar heading', () => {
  // Before: with a long Requests list, Flows opened far below the view, and the click showed nothing.
  it('knows rows below the view are not seen, and how far to scroll to them', () => {
    const rows = { top: 1550, bottom: 1790 }

    expect(rowsInView(rows, pinned)).toBe(false)
    expect(scrollByToRows(rows, pinned)).toBe(1490)
  })

  it('knows rows scrolled past above are not seen', () => {
    expect(rowsInView({ top: -400, bottom: 40 }, pinned)).toBe(false)
  })

  it('counts a row between the headings as seen, and a section shorter than a row when all of it shows', () => {
    expect(rowsInView({ top: 540, bottom: 900 }, pinned)).toBe(true)
    expect(rowsInView({ top: 100, bottom: 120 }, pinned)).toBe(true)
    expect(rowsInView({ top: 560, bottom: 900 }, pinned)).toBe(false)
  })

  it('goes to unseen rows instead of folding them', () => {
    expect(section).toContain('if (shown && !seen()) return reveal()')
    // Before: the rows were there at once and could be measured; while they unfold they have no height, so the look waits for the end.
    expect(section).toContain("if (tokenMs('--t-base')) wanted = true")
    expect(section).toContain('if (wanted && !seen()) reveal()')
  })
})
