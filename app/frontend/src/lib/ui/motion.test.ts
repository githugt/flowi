// @vitest-environment happy-dom
import { afterEach, describe, expect, it } from 'vitest'
import { arrived, bezier, changed, dock, drawer, fold, pop, room, row, sheet, statusTone, tokenEase, tokenMs, veil } from './motion'
import { tabLive, tabLiveWords } from '$lib/app/tablive'

// The motion helpers read the tokens of app.css from the page. A test sets them on the root, as the sheet does.
const root = document.documentElement
const setTokens = (t: Record<string, string>) => Object.entries(t).forEach(([k, v]) => root.style.setProperty(k, v))
afterEach(() => root.removeAttribute('style'))

describe('motion tokens', () => {
  it('reads a duration token in milliseconds, and 0 when it is zeroed (reduced motion) or missing', () => {
    setTokens({ '--t-base': '180ms', '--t-fast': '0ms' })

    expect(tokenMs('--t-base')).toBe(180)
    expect(tokenMs('--t-fast')).toBe(0)
    expect(tokenMs('--t-nothing')).toBe(0)
  })

  it('solves a cubic-bezier from the token, so a curve is changed in app.css and nowhere else', () => {
    setTokens({ '--ease-inout': 'cubic-bezier(.4, 0, .2, 1)' })
    const ease = tokenEase('--ease-inout')

    expect(ease(0)).toBe(0)
    expect(ease(1)).toBe(1)
    // slow at both ends, quick in the middle: below the line early, above it late
    expect(ease(0.1)).toBeLessThan(0.1)
    expect(ease(0.9)).toBeGreaterThan(0.9)
    expect(ease(0.5)).toBeCloseTo(bezier(0.4, 0, 0.2, 1)(0.5), 6)
  })

  it('reads the shortest form a built stylesheet writes, 180ms as .18s', () => {
    setTokens({ '--t-base': '.18s', '--t-fast': '0s' })

    expect(tokenMs('--t-base')).toBe(180)
    expect(tokenMs('--t-fast')).toBe(0)
  })

  it('goes straight when the token is not a bezier', () => {
    setTokens({ '--ease-x': 'ease' })

    expect(tokenEase('--ease-x')(0.3)).toBe(0.3)
  })
})

describe('a tab opening and closing', () => {
  const tab = () => {
    const el = document.createElement('div')
    Object.defineProperty(el, 'offsetWidth', { value: 120 })
    return el
  }

  it('grows from nothing to its width with the base duration', () => {
    setTokens({ '--t-base': '180ms', '--ease-inout': 'cubic-bezier(.4, 0, .2, 1)' })

    const t = room(tab(), {}, { direction: 'in' })

    expect(t.duration).toBe(180)
    expect(t.css?.(0, 1)).toContain('max-width: 0px')
    expect(t.css?.(1, 0)).toContain('max-width: 120px')
    expect(t.css?.(0.5, 0.5)).toContain('opacity: 0.5')
  })

  it('does not run under reduced motion, where the token is 0, nor for a restored session', () => {
    setTokens({ '--t-base': '0ms' })
    const el = tab()

    expect(room(el, {}, { direction: 'in' }).duration).toBe(0)
    setTokens({ '--t-base': '180ms' })
    expect(room(el, { quiet: true }, { direction: 'in' }).duration).toBe(0)
    // Before: nothing here ended a transition that never ran, so the title stayed unable to shrink.
    expect(el.dataset.moving).toBeUndefined()
  })

  it('keeps the title at full size only while it opens, and blocks clicks on a tab that is leaving', () => {
    setTokens({ '--t-base': '180ms' })
    const opening = tab()
    const leaving = tab()

    room(opening, {}, { direction: 'in' })
    expect(opening.dataset.moving).toBe('')
    opening.dispatchEvent(new Event('introend'))
    expect(opening.dataset.moving).toBeUndefined()

    room(leaving, {}, { direction: 'out' })
    expect(leaving.inert).toBe(true)
    // Before: the title of a closing tab shrank to an ellipsis while its width ran out.
    expect(leaving.dataset.moving).toBe('')
  })
})

