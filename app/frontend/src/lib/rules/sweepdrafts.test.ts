import { describe, expect, it } from 'vitest'

describe('the draft sweep', () => {
  it('should run one pass at a time and catch a failed one', async () => {
    // Before: TrashService.Sweep was called without await or catch, so a failure was an unhandled rejection and a slow
    // pass could overlap the next.
    const src = (await import('$lib/app/app.svelte?raw')).default as string
    const at = src.indexOf('private sweepDrafts()')
    const body = src.slice(at, src.indexOf('onMenu(action', at))

    expect(body).toContain('if (running) return')
    expect(body).toContain('await TrashService.Sweep(this.tabRows)')
    expect(body).toMatch(/catch \{[^}]*\}\s*finally \{\s*running = false/)
  })

  it('should say once what a pass moved, with a way to the Trash', async () => {
    // Before: the count the sweep returned was thrown away, so drafts left the sidebar without a word.
    const src = (await import('$lib/app/app.svelte?raw')).default as string

    expect(src).toContain('const moved = Number(await TrashService.Sweep(this.tabRows))')
    expect(src).toContain('if (moved > 0) this.toastSwept(moved)')
    expect(src).toMatch(/label: 'Open Trash', run: \(\) => this\.openScreen\('screen:trash', 'Trash'\)/)
  })
})
