import { describe, expect, it } from 'vitest'
import { rowExtras } from './rowextras'

describe('rowExtras', () => {
  it.each([
    { name: 'an environment that is not in use', row: { kind: 'environment', label: 'dev' }, active: 'prod', want: ['use-environment', 'show-in-folder', 'copy-path'] },
    { name: 'the environment in use', row: { kind: 'environment', label: 'prod' }, active: 'prod', want: ['show-in-folder', 'copy-path'] },
    { name: 'a missing collection', row: { kind: 'missing', label: 'x (missing)' }, active: '', want: ['relocate', 'unmount'] },
    { name: 'a request', row: { kind: 'request', label: 'login' }, active: '', want: ['move-to', 'show-in-folder', 'copy-path'] },
    { name: 'a flow', row: { kind: 'flow', label: 'signup' }, active: '', want: ['move-to', 'show-in-folder', 'copy-path'] },
    { name: 'a collection', row: { kind: 'collection', label: 'Shop' }, active: '', want: ['rename-collection', 'show-in-folder', 'copy-path'] },
    { name: 'the Drafts space', row: { kind: 'collection', label: 'Drafts', scratch: true }, active: '', want: [] },
    { name: 'a group', row: { kind: 'flowsGroup', label: 'Flows' }, active: '', want: [] },
  ])('should give $name its entries', ({ row, active, want }) => {
    const got = rowExtras(row, active, false)

    expect(got).toEqual(want)
  })

  it('should give a marked set none, and no row none', () => {
    const got = [rowExtras({ kind: 'request', label: 'a' }, '', true), rowExtras(undefined, '', false)]

    expect(got).toEqual([[], []])
  })
})
