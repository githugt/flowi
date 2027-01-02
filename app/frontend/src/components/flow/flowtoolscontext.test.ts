import { describe, expect, it } from 'vitest'
import tools from './FlowTools.svelte?raw'

// Before: the matrix, access and drift dialogs ran in the engine's default environment, with no inputs and no question
// before writing to a protected environment.
describe('the flow checks say where they run and ask first', () => {
  it('should show the environment and inputs in all three dialogs', () => {
    expect(tools.match(/<CheckHeader /g)).toHaveLength(3)
  })

  it('should send the inputs the person gave, not an empty set', () => {
    expect(tools).toContain('FlowService.RunMatrix(node, dims, given())')
    expect(tools).toContain('FlowService.CheckAccess(node, owner, others, stepsChosen, given())')
    expect(tools).toMatch(/FlowService\.CheckDrift\(node, '', [^)]*\], given\(\)\)/)
    expect(tools).not.toContain(', {})')
  })

  it('should ask before a run in a protected environment, naming how many times the check runs the flow', () => {
    expect(tools).toContain('async function guarded(')
    expect(tools).toContain('FlowService.Writes(node)')
    expect(tools).toMatch(/runMatrix = \(only: number\[\] = \[\]\) => {[^}]*return guarded\(checkEnvs\(byEnv, selectedEnv\)/)
    expect(tools).toMatch(/runAccess = \(\) =>\s*guarded\(/)
    expect(tools).toMatch(/runDrift = \(\) =>\s*guarded\(/)
  })

  it('should keep Run off until the required inputs have a value', () => {
    expect(tools.match(/needsValues/g)!.length).toBeGreaterThanOrEqual(7)
  })
})
