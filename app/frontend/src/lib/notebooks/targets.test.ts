import { describe, expect, it } from 'vitest'
import type { NotebookTarget } from '$lib/app/types'
import { targetKey, targetMatches, toggled } from './targets'

const login: NotebookTarget = { kind: 'request', path: 'auth/login', label: 'Login', method: 'POST', node: '', gives: [], description: '' }
const checkout: NotebookTarget = { kind: 'flow', path: 'checkout', label: 'Checkout', method: '', node: '', gives: [], description: '' }

describe('finding what a block can run', () => {
  it('matches every word against the name, the path, the method and the kind', () => {
    expect(targetMatches(login, 'post auth')).toBe(true)
    expect(targetMatches(login, 'LOGIN')).toBe(true)
    expect(targetMatches(checkout, 'flow')).toBe(true)
    expect(targetMatches(login, 'flow')).toBe(false)
    expect(targetMatches(login, '')).toBe(true)
  })

  it('tells a request from a flow that has the same path', () => {
    expect(targetKey({ kind: 'request', path: 'x' })).not.toBe(targetKey({ kind: 'flow', path: 'x' }))
  })
})

describe('picking', () => {
  it('adds a pick last and takes it out when picked again, for steps', () => {
    expect(toggled(['a'], 'b', true)).toEqual(['a', 'b'])
    expect(toggled(['a', 'b'], 'a', true)).toEqual(['b'])
  })

  it('keeps one pick, which a second press clears, for a single choice', () => {
    expect(toggled(['a'], 'b', false)).toEqual(['b'])
    expect(toggled(['b'], 'b', false)).toEqual([])
  })
})
