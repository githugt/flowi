import { describe, expect, it } from 'vitest'
import { connectionVerdict, failedTest } from './connectionverdict'
import type { ConnectionInfo } from './lib/types'

const reason = 'FLW-ASYNC-004: connecting to kafka://localhost:9092: dial tcp 127.0.0.1:9092: connect: connection refused (is the broker running?)'
const failed: ConnectionInfo = { busy: false, status: 'failed', target: 'kafka://localhost:9092', detail: reason, tookMs: 12 }

describe('the toolbar verdict of a connection test', () => {
  // Before: `Failed: connecting to kafka://localhost:9092:…`, clipped, with the rest only in a tooltip.
  it('should say a failure in two words and keep the whole reason for the tooltip and the screen reader', () => {
    for (const kind of ['connect', 'http', 'grpc', 'file'] as const) {
      const v = connectionVerdict(failed, kind)

      expect(v.words).toBe('Test failed')
      expect(v.tone).toBe('bad')
      expect(v.full).toContain(reason)
      expect(v.full).toContain('kafka://localhost:9092')
    }
  })

  it('should keep a success short', () => {
    const ok: ConnectionInfo = { busy: false, status: 'ok', detail: '3 tables', tookMs: 40 }

    expect(connectionVerdict(ok, 'connect').words).toBe('Connected · 40 ms')
    expect(connectionVerdict(ok, 'grpc').words).toBe('Connected · 40 ms')
    expect(connectionVerdict(ok, 'file').words).toBe('3 tables')
    expect(connectionVerdict(ok, 'http').words).toBe('3 tables · 40 ms')
  })

  it('should say a test is running, and nothing before one was tried', () => {
    expect(connectionVerdict({ ...failed, busy: true }, 'connect').words).toBe('Testing…')
    expect(connectionVerdict({ busy: false, status: '', tookMs: 0 }, 'connect')).toEqual({ words: '', full: '', tone: '' })
  })

  it('should say why a kind of request has no test', () => {
    const none: ConnectionInfo = { busy: false, status: 'unsupported', detail: 'gRPC-Web has no connection test.', tookMs: 0 }

    expect(connectionVerdict(none, 'grpc').words).toBe('gRPC-Web has no connection test.')
  })
})

describe('the pane banner of a failed connection test', () => {
  it('should be there for a finished failure and for nothing else', () => {
    expect(failedTest(failed)).toBe(failed)
    expect(failedTest({ ...failed, busy: true })).toBeNull()
    expect(failedTest({ ...failed, status: 'ok' })).toBeNull()
    expect(failedTest(undefined)).toBeNull()
  })
})
