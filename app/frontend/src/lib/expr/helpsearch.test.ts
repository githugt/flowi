import { describe, expect, it } from 'vitest'
import { rowMatches, searchExamples, searchHelp, type HelpGroups } from './helpsearch'

const help: HelpGroups = {
  names: [
    { name: 'env.<name>', what: 'A value of the selected environment.', example: '{{env.base_url}}' },
    { name: 'secret.<name>', what: 'A secret from the vault.', example: '{{secret.password}}' },
  ],
  tools: [{ name: 'coalesce(a, b)', what: 'The first of them that is set.', example: '{{coalesce(vars.a, "x")}}' }],
  generators: [{ name: '$uuid', what: 'A new random id.' }],
}

describe('searching the expression help', () => {
  it('matches the name, the words and the example, in any case', () => {
    expect(rowMatches(help.names[0], 'ENV')).toBe(true)
    expect(rowMatches(help.names[0], 'selected')).toBe(true)
    expect(rowMatches(help.names[0], 'base_url')).toBe(true)
    expect(rowMatches(help.names[0], 'vault')).toBe(false)
  })

  it('wants every word, in any order, so "secret vault" and "vault secret" both find the secret', () => {
    expect(rowMatches(help.names[1], 'secret vault')).toBe(true)
    expect(rowMatches(help.names[1], 'vault secret')).toBe(true)
    expect(rowMatches(help.names[1], 'secret environment')).toBe(false)
  })

  it('holds everything for an empty or blank query', () => {
    expect(rowMatches(help.names[0], '')).toBe(true)
    expect(rowMatches(help.names[0], '   ')).toBe(true)
  })

  it('looks in all three tabs and leaves out a tab with no match', () => {
    const got = searchHelp(help, 'first')
    expect(got.map((g) => g.id)).toEqual(['tools'])
    expect(searchHelp(help, 'a').map((g) => g.id)).toEqual(['names', 'tools', 'generators'])
    expect(searchHelp(help, 'nothing like this')).toEqual([])
  })

  it('filters the worked examples the same way', () => {
    expect(searchExamples(['{{env.base_url}}/users', '{{vars.token}}'], 'token')).toEqual(['{{vars.token}}'])
    expect(searchExamples(['a', 'b'], '')).toEqual(['a', 'b'])
  })
})
