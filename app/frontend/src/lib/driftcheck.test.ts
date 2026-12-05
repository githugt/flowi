import { describe, expect, it } from 'vitest'
import { checkedText, flowCheckQuestion, requestCheckQuestion } from './driftcheck'

describe('requestCheckQuestion', () => {
  it('asks gently for a request that only reads, and says where it goes', () => {
    // Act
    const q = requestCheckQuestion('pets/list', '', 'staging', [])

    // Assert
    expect(q.danger).toBe(false)
    expect(q.title).toBe('Send pets/list?')
    expect(q.text).toContain('the staging environment')
    expect(q.text).toContain('Nothing is saved')
  })

  it('asks strictly for a request that changes data, naming how, and that it cannot be undone', () => {
    // Act
    const q = requestCheckQuestion('pets/add', 'POST', 'staging', [])

    // Assert
    expect(q.danger).toBe(true)
    expect(q.title).toContain('changes data')
    expect(q.text).toContain('POST request')
    expect(q.text).toContain('does not undo it')
    expect(q.action).toBe('Send and change data')
  })

  it('says so when the environment is protected, and when none is chosen', () => {
    // Act
    const guarded = requestCheckQuestion('pets/list', '', 'prod', ['prod'])
    const none = requestCheckQuestion('pets/list', '', '', [])

    // Assert
    expect(guarded.text).toContain('prod is a protected environment')
    expect(none.text).toContain('the default environment')
  })
})

describe('flowCheckQuestion', () => {
  it('lists the steps that change data, the first few by name', () => {
    // Arrange
    const lines = Array.from({ length: 9 }, (_, i) => `s${i}: POST (r${i})`)

    // Act
    const q = flowCheckQuestion('', lines, 'staging', [])

    // Assert
    expect(q.danger).toBe(true)
    expect(q.text).toContain('These 9 steps change data')
    expect(q.text).toContain('• s0: POST (r0)')
    expect(q.text).toContain('and 3 more')
  })

  it('asks gently for a flow that only reads', () => {
    // Act
    const q = flowCheckQuestion('checkout', [], 'staging', [])

    // Assert
    expect(q.danger).toBe(false)
    expect(q.text).toContain('The flow checkout runs')
    expect(q.text).toContain('None of them changes data')
  })

  it('asks as strictly as for a write when the steps could not be read', () => {
    // Act
    const q = flowCheckQuestion('checkout', null, 'staging', [])

    // Assert
    expect(q.danger).toBe(true)
    expect(q.text).toContain('could not be read')
  })
})

describe('checkedText', () => {
  it('says when the send ended badly, when there was nothing to compare, and when it was checked', () => {
    expect(checkedText('pets/list', 'failed', 0)).toBe('Sent pets/list, but it ended failed.')
    expect(checkedText('pets/list', 'passed', 0)).toBe('Sent pets/list: nothing to compare, the response is not JSON.')
    expect(checkedText('pets/list', 'passed', 1)).toBe('Checked pets/list.')
  })
})
