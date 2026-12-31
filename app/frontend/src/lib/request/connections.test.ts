import { describe, expect, it } from 'vitest'
import { connectionDraft, draftChanged, draftToRow, newRow, withRow, withoutRow } from './connections'
import type { NamedConnection } from '$lib/app/types'

const shop: NamedConnection = { name: 'shop', description: 'The shop', url: '{{env.base_url}}', auth: 'partner', uses: ['health'], kind: '', protocol: '' }

describe('connection form', () => {
  it('starts as the stored connection and is not changed until something is typed', () => {
    expect(draftChanged(shop, connectionDraft(shop))).toBe(false)
  })

  it('is changed by an address, a description or an authentication', () => {
    const d = connectionDraft(shop)

    expect(draftChanged(shop, { ...d, url: 'https://x' })).toBe(true)
    expect(draftChanged(shop, { ...d, description: '' })).toBe(true)
    expect(draftChanged(shop, { ...d, auth: '' })).toBe(true)
  })

  it('is not changed by spaces round the address', () => {
    // Before: a space at the end counted as an edit and the form asked about unsaved changes it had none of.
    expect(draftChanged(shop, { ...connectionDraft(shop), url: ' {{env.base_url}} ' })).toBe(false)
  })

  it('writes back with the name kept, the address trimmed and the uses carried', () => {
    const row = draftToRow(shop, { description: 'd', url: ' u ', auth: '' })

    expect(row).toEqual({ name: 'shop', description: 'd', url: 'u', auth: '', uses: ['health'], kind: '', protocol: '' })
  })
})

describe('the list', () => {
  it('replaces one row, or removes it, without touching the others', () => {
    const rows = [shop, newRow(' db ', ' postgres://x ')]

    expect(withRow(rows, 'db', { ...rows[1], url: 'y' })[1].url).toBe('y')
    expect(withRow(rows, 'db', { ...rows[1], url: 'y' })[0]).toBe(shop)
    expect(withoutRow(rows, 'shop').map((r) => r.name)).toEqual(['db'])
    expect(rows[1]).toMatchObject({ name: 'db', url: 'postgres://x', uses: [] })
  })
})
