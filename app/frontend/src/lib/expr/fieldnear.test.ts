// @vitest-environment happy-dom
import { afterEach, describe, expect, it } from 'vitest'
import { fieldBelow } from './fieldnear'

// happy-dom draws nothing, so each element is given the place it would have.
function at(el: Element, top: number) {
  el.getBoundingClientRect = () => ({ top, bottom: top + 20, left: 0, right: 100, width: 100, height: 20, x: 0, y: top, toJSON() {} }) as DOMRect
  el.getClientRects = () => [{}] as unknown as DOMRectList
  return el
}

function pane(html: string): HTMLElement {
  document.body.innerHTML = `<input id="url"><div id="pane" style="overflow-y: auto">${html}</div>`
  at(document.getElementById('url')!, 10)
  return document.getElementById('pane')!
}

afterEach(() => (document.body.innerHTML = ''))

describe('a field after the help "?"', () => {
  it('is found when the pane has an input below the ?', () => {
    const p = pane('<p><button id="q"></button></p><input id="row">')
    at(p.querySelector('#q')!, 100)
    at(p.querySelector('#row')!, 140)
    expect(fieldBelow(p.querySelector<HTMLElement>('#q')!)).toBe(true)
  })

  it('is found in a textarea or an editor of the code kind', () => {
    const p = pane('<p><button id="q"></button></p><div contenteditable="true" id="cm"></div>')
    at(p.querySelector('#q')!, 100)
    at(p.querySelector('#cm')!, 140)
    expect(fieldBelow(p.querySelector<HTMLElement>('#q')!)).toBe(true)
  })

  it('is not found for an empty list that has only an Add button, even with the address bar above it', () => {
    // Before: the help opened on the far side of the window here, though there was nothing to write.
    const p = pane('<p><button id="q"></button></p><button id="add">Add</button>')
    at(p.querySelector('#q')!, 100)
    expect(fieldBelow(p.querySelector<HTMLElement>('#q')!)).toBe(false)
  })

  it('does not count a field above the ?, a checkbox, or one that is not shown', () => {
    const p = pane('<input id="above"><p><button id="q"></button></p><input type="checkbox" id="box"><input id="hidden">')
    at(p.querySelector('#above')!, 60)
    at(p.querySelector('#q')!, 100)
    at(p.querySelector('#box')!, 140)
    p.querySelector<HTMLElement>('#hidden')!.getBoundingClientRect = () => ({ top: 200 }) as DOMRect
    p.querySelector<HTMLElement>('#hidden')!.getClientRects = () => [] as unknown as DOMRectList
    expect(fieldBelow(p.querySelector<HTMLElement>('#q')!)).toBe(false)
  })
})