describe('a row coming and going', () => {
  // A row of a list: 100 px of content in 14 px of padding and a 1 px top border, as the schedule rows are.
  const listed = (boxSizing: string) => {
    const el = document.createElement('div')
    el.style.cssText = `box-sizing: ${boxSizing}; padding: 14px 18px; border-top: 1px solid black;`
    document.body.append(el)
    Object.defineProperty(el, 'offsetHeight', { value: 129 })
    return el
  }
  afterEach(() => (document.body.innerHTML = ''))

  it('opens its place over the base duration, with the padding and the border closing with the height', () => {
    setTokens({ '--t-base': '180ms', '--ease-inout': 'cubic-bezier(.4, 0, .2, 1)' })

    const t = row(listed('content-box'), {}, { direction: 'in' })

    expect(t.duration).toBe(180)
    expect(t.css?.(0, 1)).toContain('height: 0px')
    expect(t.css?.(0, 1)).toContain('padding-top: 0px')
    expect(t.css?.(0, 1)).toContain('border-top-width: 0px')
    // the content box is the offset height less 14 + 14 padding and the 1 px border
    expect(t.css?.(1, 0)).toContain('height: 100px')
    expect(t.css?.(1, 0)).toContain('padding-top: 14px')
  })

  it('closes a border-box row by its whole height, since the padding is inside it', () => {
    setTokens({ '--t-base': '180ms' })

    expect(row(listed('border-box')).css?.(1, 0)).toContain('height: 129px')
  })

  it('does not run under reduced motion (the token is 0) nor when asked to be quiet, which is how the first list is drawn', () => {
    setTokens({ '--t-base': '0ms' })
    expect(row(listed('content-box')).duration).toBe(0)
    setTokens({ '--t-base': '180ms' })

    expect(row(listed('content-box'), { quiet: true }).duration).toBe(0)
  })

  it('takes the list gap and slides sideways when it leaves, and blocks clicks on a row that is leaving', () => {
    setTokens({ '--t-base': '180ms' })
    const leaving = listed('content-box')

    const t = row(leaving, { gap: 8, slide: 16 }, { direction: 'out' })

    expect(leaving.inert).toBe(true)
    expect(t.css?.(1, 0)).toContain('margin-bottom: 0px')
    expect(t.css?.(0, 1)).toContain('margin-bottom: -8px')
    expect(t.css?.(0, 1)).toContain('translateX(16px)')
    expect(row(listed('content-box'), {}, { direction: 'in' }).css?.(0, 1)).not.toContain('margin-bottom')
  })
})

describe('a dock opening', () => {
  it('slides up from under the pane over the slow duration, and is still under reduced motion or when quiet', () => {
    // Before: it rose 10 px while it faded in, over the base duration (180 ms); the mockup's dock slides in whole over 280 ms.
    setTokens({ '--t-slow': '280ms', '--ease-out': 'cubic-bezier(.2, .8, .2, 1)' })

    const t = dock(document.createElement('div'))

    expect(t.duration).toBe(280)
    expect(t.css?.(0, 1)).toBe('transform: translateY(100%);')
    expect(t.css?.(1, 0)).toBe('transform: translateY(0%);')
    expect(dock(document.createElement('div'), { quiet: true }).duration).toBe(0)
    setTokens({ '--t-slow': '0ms' })
    expect(dock(document.createElement('div')).duration).toBe(0)
  })
})

describe('a drawer over the foot of a pane', () => {
  it('comes up from behind its strip over the slow duration, clipped below the strip, and goes back quicker', () => {
    setTokens({ '--t-fast': '120ms', '--t-slow': '280ms', '--ease-out': 'cubic-bezier(.2, .8, .2, 1)', '--ease-in': 'cubic-bezier(.4, 0, 1, 1)' })

    const opening = sheet(document.createElement('div'), {}, { direction: 'in' })
    const going = sheet(document.createElement('div'), {}, { direction: 'out' })

    expect(opening.duration).toBe(280)
    expect(going.duration).toBe(120)
    expect(opening.css?.(0, 1)).toBe('transform: translateY(100%); clip-path: inset(-40px -40px calc(100% - 0px) -40px);')
    expect(opening.css?.(1, 0)).toBe('transform: translateY(0%); clip-path: inset(-40px -40px calc(0% - 40px) -40px);')
    expect(sheet(document.createElement('div'), { quiet: true }).duration).toBe(0)
    expect(sheet(document.createElement('div'), { quiet: true }).css).toBeUndefined()
  })

  it('is inert while it leaves, so a click cannot land on it', () => {
    const el = document.createElement('div')

    sheet(el, {}, { direction: 'out' })

    expect(el.inert).toBe(true)
  })
})

