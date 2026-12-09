import { describe, expect, it } from 'vitest'
import { forgetNodeUi, nodeUi, setNodeUi } from './nodeui'

const noResponse = { respTab: '', respSection: '', respFormat: '', respQuery: '', respPicked: '', respScroll: 0, respFold: null, respOnlyChanges: false, respBaseline: 0 }

describe('nodeUi', () => {
  it('starts every node at the first section with all hooks', () => {
    expect(nodeUi('r:new')).toEqual({ ...noResponse, section: '', stepSection: '', hooks: 'all', replay: false })
  })
  it('keeps what was set for a node, apart from other nodes', () => {
    // Before: the editor remounted on a tab switch and every one of these went back to its first value.
    setNodeUi('r:a', { hooks: 'none' })
    setNodeUi('r:a', { section: 'Headers' })

    expect(nodeUi('r:a')).toEqual({ ...noResponse, section: 'Headers', stepSection: '', hooks: 'none', replay: false })
    expect(nodeUi('r:b').hooks).toBe('all')
  })
  it('keeps the folds of the response tree for the response they were made on', () => {
    // Before: a tab switch folded every branch back to the first two levels.
    setNodeUi('r:f', { respFold: { at: '10:01:02', all: null, open: { '$.items': false, '$.meta': true } } })

    expect(nodeUi('r:f').respFold).toEqual({ at: '10:01:02', all: null, open: { '$.items': false, '$.meta': true } })
    expect(nodeUi('r:g').respFold).toBeNull()
  })
  it('hands out a copy', () => {
    setNodeUi('r:c', { replay: true })
    const copy = nodeUi('r:c')
    copy.replay = false

    expect(nodeUi('r:c').replay).toBe(true)
  })
  it('keeps what the response pane showed, so a tab switch does not reset it', () => {
    // Before: the response tab, the body format, the search, the picked node and the scroll all started over.
    setNodeUi('r:e', { respTab: 'timing', respFormat: 'json', respQuery: 'id', respPicked: '$.a', respScroll: 120 })

    expect(nodeUi('r:e')).toMatchObject({ respTab: 'timing', respFormat: 'json', respQuery: 'id', respPicked: '$.a', respScroll: 120 })
  })
  it('keeps the only-changes view of the response tree, so a tab switch does not undo it', () => {
    // Before: the view of only what changed would have gone back to the whole body on every tab switch.
    setNodeUi('r:o', { respOnlyChanges: true })

    expect(nodeUi('r:o').respOnlyChanges).toBe(true)
    expect(nodeUi('r:p').respOnlyChanges).toBe(false)
  })
  it('forgets a closed node', () => {
    setNodeUi('r:d', { hooks: 'skip-pre' })
    forgetNodeUi('r:d')

    expect(nodeUi('r:d').hooks).toBe('all')
  })
})
