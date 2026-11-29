import { describe, expect, it } from 'vitest'
import { settingsTabs } from './sidetabs'

describe('settingsTabs', () => {
  it('should offer Settings first while the flow is being edited', () => {
    expect(settingsTabs(true).map((t) => t.id)).toEqual(['settings', 'data', 'runs'])
  })

  it('should leave Settings out when the flow is not being edited, so no field is shown that cannot be changed', () => {
    // Before: the fields stayed on screen with Edit off, some greyed out and the rest still changing the step.
    expect(settingsTabs(false).map((t) => t.id)).toEqual(['data', 'runs'])
  })
})
