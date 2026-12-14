import { describe, expect, it } from 'vitest'
import { connectionItems } from './connectionpicker'
import type { ConnectionChoice } from '$lib/app/types'

const shop: ConnectionChoice = { name: 'shop', description: 'The shop API', url: 'https://shop.example', where: 'Shop' }
const db: ConnectionChoice = { name: 'local-db', description: '', url: 'postgres://localhost/db', where: '' }

describe('connectionItems', () => {
  it('lists the collection’s connections first, then the workspace’s under a caption, then the way to manage them', () => {
    const picked: string[] = []
    const items = connectionItems([shop, db], (n) => picked.push(n), () => picked.push('manage'))

    expect(items.map((i) => i.label)).toEqual(['shop', 'local-db', 'Manage connections…'])
    expect(items[0].heading).toBe('Shop')
    expect(items[1].heading).toBe('Every collection')
    expect(items[0].detail).toBe('https://shop.example · The shop API')
    items[0].onselect()
    items[2].onselect()
    expect(picked).toEqual(['shop', 'manage'])
  })

  it('does not caption the workspace’s connections when they are all there is', () => {
    const items = connectionItems([db], () => {}, () => {})

    expect(items[0].heading).toBeUndefined()
  })

  it('says so when there are none, and offers to make one', () => {
    // Before: n/a. A person with no connections still sees the picker, so they can find where to make one.
    const items = connectionItems([], () => {}, () => {})

    expect(items[0]).toMatchObject({ label: 'No connections yet', disabled: true })
    expect(items[1].label).toBe('New connection…')
  })
})
