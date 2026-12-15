// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { drawsOwnFrame } from './ownframe'

describe('the window frame the page draws', () => {
  it('Given the address the window opens with When read Then it draws its buttons', () => {
    expect(drawsOwnFrame('?frame=own')).toBe(true)
  })

  it('Given no such word, a browser tab or macOS When read Then it draws none', () => {
    expect(drawsOwnFrame('')).toBe(false)
    expect(drawsOwnFrame('?frame=system')).toBe(false)
  })
})

describe('the corners of the window', () => {
  it('Given the clear window When marked Then the page rounds the corners itself', async () => {
    const { markFrame } = await import('./ownframe')
    const root = document.createElement('div')

    markFrame(root, '?frame=own&round=1')

    expect(root.dataset.frame).toBe('own')
    expect('round' in root.dataset).toBe(true)
  })

  it('Given a window that keeps the system corners or a browser When marked Then nothing is set', async () => {
    const { markFrame } = await import('./ownframe')
    const a = document.createElement('div')
    const b = document.createElement('div')

    markFrame(a, '?frame=own')
    markFrame(b, '')

    expect('round' in a.dataset).toBe(false)
    expect(a.dataset.frame).toBe('own')
    expect(b.dataset.frame).toBeUndefined()
  })
})
