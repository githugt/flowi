import { describe, expect, it } from 'vitest'
import { settingsTabs } from './sidetabs'

describe('settingsTabs', () => {
  it('should offer Settings first, whether or not the flow is being edited', () => {
    // Before: with Edit off the Settings tab was left out, so the fields of a step could not be read.
    expect(settingsTabs().map((t) => t.id)).toEqual(['settings', 'data', 'runs'])
  })
})
