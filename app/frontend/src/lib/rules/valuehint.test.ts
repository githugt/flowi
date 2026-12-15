// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { markValueHintSeen, valueHint } from '$lib/request/valuehint.svelte'
import json from '../../components/code/JsonNode.svelte?raw'
import pane from '../../components/response/ResponsePane.svelte?raw'

// Before: a "+ check / extract" button showed on the hover of every value and did no more than a click on the row.
describe('picking a value', () => {
  it('Given a value row Then a click picks it and there is no second button for the same thing', () => {
    expect(json).toContain('onclick={() => onpick(path)}')
    expect(json).not.toContain('check / extract')
    expect(pane).not.toContain('check / extract')
  })
})

describe('the picked value under the tree', () => {
  it('Given an object or an array Then it is not shown again under the tree, and the copies are in the actions menu', () => {
    expect(pane).toContain("typeof pickedValue !== 'object'")
    expect(pane).not.toContain('label="Copy value"')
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
