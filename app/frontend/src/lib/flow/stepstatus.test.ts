import { describe, expect, it } from 'vitest'
import { isFailedStatus, isRetryableStatus } from './stepstatus'

describe('isFailedStatus', () => {
  it('should count failed, error and aborted as failed', () => {
    expect(['failed', 'error', 'aborted'].every(isFailedStatus)).toBe(true)
  })

  it('should not count passing, running or unknown words', () => {
    expect(['passed', 'running', 'skipped', 'cancelled', '', 'fail'].some(isFailedStatus)).toBe(false)
    expect(isFailedStatus(undefined)).toBe(false)
  })
})

describe('isRetryableStatus', () => {
  it('should leave out aborted, which retry.ts always did', () => {
    expect(isRetryableStatus('failed')).toBe(true)
    expect(isRetryableStatus('error')).toBe(true)
    expect(isRetryableStatus('aborted')).toBe(false)
  })
})
