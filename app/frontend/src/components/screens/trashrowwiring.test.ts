import { describe, expect, it } from 'vitest'
import trash from './TrashScreen.svelte?raw'

describe('the trash screen', () => {
  it('should say where an item came from and where Put back will put it, before the click', () => {
    // Before: a row said what it was and when, and Restore said only the path it got.
    expect(trash).toContain('{it.where} · {it.what}')
    expect(trash).toContain('{#if it.landsNote}<small class="landsnote">{it.landsNote}</small>{/if}')
    expect(trash).toContain('`Put back in ${it?.lands')
  })

  it('should name a restored draft collection by its name', () => {
    expect(trash).toContain("it?.kind === 'collection'")
  })
})
