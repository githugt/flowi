import { describe, expect, it } from 'vitest'
import { AUTOMATIC, PERSONAS, personaById, personaFor, workspaceSeed } from './persona'
import art from '../../components/display/WorkspaceAvatar.svelte?raw'

describe('personaFor', () => {
  it('gives a workspace the same character every time', () => {
    expect(personaFor('default-workspace')).toEqual(personaFor('default-workspace'))
  })

  it('uses every character of the automatic set, so a person with many workspaces sees the whole of it', () => {
    const seen = new Set(Array.from({ length: 400 }, (_, i) => personaFor(`workspace-${i}`).id))

    expect(seen).toEqual(new Set(PERSONAS.slice(0, AUTOMATIC).map((p) => p.id)))
  })

  it('keeps the automatic character of the workspaces that had one before the set grew', () => {
    // Before the picker there were twelve characters and the hash picked among them: a longer list must not move anyone.
    expect(personaFor('default-workspace').id).toBe('penguin')
    expect(personaFor('demo-shop').id).toBe('frog')
    expect(personaFor('acme-api').id).toBe('wizard')
  })

  it('gives the character that was chosen, whatever the folder name hashes to', () => {
    expect(personaFor('default-workspace', 'dragon').id).toBe('dragon')
  })

  it('falls back to the automatic character for a choice it does not know, or none', () => {
    expect(personaFor('acme-api', 'from-a-newer-version').id).toBe('wizard')
    expect(personaFor('acme-api', '').id).toBe('wizard')
    expect(personaById('nope')).toBeUndefined()
    expect(personaById(undefined)).toBeUndefined()
  })

  it('does not hand out the same character to a run of numbered workspaces more than a few times in a row', () => {
    const run = Array.from({ length: 12 }, (_, i) => personaFor(`team-${i}`).id)

    expect(new Set(run).size).toBeGreaterThanOrEqual(6)
  })

  it('copes with an empty seed', () => {
    expect(PERSONAS.map((p) => p.id)).toContain(personaFor('').id)
  })
})

describe('the characters', () => {
  it('have a unique id each, and a tile colour from the spectrum, never red', () => {
    expect(new Set(PERSONAS.map((p) => p.id)).size).toBe(PERSONAS.length)
    expect(PERSONAS.length).toBeGreaterThan(AUTOMATIC)
    for (const p of PERSONAS) expect(['blue', 'sky', 'teal', 'green', 'amber', 'pink', 'purple']).toContain(p.hue)
  })

  it('are all drawn in WorkspaceAvatar, and it draws nothing that is not listed', () => {
    const drawn = [...art.matchAll(/p\.id === '([a-z]+)'/g)].map((m) => m[1])

    expect(drawn.sort()).toEqual(PERSONAS.map((p) => p.id).sort())
  })
})

describe('workspaceSeed', () => {
  it('takes the last part of the folder path, on any system, and ignores a trailing separator', () => {
    expect(workspaceSeed('/home/a/.config/flowi/workspaces/payments')).toBe('payments')
    expect(workspaceSeed('C:\\Users\\a\\flowi\\workspaces\\payments\\')).toBe('payments')
  })

  it('falls back to the name when there is no path', () => {
    expect(workspaceSeed('', 'Payments')).toBe('Payments')
    expect(workspaceSeed(undefined, 'Payments')).toBe('Payments')
    expect(workspaceSeed(undefined)).toBe('')
  })
})
