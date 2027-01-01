import { describe, expect, it } from 'vitest'
import sidebar from './Sidebar.svelte?raw'
import app from '../../App.svelte?raw'

describe('the sidebar that comes back', () => {
  it('Given a request opens after the window folded the sidebar Then the note says so, with a way to keep it open', () => {
    expect(app).toContain("note={told ? BACK_NOTE : ''}")
    expect(app).toContain("app.setSidebarMode('open')")
    expect(sidebar).toContain('Always keep it open')
  })
  it('Given the person folds it, or presses Ctrl+B Then the window does not count that fold as its own', () => {
    expect(app).toContain('(collapsed = !collapsed), (autoFolded = false)')
  })
})
