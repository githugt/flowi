// @vitest-environment happy-dom
import { cleanup, fireEvent, render, screen } from '@testing-library/svelte'
import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'
import { newMenu, rowMenu } from './menus'
import Menu from '../../components/ui/Menu.svelte'
import { app } from '$lib/app/app.svelte'
import { ui } from '$lib/app/ui.svelte'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

beforeEach(() => fake.reset())
afterEach(cleanup)

const names = ['New request', 'New message request', 'New GraphQL request', 'New gRPC request', 'New database query', 'New data file query', 'New flow']
const tilesOf = () => newMenu()[0].tiles!

// Before: eleven lines in the + menu, and the kinds again behind "New in a collection…".
describe('the New menu', () => {
  it('leads with a tile for every kind, then the blueprint, the environment and the collection', () => {
    const items = newMenu().filter((i) => !i.separator)

    expect(items.map((i) => i.label)).toEqual(['New', 'New flow from blueprint…', 'New environment…', 'New collection…'])
    expect(tilesOf().map((s) => s.name)).toEqual(['Scratch', 'In a collection…'])
    for (const set of tilesOf()) expect(set.tiles.map((t) => t.label)).toEqual(names)
  })

  it('asks for a name before it makes a GraphQL request in Scratch', () => {
    tilesOf()[0].tiles[2].run()

    expect(ui.dialog).toMatchObject({ kind: 'prompt', title: 'New GraphQL request' })
    expect(fake.called('WorkspaceService.NewAt')).toBe(false)
  })

  it('asks where it goes for a tile of the collection set', () => {
    tilesOf()[1].tiles[0].run()

    expect(ui.place).toMatchObject({ title: 'New request', tree: 'requests' })
  })

  it('shows one set at a time, and the switch changes which a tile runs', async () => {
    const made = vi.fn()
    const placed = vi.fn()
    const one = (run: () => void) => [{ ...tilesOf()[0].tiles[0], run }]
    render(Menu, { at: { x: 0, y: 0 }, onclose: () => {}, items: [{ label: 'New', onselect: () => {}, tiles: [{ name: 'Scratch', tiles: one(made) }, { name: 'In a collection…', tiles: one(placed) }] }] })

    await fireEvent.click(screen.getByText('In a collection…'))
    await fireEvent.click(screen.getByText('HTTP'))

    expect(placed).toHaveBeenCalledOnce()
    expect(made).not.toHaveBeenCalled()
  })
})

describe('the menu of a tree row', () => {
  const entry = (action: string, label: string) => ({ action, label })

  beforeEach(() => {
    app.marked = []
    fake.answer('WorkspaceService.Menu', () => [entry('newRequest', 'New request…'), entry('newAsync', 'New async request…'), entry('newFlow', 'New flow…'), entry('newFolder', 'New folder…'), entry('rename', 'Rename…')])
    fake.answer('BlueprintsService.Where', () => ({ collection: 'c', folder: '' }))
  })

  it('leads with the tiles, then the folder and the blueprint, and keeps the rest below a rule', async () => {
    const items = await rowMenu('f:A')

    expect(items[0].tiles![0].tiles.map((t) => t.kind)).toEqual(['request', 'async', 'flow'])
    expect(items.slice(1).map((i) => (i.separator ? '-' : i.label))).toEqual(['New folder…', 'New flow from blueprint…', '-', 'Rename…'])
  })

  it('keeps New flow as a line where it is the only kind', async () => {
    fake.answer('WorkspaceService.Menu', () => [entry('newFlow', 'New flow…'), entry('newFolder', 'New folder…')])

    const items = await rowMenu('g:flows')

    expect(items.map((i) => i.label)).toEqual(['New flow…', 'New folder…', 'New flow from blueprint…'])
  })
})
