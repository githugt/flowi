import { describe, expect, it } from 'vitest'
import { menuPlace } from './menuplace'

describe('menuPlace', () => {
  it('puts the list under the field when there is room below', () => {
    const box = menuPlace({ left: 20, top: 100, bottom: 130, width: 300 }, 800)

    expect(box).toEqual({ left: 20, width: 300, top: 132 })
  })

  it('puts the list above the field near the bottom of the window, where there is more room above', () => {
    const box = menuPlace({ left: 20, top: 700, bottom: 730, width: 300 }, 800)

    expect(box).toEqual({ left: 20, width: 300, bottom: 102 })
  })

  it('keeps the list below when there is little room on both sides', () => {
    const box = menuPlace({ left: 0, top: 40, bottom: 70, width: 200 }, 200)

    expect(box.top).toBe(72)
    expect(box.bottom).toBeUndefined()
  })
})
