import { describe, expect, it } from 'vitest'
import { responseTabTone } from './tabtones'

const IDS = ['received', 'sent', 'messages', 'timing', 'network', 'pipeline']

describe('responseTabTone', () => {
  it('gives every tab of the response panel a colour, and a name that is not a tab none', () => {
    for (const id of IDS) expect(responseTabTone(id), id).toMatch(/^var\(--ic-(blue|sky|teal|green|amber|pink|purple)\)$/)
    expect(responseTabTone('nonsense')).toBeUndefined()
  })

  it('tells the tabs apart, so no two tabs that can sit side by side share a colour', () => {
    expect(new Set(IDS.map(responseTabTone)).size).toBe(IDS.length)
  })

  it('never uses red, which means fail', () => {
    for (const id of IDS) expect(responseTabTone(id)).not.toMatch(/red/)
  })
})
