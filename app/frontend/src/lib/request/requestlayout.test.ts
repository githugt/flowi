import { describe, expect, it } from 'vitest'
import { stacksResponse } from './requestlayout'
import editor from '../../components/request/RequestEditor.svelte?raw'

describe('where the response goes', () => {
  // Before: in a 1024 px window the response got about 230 px beside an empty Params panel.
  it('is under the request in a narrow window by default', () => {
    expect(stacksResponse('auto', 760, 13)).toBe(true)
    expect(stacksResponse(undefined, 1180, 13)).toBe(false)
    expect(stacksResponse('auto', 1180, 20)).toBe(true)
  })

  it('stays where the person put it', () => {
    expect(stacksResponse('side-by-side', 760, 13)).toBe(false)
    expect(stacksResponse('side-by-side', 600, 13)).toBe(true)
    expect(stacksResponse('stacked', 1600, 13)).toBe(true)
  })

  it('is not moved before the editor is measured', () => {
    expect(stacksResponse('auto', 0, 13)).toBe(false)
  })

  it('keeps both on screen, with a handle between them', () => {
    expect(editor).toContain('<Splitter name="request-below" axis="y"')
    expect(editor).toContain('.panels.stacked { flex-direction: column; }')
  })
})
