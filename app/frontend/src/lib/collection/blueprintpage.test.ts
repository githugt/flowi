import { describe, expect, it } from 'vitest'
import { phasesOf, sectionsOf, variantSections, type Blueprint, type Variant } from './blueprintpage'
import type { BlueprintsView } from '$lib/app/types'

const write: Variant = { id: 'http-write', kind: 'http', group: 'HTTP', label: 'Write', description: '' }
const unary: Variant = { id: 'grpc-unary', kind: 'grpc', group: 'gRPC', label: 'Unary', description: '' }

const hooks = (over: Partial<Blueprint>): Blueprint => ({
  key: 'k', collection: '', collectionName: '', name: '', path: '', description: '', kind: 'post-hooks', params: [], nodes: 0, steps: [], group: 'http',
  tab: 'new', section: '', phase: 'post', defaultOf: 'http-write', builtIn: false, replacesDefault: false, ...over,
})

const builtIn = hooks({ key: 'built-in', builtIn: true })
const forKind = hooks({ key: 'for-kind', collection: 'c', defaultOf: 'http' })
const forVariant = hooks({ key: 'for-variant', collection: 'c' })

describe('the starting hooks of a type', () => {
  it('are the built-in ones until the collection keeps its own', () => {
    expect(phasesOf([builtIn], write, 'c').map((p) => [p.hooks.key, p.shared])).toEqual([['built-in', false]])
  })

  it('are its own version for the kind, said to be shared', () => {
    expect(phasesOf([builtIn, forKind], write, 'c').map((p) => [p.hooks.key, p.shared])).toEqual([['for-kind', true]])
  })

  it('are its own version for the type over the one for the kind', () => {
    expect(phasesOf([builtIn, forKind, forVariant], write, 'c').map((p) => p.hooks.key)).toEqual(['for-variant'])
  })

  it('leave another collection’s version alone', () => {
    expect(phasesOf([builtIn, forVariant], write, 'other').map((p) => p.hooks.key)).toEqual(['built-in'])
  })
})

describe('the page’s sections', () => {
  const view: BlueprintsView = {
    collections: [],
    variants: [write, unary],
    blueprints: [builtIn, hooks({ key: 'a', tab: 'add-ons', section: 'Checks' }), hooks({ key: 'b', tab: 'add-ons', section: 'Your hooks' })],
  }

  it('put each type under its own heading', () => {
    expect(variantSections(view, 'c').map((s) => s.title)).toEqual(['HTTP', 'gRPC'])
  })

  it('keep each tab to its own, under its headings', () => {
    expect(sectionsOf(view, 'add-ons').map((s) => [s.title, s.rows.length])).toEqual([['Checks', 1], ['Your hooks', 1]])
    expect(sectionsOf(view, 'flows')).toEqual([])
  })
})
