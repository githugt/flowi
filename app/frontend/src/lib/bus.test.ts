import { describe, expect, it, vi } from 'vitest'
import { emit, on } from './bus'

describe('the command bus', () => {
  it('tells every listener, with the payload', () => {
    const a = vi.fn()
    const b = vi.fn()
    const offA = on('panel', a)
    const offB = on('panel', b)

    emit('panel', 'Code')

    expect(a).toHaveBeenCalledWith('Code')
    expect(b).toHaveBeenCalledWith('Code')
    offA()
    offB()
  })

  it('stops telling a listener that unsubscribed, and does not replay to a late one', () => {
    const early = vi.fn()
    const late = vi.fn()
    const off = on('send', early)
    emit('send')

    off()
    on('send', late)()
    emit('send')

    expect(early).toHaveBeenCalledTimes(1)
    expect(late).not.toHaveBeenCalled()
  })
})
