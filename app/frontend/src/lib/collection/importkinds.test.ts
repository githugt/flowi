import { describe, expect, it } from 'vitest'
import { DEFAULT_EXISTING, EXISTING_CHOICES, kindMarks } from './importkinds'
import wizard from '../../components/screens/ImportScreen.svelte?raw'
import offer from '../../components/request/PasteOffer.svelte?raw'

const ids = ['openapi', 'asyncapi', 'proto', 'arazzo', 'postman', 'bruno', 'insomnia', 'thunderclient', 'hoppscotch', 'openrpc', 'har', 'http', 'curl', 'mermaid']
const kinds = ids.map((id) => ({ id, label: id }))

describe('import kinds', () => {
  it('marks the 14 kinds and loses none', () => {
    // Before: one flat select of 14.
    expect(kindMarks(kinds).map((k) => k.id).sort()).toEqual([...ids].sort())
  })

  it('gives a kind it does not know a plain mark, at the end', () => {
    const marks = kindMarks([{ id: 'new-thing', label: 'New' }, { id: 'curl', label: 'curl command' }])

    expect(marks.map((m) => m.label)).toEqual(['curl', 'New'])
    expect(marks[1].icon).toBe('file')
  })

  it('has one default for existing files, used by the wizard and the paste offer', () => {
    // Before: the wizard stopped at an existing file and the paste offer kept it.
    expect(DEFAULT_EXISTING).toBe('skip')
    expect(EXISTING_CHOICES[0].id).toBe(DEFAULT_EXISTING)
    expect(wizard).toContain('$state(DEFAULT_EXISTING)')
    expect(offer).toContain('$state(DEFAULT_EXISTING)')
  })
})
