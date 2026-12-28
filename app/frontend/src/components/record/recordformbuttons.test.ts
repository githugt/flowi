import { describe, expect, it } from 'vitest'
import setup from './RecordSetup.svelte?raw'
import pipe from './RecordPipe.svelte?raw'
import rules from './RecordRules.svelte?raw'

// Before: "+ add" under Leave out had no type, so inside the setup form it was a submit button: with the API and the
// collection filled in, clicking it started recording. The same went for the API suggestions and the rule chips.
describe('the buttons in the Record setup form', () => {
  it('should each say what type they are, so only Start recording submits', () => {
    const untyped: string[] = []
    for (const [name, src] of Object.entries({ 'RecordSetup.svelte': setup, 'RecordPipe.svelte': pipe, 'RecordRules.svelte': rules })) {
      src.split('\n').forEach((line, i) => {
        if (/<(Icon)?Button\b/.test(line) && !/\btype=/.test(line)) untyped.push(`${name}:${i + 1}`)
      })
    }
    expect(untyped).toEqual([])
    expect(setup.match(/type="submit"/g)).toHaveLength(1)
  })
})
