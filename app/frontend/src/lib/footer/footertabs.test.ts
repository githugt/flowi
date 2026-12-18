import { describe, expect, it } from 'vitest'
import { EVERYWHERE, MORE_WIDTH, editorKind, footerTabTone, fitTabs, inspectorMark, kindOfTab, switchKind, tabWidth, tabsFor, visibleTab, type FooterState, type FooterTab } from './footertabs'
import { footerDock, openFooterTab, toggleFooterTab, closeFooterPanel, footerShows } from './footerdock.svelte'

describe('which tabs the footer has', () => {
  it('Given a flow is in front Then the run inspector is beside Activity, and Results is not there', () => {
    expect(tabsFor('flow')).toEqual(['details', 'log', 'problems', 'history', 'activity', 'inspector'])
  })

  it('Given a request is in front Then Results is beside Activity, and the run inspector is not there', () => {
    expect(tabsFor('request')).toEqual(['details', 'log', 'problems', 'history', 'activity', 'results'])
  })

  it('Given a screen is in front Then only the window\'s own tabs are there', () => {
    expect(tabsFor('other')).toEqual(['details', 'log', 'problems', 'history', 'activity'])
    expect(editorKind('screen')).toBe('other')
    expect(editorKind('hooks')).toBe('other')
    expect(editorKind('flow')).toBe('flow')
    expect(editorKind('request')).toBe('request')
  })

  it('Given a tab of the other kind is open When it is drawn Then the panel is shut instead of showing a tab that is not there', () => {
    expect(visibleTab('inspector', 'request')).toBeNull()
    expect(visibleTab('results', 'request')).toBe('results')
    expect(visibleTab('activity', 'flow')).toBe('activity')
    expect(visibleTab(null, 'flow')).toBeNull()
  })

  it('Given the tabs Then only the inspector belongs to flows and only results to requests', () => {
    expect(kindOfTab('inspector')).toBe('flow')
    expect(kindOfTab('results')).toBe('request')
    expect(kindOfTab('problems')).toBeNull()
  })
})

describe('what each kind of editor had open', () => {
  const state = (open: FooterState['open'], last: FooterState['last'] = {}): FooterState => ({ open, last })

  it('Given the inspector is open on a flow When a request is brought to the front Then the panel shuts, and it is back with the flow', () => {
    const onRequest = switchKind(state('inspector'), 'flow', 'request')
    const back = switchKind(onRequest, 'request', 'flow')

    expect(onRequest.open).toBeNull()
    expect(back.open).toBe('inspector')
  })

  it('Given Results is open on a request and Problems on a flow When they swap Then each keeps its own tab', () => {
    const toFlow = switchKind(state('results', { flow: 'problems' }), 'request', 'flow')
    const toRequest = switchKind(toFlow, 'flow', 'request')

    expect(toFlow.open).toBe('problems')
    expect(toRequest.open).toBe('results')
  })

  it('Given a tab of the window\'s own is open When a kind never seen is brought to the front Then it stays open', () => {
    expect(switchKind(state('problems'), 'other', 'flow').open).toBe('problems')
  })

  it('Given the panel was shut on a kind When it is brought back Then it is shut, though another kind had it open', () => {
    const toFlow = switchKind(state(null), 'flow', 'request')
    const open = switchKind({ ...toFlow, open: 'activity' }, 'request', 'flow')

    expect(open.open).toBeNull()
  })

  it('Given the inspector was asked for before its flow was in front Then that flow brings it back, and the kind left is not given it', () => {
    // The Runs tab of a flow opens the inspector while the flow is already in front, but "Open the run" on Home opens it first.
    openFooterTab('inspector')
    const left = switchKind({ open: footerDock.open, last: footerDock.last }, 'request', 'flow')

    expect(left.open).toBe('inspector')
    expect(left.last.request).toBeNull()
  })

  it('Given the same kind Then nothing changes', () => {
    const s = state('details')

    expect(switchKind(s, 'flow', 'flow')).toBe(s)
  })
})

describe('the panel\'s own state', () => {
  it('Given a tab When its button is pressed twice Then the panel opens on it, then shuts', () => {
    closeFooterPanel()

    toggleFooterTab('activity')
    const opened = footerShows('activity')
    toggleFooterTab('activity')

    expect(opened).toBe(true)
    expect(footerDock.open).toBeNull()
  })

  it('Given Results is asked for Then it is put away for requests, whichever editor is in front', () => {
    openFooterTab('results')

    expect(footerDock.last.request).toBe('results')
  })
})

describe('the tabs that do not fit', () => {
  const ids = ['details', 'log', 'problems', 'history', 'activity', 'inspector']
  const widths = Object.fromEntries(ids.map((id) => [id, 100]))

  it('Given room for all of them Then all are tabs and there is no menu', () => {
    expect(fitTabs(ids, widths, 600, [])).toEqual({ shown: ids, hidden: [] })
  })

  it('Given too little room Then the tabs go from the right into the menu, and the menu button has its room', () => {
    const { shown, hidden } = fitTabs(ids, widths, 400, [])

    expect(shown).toEqual(['details', 'log', 'problems'])
    expect(hidden).toEqual(['history', 'activity', 'inspector'])
    expect(shown.length * 100 + MORE_WIDTH).toBeLessThanOrEqual(400)
  })

  it('Given the kind\'s own tab and the one in front Then they stay tabs however narrow it gets', () => {
    const { shown, hidden } = fitTabs(ids, widths, 120, ['inspector', 'log'])

    expect(shown).toEqual(['log', 'inspector'])
    expect(hidden).toEqual(['details', 'problems', 'history', 'activity'])
  })

  it('Given a label and a mark Then a tab with a mark is wider than the same one without', () => {
    expect(tabWidth('Results', true)).toBeGreaterThan(tabWidth('Results', false))
    expect(tabWidth('Response history', false)).toBeGreaterThan(tabWidth('Details', false))
  })
})

describe('the mark on the run inspector\'s tab', () => {
  it('Given no flow or no run Then there is no mark', () => {
    expect(inspectorMark(undefined)).toBe('')
    expect(inspectorMark({ running: false, failed: false, statuses: {} })).toBe('')
  })

  it('Given a run going on Then it is marked as running, whatever it did so far', () => {
    expect(inspectorMark({ running: true, runId: 'r1', failed: true, statuses: { a: 'failed' } })).toBe('run')
  })

  it('Given a finished run Then a failed step makes a failure mark, and otherwise it passed', () => {
    expect(inspectorMark({ running: false, runId: 'r1', failed: true, statuses: { a: 'passed', b: 'failed' } })).toBe('fail')
    expect(inspectorMark({ running: false, runId: 'r1', failed: true, statuses: { a: 'passed', b: 'error' } })).toBe('fail')
    expect(inspectorMark({ running: false, runId: 'r1', failed: false, statuses: { a: 'passed', b: 'skipped' } })).toBe('ok')
  })
})

describe('footerTabTone', () => {
  it('gives every footer tab one of the icon colours, never red, which means fail', () => {
    const tabs: FooterTab[] = ['details', 'log', 'problems', 'history', 'activity', 'inspector', 'results']

    for (const t of tabs) expect(footerTabTone(t), t).toMatch(/^var\(--ic-(blue|sky|teal|green|amber|pink|purple)\)$/)
  })

  it('tells the five tabs that are always there apart', () => {
    const tones = EVERYWHERE.map((t) => footerTabTone(t))

    expect(new Set(tones).size).toBe(EVERYWHERE.length)
  })
})
