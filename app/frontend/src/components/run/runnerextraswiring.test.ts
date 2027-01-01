import { describe, expect, it } from 'vitest'
import list from './RunnerList.svelte?raw'
import dryRun from './RunnerDryRun.svelte?raw'
import k6 from './RunnerK6.svelte?raw'
import settings from './RunnerSettings.svelte?raw'
import screen from '../screens/RunnerScreen.svelte?raw'

describe('Runner step-through, dry run, rerun, comparison and k6', () => {
  // Before: the Run window could only run the whole list, or stop it.
  it('offers a stepped start and sends the next step from the main button', () => {
    expect(screen).toContain('RunnerService.StartStepped(confirmed)')
    expect(screen).toMatch(/case 'next':\s*void act\(RunnerService\.Next\(\)\)/)
    expect(screen).toContain('RunnerService.RunRest()')
    expect(list).toContain('view.held === r.id')
  })

  it('shows a dry run and a k6 script in dialogs, from the list being set up', () => {
    expect(screen).toContain('RunnerService.DryRun()')
    expect(screen).toContain('RunnerService.K6()')
    expect(k6).toContain('RunnerService.SaveK6(k6.file, k6.script)')
    expect(dryRun).toContain('nothing was sent')
  })

  it('offers to run the failed steps again and says what changed since the run before', () => {
    expect(screen).toContain('{#if finished && view?.result?.failed}<Button type="button" onclick={() => void rerunFailed()}')
    expect(settings).toContain('{result.compared}')
    expect(list).toContain('{res.was}')
  })
})
