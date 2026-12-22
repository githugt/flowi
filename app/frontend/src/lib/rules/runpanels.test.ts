// @vitest-environment happy-dom
import { describe, expect, it } from 'vitest'
import { LIVE, backToLive, closeRunPanel, dockPrefsOf, inspectorOpen, openRunPanel, runPanelsOf, setDockPrefs, shownRunOf, toggleInspector, toggleRunPanel, toggleShownRun } from '$lib/run/runpanels.svelte'
import { closeFooterPanel, footerDock, footerShows } from '$lib/footer/footerdock.svelte'
import footer from '../../components/shell/Footer.svelte?raw'
import editor from '../../components/flow/FlowEditor.svelte?raw'
import dock from '../../components/step/OutputDock.svelte?raw'
import runs from '../../components/run/RunsTab.svelte?raw'
import runMenu from '../../components/run/RunMenu.svelte?raw'

describe('which run the steps and timeline panels show', () => {
  // Before: Steps and Timeline were toolbar toggles that could only show the last run.
  it('Given nothing is open When a run is chosen Then that panel shows it and the other stays closed', () => {
    toggleRunPanel('flow-a', 'steps', 'RUN1')

    expect(runPanelsOf('flow-a')).toEqual({ steps: 'RUN1', timeline: null, inspector: null })
  })

  it('Given a panel shows a run When the same run is chosen again Then it closes, and another run replaces it', () => {
    toggleRunPanel('flow-b', 'timeline', LIVE)
    toggleRunPanel('flow-b', 'timeline', 'RUN2')
    const replaced = runPanelsOf('flow-b').timeline
    toggleRunPanel('flow-b', 'timeline', 'RUN2')

    expect(replaced).toBe('RUN2')
    expect(runPanelsOf('flow-b').timeline).toBeNull()
  })

  it('Given a flow with its own panels When another flow opens one Then they do not share it, and close leaves the other panel', () => {
    toggleRunPanel('flow-c', 'steps', 'RUN1')
    toggleRunPanel('flow-c', 'timeline', 'RUN1')
    closeRunPanel('flow-c', 'steps')

    expect(runPanelsOf('flow-c')).toEqual({ steps: null, timeline: 'RUN1', inspector: null })
    expect(runPanelsOf('flow-d')).toEqual({ steps: null, timeline: null, inspector: null })
  })
})

describe('the run inspector panel', () => {
  // Before: the Steps and Timeline panels showed a run, but nothing read it against the last green one.
  it('Given the inspector is open on a run When a failed run opens it again Then it shows the new run and stays open', () => {
    openRunPanel('flow-h', 'inspector', 'RUN1')
    openRunPanel('flow-h', 'inspector', LIVE)
    openRunPanel('flow-h', 'inspector', LIVE)

    expect(runPanelsOf('flow-h')).toEqual({ steps: null, timeline: null, inspector: LIVE })
  })

  // Before: toggling the inspector for the run it showed closed it (and removed the run from the flow), and it was a drawer under the canvas.
  it('Given the inspector is open in the footer When it is toggled for the same run Then the panel shuts, the run stays chosen, and other panels are left alone', () => {
    toggleRunPanel('flow-i', 'steps', 'RUN1')
    openRunPanel('flow-i', 'inspector', 'RUN2')
    const opened = footerShows('inspector')
    toggleRunPanel('flow-i', 'inspector', 'RUN2')

    expect(opened).toBe(true)
    expect(footerDock.open).toBeNull()
    expect(runPanelsOf('flow-i')).toEqual({ steps: 'RUN1', timeline: null, inspector: 'RUN2' })
  })
})

describe('opening the inspector in the footer', () => {
  it('Given the panel is shut When any entry point opens the inspector Then the footer is open on its tab', () => {
    closeFooterPanel()

    openRunPanel('flow-j', 'inspector', LIVE)

    expect(footerDock.open).toBe('inspector')
    expect(footerDock.last.flow).toBe('inspector')
  })

  it('Given the footer shows another tab When the visible button is pressed Then it comes to the inspector, then shuts the panel', () => {
    footerDock.open = 'problems'

    toggleInspector('flow-k', LIVE)
    const opened = inspectorOpen('flow-k', LIVE)
    toggleInspector('flow-k', LIVE)

    expect(opened).toBe(true)
    expect(footerDock.open).toBeNull()
    expect(runPanelsOf('flow-k').inspector).toBe(LIVE)
  })

  it('Given the inspector shows one run When another run is asked for Then the panel stays open and shows that one', () => {
    openRunPanel('flow-l', 'inspector', LIVE)

    toggleInspector('flow-l', 'RUN9')

    expect(footerDock.open).toBe('inspector')
    expect(runPanelsOf('flow-l').inspector).toBe('RUN9')
    expect(inspectorOpen('flow-l', LIVE)).toBe(false)
  })

  it('Given a flow where no run was chosen When the footer shows its inspector Then it reads the latest run', () => {
    closeFooterPanel()
    footerDock.open = 'inspector'

    expect(inspectorOpen('flow-m', LIVE)).toBe(true)
    expect(inspectorOpen('flow-m', 'RUN1')).toBe(false)
  })

  it('Given the inspector was set to read against the previous run When the footer is built again Then it finds it as left, and other flows are not affected', () => {
    setDockPrefs('flow-n', { compare: 'previous', tab: 'checks' })

    expect(dockPrefsOf('flow-n')).toEqual({ compare: 'previous', filter: 'all', tab: 'checks' })
    expect(dockPrefsOf('flow-o')).toEqual({ compare: 'green', filter: 'all', tab: 'io' })
  })

  it('wires the footer to read the run chosen for the flow', () => {
    expect(footer).toContain('runPanelsOf(flow.node).inspector ?? LIVE')
  })
})

describe('the run drawn on the canvas', () => {
  // Before: a reopened flow had no colours or boxes even with 50 saved runs.
  it('Given the canvas is live When a saved run is shown Then it is that run until the same one is chosen again or Back to live', () => {
    const live = shownRunOf('flow-e')
    toggleShownRun('flow-e', 'RUN1')
    const first = shownRunOf('flow-e')
    toggleShownRun('flow-e', 'RUN2')
    const second = shownRunOf('flow-e')
    toggleShownRun('flow-e', 'RUN2')
    const off = shownRunOf('flow-e')
    toggleShownRun('flow-e', 'RUN1')
    backToLive('flow-e')

    expect([live, first, second, off, shownRunOf('flow-e')]).toEqual([null, 'RUN1', 'RUN2', null, null])
  })

  it('Given two flows When one shows a run Then the other stays live', () => {
    toggleShownRun('flow-f', 'RUN1')

    expect(shownRunOf('flow-g')).toBeNull()
  })

  it('Given the wiring Then the canvas takes the run, the box asks for its record, the Runs tab offers it and Run waits', () => {
    expect(editor).toContain('        statuses={dense(statuses)}\n        results={dense(results)}')
    expect(editor).toContain('saved={shown}')
    expect(editor).toContain('Back to live')
    expect(editor).toContain('disabled={!!shown}')
    expect(dock).toContain('SavedStepData')
    expect(runs).toContain('Show on canvas cards')
    expect(runMenu).toContain('{disabled}')
  })
})
