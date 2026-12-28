import { describe, expect, it } from 'vitest'
import { initialChoice, saveDuplicateOptions, saveDuplicateText } from './saveduplicate'

describe('saving a request the collection already has', () => {
  // Before: Save always made a second request, so the same call ended up twice, with no way to fold one into the other.
  it('should start on what the comparison proposed, and on a request of its own when the two send the same', () => {
    expect(initialChoice({ proposed: 'scenario' })).toBe('scenario')
    expect(initialChoice({ proposed: 'version' })).toBe('version')
    expect(initialChoice({ proposed: '' })).toBe('separate')
  })

  it('should name the request the choices use, and offer a request of its own first', () => {
    const options = saveDuplicateOptions('Get a pet')
    expect(options.map((o) => o.value)).toEqual(['separate', 'version', 'scenario', 'overwrite'])
    expect(options[1].label).toBe('Add it to “Get a pet” as another version')
  })

  it('should say what differs, or that nothing does', () => {
    expect(saveDuplicateText({ request: 'Get a pet', why: 'priority: normal → vip' })).toContain('What differs: priority: normal → vip.')
    expect(saveDuplicateText({ request: 'Get a pet', why: '' })).toContain('send the same')
  })
})