describe('a dialog leaving', () => {
  it('fades and shrinks a little (the box) over the fast duration while the layer just fades, and is instant under reduced motion', () => {
    // Before: a dialog and its layer vanished in one frame.
    setTokens({ '--t-fast': '120ms', '--ease-in': 'cubic-bezier(.4, 0, 1, 1)' })

    const box = pop(document.createElement('div'))
    const layer = veil(document.createElement('div'))

    expect(box.duration).toBe(120)
    expect(box.css?.(0, 1)).toBe('opacity: 0; transform: translateY(5px) scale(0.98);')
    expect(layer.css?.(0.5, 0.5)).toBe('opacity: 0.5;')
    setTokens({ '--t-fast': '0ms' })
    expect(pop(document.createElement('div')).duration).toBe(0)
  })
})

describe('a status that changes', () => {
  it('tones a pass green, a failure red and anything else in the accent', () => {
    expect(statusTone('passed')).toBe('ok')
    expect(statusTone('failed')).toBe('bad')
    expect(statusTone('error')).toBe('bad')
    expect(statusTone('running')).toBe('')
  })

  it('marks the row only when the status changes after it was drawn, and again when it changes twice', () => {
    const el = document.createElement('li')
    const action = changed(el, 'running')

    expect(el.dataset.changed).toBeUndefined()
    action.update('running')
    expect(el.dataset.changed).toBeUndefined()
    action.update('failed')
    expect(el.dataset.changed).toBe('bad')
    action.update('passed')
    expect(el.dataset.changed).toBe('ok')
  })

  it('washes a row that arrives while the list is open, not the rows it opened with', () => {
    const fresh = document.createElement('div')
    const first = document.createElement('div')

    arrived(fresh)
    arrived(first, { quiet: true })

    expect(fresh.classList.contains('arrived')).toBe(true)
    expect(first.classList.contains('arrived')).toBe(false)
  })
})

describe('a group of the tree closing', () => {
  const group = () => {
    const el = document.createElement('div')
    Object.defineProperty(el, 'offsetHeight', { value: 104 })
    return el
  }

  it('rolls its height up and fades over the fast duration, quicker than the opening', () => {
    setTokens({ '--t-fast': '120ms', '--t-base': '180ms' })

    const t = fold(group())

    expect(t.duration).toBe(120)
    expect(t.css?.(1, 0)).toBe('overflow: hidden; height: 104px; opacity: 1;')
    expect(t.css?.(0.5, 0.5)).toBe('overflow: hidden; height: 52px; opacity: 0.5;')
  })

  it('does not run for a long group or a search that ended (quiet), nor under reduced motion', () => {
    setTokens({ '--t-fast': '120ms' })
    expect(fold(group(), { quiet: true }).duration).toBe(0)
    setTokens({ '--t-fast': '0ms' })

    expect(fold(group()).duration).toBe(0)
  })
})

describe('the dot on a live tab', () => {
  it('is live for an open connection and running for a running flow, and for nothing else', () => {
    const lives = { a: { state: 'open' }, b: { state: 'connecting' }, c: { state: 'ended' } }
    const flows = { f: { run: { running: true } }, g: { run: { running: false } } } as never

    expect(tabLive('a', lives, flows)).toBe('live')
    expect(tabLive('b', lives, flows)).toBe('')
    expect(tabLive('c', lives, flows)).toBe('')
    expect(tabLive('f', lives, flows)).toBe('running')
    expect(tabLive('g', lives, flows)).toBe('')
    expect(tabLive('nothing', lives, flows)).toBe('')
  })

  it('has words for a screen reader', () => {
    expect(tabLiveWords('live')).toBe('Connection open')
    expect(tabLiveWords('running')).toBe('Running')
    expect(tabLiveWords('')).toBe('')
  })
})

describe('the sidebar unfolding', () => {
  const side = () => {
    const el = document.createElement('div')
    Object.defineProperty(el, 'offsetWidth', { value: 260 })
    return el
  }

  it('slides in from the left edge over the slow duration, by its own width', () => {
    setTokens({ '--t-slow': '300ms', '--ease-out': 'ease' })

    const t = drawer(side())

    expect(t.duration).toBe(300)
    expect(t.css?.(0, 1)).toBe('margin-left: -260px;')
    expect(t.css?.(1, 0)).toBe('margin-left: 0px;')
  })

  it('does not run under reduced motion, nor when it is told to be quiet', () => {
    setTokens({ '--t-slow': '0ms' })
    expect(drawer(side()).duration).toBe(0)
    expect(drawer(side()).css).toBeUndefined()
    setTokens({ '--t-slow': '300ms' })
    expect(drawer(side(), { quiet: true }).duration).toBe(0)
  })
})
