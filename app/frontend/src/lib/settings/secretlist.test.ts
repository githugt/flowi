import { describe, expect, it } from 'vitest'
import { usedByText } from './secretlist'

describe('the secrets list', () => {
  it('should say what uses a secret, by kind', () => {
    const use = (kind: string) => ({ kind, label: 'x', node: '' })

    expect(usedByText([use('request'), use('request'), use('flow'), use('auth')])).toBe('Used by 4: 2 requests, 1 flow, 1 authentication')
    expect(usedByText([use('flow')])).toBe('Used by 1: 1 flow')
    expect(usedByText([])).toBe('Not used by any file')
    expect(usedByText(undefined)).toBe('Not used by any file')
  })
})
