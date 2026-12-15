// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { markValueHintSeen, valueHint } from '$lib/request/valuehint.svelte'
import json from '../../components/code/JsonNode.svelte?raw'
import pane from '../../components/response/ResponsePane.svelte?raw'

// Before: Check and Extract appeared only after a value was clicked, and a hint that never went away said "Click a
// value to check or extract it".
describe('the hover affordance on response values', () => {
  it('Given a value row Then it carries a "+ check / extract" that picks the value on hover or focus', () => {
    expect(json).toContain('+ check / extract')
    expect(json).toContain('onclick={() => onpick(path)}>+ check / extract')
    expect(json).toMatch(/\.row:hover \.try, \.row:focus-within \.try \{ opacity: 1; \}/)
  })
  it('Given a container row Then it has none: only a value can be checked', () => {
    expect(json).toContain('{#if !container && selected !== path}')
  })
})

describe('the one-time hint', () => {
  it('is shown until a value has been picked once, then stored as seen', () => {
    expect(pane).toContain('{#if !picked && !valueHint.seen}')
    expect(pane).toContain('if (picked) markValueHintSeen()')

    markValueHintSeen()

    expect(valueHint.seen).toBe(true)
    expect(localStorage.getItem('flowi.hint.pickValue')).toBe('seen')
  })
})
