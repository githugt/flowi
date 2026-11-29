import { describe, expect, it } from 'vitest'
import response from '../ResponsePane.svelte?raw'
import editor from '../RequestEditor.svelte?raw'

describe('a send that failed while an older response is shown', () => {
  it('should say so in a banner above the response and dim the old one', () => {
    // Before: the old response and its green pill stayed, and the reason was a small muted line that was not shown at
    // all when the old response had notes of its own.
    expect(response).toContain('class="refused" role="alert"')
    expect(response).toContain('The last send failed.')
    expect(response).toContain('class:stale={!!view.sendError}')
    expect(response).not.toContain('Notes from the send')
  })

  it('should date the response that is still shown', () => {
    expect(response).toMatch(/Below is the previous response\{r\.at \? `, from \$\{r\.at\}` : ''\}/)
  })
})

describe('the keys that send and save in the request editor', () => {
  it('should write what is typed before they act, and not start a send while one runs', () => {
    // Before: Ctrl+Enter and Ctrl+S used the value Go had, and Enter in the address bar started a second send.
    expect(editor).toContain('await settleEdits()')
    expect(editor).toMatch(/if \(view\.sending \|\| pending \|\| settling\) return/)
  })
})
