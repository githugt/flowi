import { describe, expect, it } from 'vitest'
import { LIVE, backToLive, closeRunPanel, runPanelsOf, shownRunOf, toggleRunPanel, toggleShownRun } from './runpanels.svelte'
import editor from '../FlowEditor.svelte?raw'
import dock from '../OutputDock.svelte?raw'
import runs from '../RunsTab.svelte?raw'
import runMenu from '../RunMenu.svelte?raw'

describe('which run the steps and timeline panels show', () => {
  // Before: Steps and Timeline were toolbar toggles that could only show the last run.
  it('Given nothing is open When a run is chosen Then that panel shows it and the other stays closed', () => {
    toggleRunPanel('flow-a', 'steps', 'RUN1')

    expect(runPanelsOf('flow-a')).toEqual({ steps: 'RUN1', timeline: null })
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

    expect(runPanelsOf('flow-c')).toEqual({ steps: null, timeline: 'RUN1' })
    expect(runPanelsOf('flow-d')).toEqual({ steps: null, timeline: null })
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
    expect(editor).toContain('        {statuses}\n        {results}')
    expect(editor).toContain('saved={shown}')
    expect(editor).toContain('Back to live')
    expect(editor).toContain('disabled={!!shown}')
    expect(dock).toContain('SavedStepData')
    expect(runs).toContain('Show on canvas')
    expect(runMenu).toContain('{disabled}')
  })
})
