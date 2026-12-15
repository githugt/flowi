import { describe, expect, it } from 'vitest'
import { barOf, colourChoices, dissolved, dropIndex, gathered, groupLabel, groupMoved, joined, left, newGroupId, nextColour, nodesOf, pruned, outOf, putIn, restoredOn, savedOf, settled, type Grouped, type TabGroup } from './tabgroups'

const tab = (node: string, group?: string): Grouped => ({ node, group })
const nodes = (tabs: Grouped[]) => tabs.map((t) => t.node).join(',')
const marks = (tabs: Grouped[]) => tabs.map((t) => `${t.node}${t.group ? ':' + t.group : ''}`).join(',')
const g = (id: string, over: Partial<TabGroup> = {}): TabGroup => ({ id, name: id, colour: 'blue', collapsed: false, ...over })

describe('nextColour', () => {
  it('Given no groups Then it gives the first colour', () => expect(nextColour([])).toBe('blue'))
  it('Given the first colours taken Then it gives one no group has', () => expect(nextColour([g('a', { colour: 'blue' }), g('b', { colour: 'red' })])).toBe('yellow'))
  it('Given every colour taken Then it gives the one used least, first in the palette on a tie', () => {
    const all = ['blue', 'red', 'yellow', 'green', 'purple', 'aqua', 'orange', 'gray'].map((c, i) => g(`x${i}`, { colour: c }))
    expect(nextColour([...all, g('y', { colour: 'blue' })])).toBe('red')
  })
})

describe('newGroupId', () => {
  it('Given an id is taken Then the next one is given', () => expect(newGroupId(['g500000'], 0.5)).toBe('g500001'))
})

describe('groupLabel', () => {
  it('Given a name Then it is the label', () => expect(groupLabel({ name: ' Orders ' }, 3)).toBe('Orders'))
  it('Given no name Then the label counts the tabs', () => {
    expect(groupLabel({ name: '' }, 1)).toBe('1 tab')
    expect(groupLabel({ name: '  ' }, 3)).toBe('3 tabs')
  })
})

describe('joined', () => {
  it('Given a tab and a group of others Then it goes after the last of them', () => {
    const out = joined([tab('a', 'g'), tab('b'), tab('c', 'g'), tab('d')], 'd', 'g')
    expect(marks(out)).toBe('a:g,b,c:g,d:g')
  })
  it('Given a tab that is before the group Then it goes after the last tab of the group', () => {
    const out = joined([tab('a'), tab('b', 'g'), tab('c', 'g'), tab('d')], 'a', 'g')
    expect(marks(out)).toBe('b:g,c:g,a:g,d')
  })
  it('Given a new group Then the group is the tab alone, where it is', () => {
    expect(marks(joined([tab('a'), tab('b'), tab('c')], 'b', 'g'))).toBe('a,b:g,c')
  })
  it('Given a tab already in the group Then the list is the same', () => {
    const tabs = [tab('a', 'g'), tab('b')]
    expect(joined(tabs, 'a', 'g')).toBe(tabs)
  })
  it('Given a tab that is not open Then the list is the same', () => {
    const tabs = [tab('a')]
    expect(joined(tabs, 'z', 'g')).toBe(tabs)
  })
})

describe('left', () => {
  it('Given the first tab of a group Then it steps out in place', () => {
    expect(marks(left([tab('a', 'g'), tab('b', 'g'), tab('c')], 'a'))).toBe('a,b:g,c')
  })
  it('Given the last tab of a group Then it steps out in place', () => {
    expect(marks(left([tab('a', 'g'), tab('b', 'g'), tab('c')], 'b'))).toBe('a:g,b,c')
  })
  it('Given a tab in the middle Then the group stays whole and the tab goes after it', () => {
    expect(marks(left([tab('a', 'g'), tab('b', 'g'), tab('c', 'g'), tab('d')], 'b'))).toBe('a:g,c:g,b,d')
  })
  it('Given a tab that is in no group Then the list is the same', () => {
    const tabs = [tab('a')]
    expect(left(tabs, 'a')).toBe(tabs)
  })
})

describe('settled', () => {
  it('Given a tab dropped between two tabs of one group Then it joins the group', () => {
    expect(marks(settled([tab('a', 'g'), tab('x'), tab('b', 'g')], 'x'))).toBe('a:g,x:g,b:g')
  })
  it('Given a tab of a group dropped away from the group Then it is out of it', () => {
    expect(marks(settled([tab('a'), tab('x', 'g'), tab('b'), tab('c', 'g')], 'x'))).toBe('a,x,b,c:g')
  })
  it('Given a tab of a group dropped at its edge Then it stays in it', () => {
    const tabs = [tab('a', 'g'), tab('x', 'g'), tab('b')]
    expect(settled(tabs, 'x')).toBe(tabs)
  })
  it('Given a tab with no group dropped after a group Then it stays out', () => {
    const tabs = [tab('a', 'g'), tab('x'), tab('b')]
    expect(settled(tabs, 'x')).toBe(tabs)
  })
  it('Given a tab of one group dropped between tabs of another Then it moves to that group', () => {
    expect(marks(settled([tab('a', 'h'), tab('x', 'g'), tab('b', 'h')], 'x'))).toBe('a:h,x:h,b:h')
  })
})

describe('groupMoved', () => {
  it('Given a group and a place among the others Then its tabs go there together, in order', () => {
    expect(nodes(groupMoved([tab('a', 'g'), tab('b'), tab('c', 'g'), tab('d')], 'g', 2))).toBe('b,d,a,c')
  })
  it('Given a place past the end Then they go last', () => expect(nodes(groupMoved([tab('a', 'g'), tab('b')], 'g', 9))).toBe('b,a'))
  it('Given a group with no tab Then the list is the same', () => {
    const tabs = [tab('a')]
    expect(groupMoved(tabs, 'g', 0)).toBe(tabs)
  })
})

describe('dissolved and pruned', () => {
  it('Given a group dissolved Then none of its tabs is in it', () => expect(marks(dissolved([tab('a', 'g'), tab('b', 'h')], 'g'))).toBe('a,b:h'))
  it('Given groups Then those with no tab are dropped and the rest follow their first tab', () => {
    expect(pruned([g('h'), g('g'), g('gone')], [tab('a', 'g'), tab('b', 'h')]).map((x) => x.id)).toEqual(['g', 'h'])
  })
})

describe('gathered', () => {
  it('Given a group split by another tab Then its tabs meet at its first tab', () => {
    expect(nodes(gathered([tab('a', 'g'), tab('b'), tab('c', 'g'), tab('d')]))).toBe('a,c,b,d')
  })
})

describe('outOf', () => {
  it('Given a tab at the edge of its group Then it is out of it, where it stands', () => expect(marks(outOf([tab('a', 'g'), tab('x', 'g'), tab('r')], 'x'))).toBe('a:g,x,r'))
  it('Given a tab in no group Then the tabs are the same', () => {
    const tabs = [tab('a'), tab('x')]
    expect(outOf(tabs, 'x')).toBe(tabs)
  })
})

describe('barOf', () => {
  it('Given a group Then its chip comes before its first tab, and an ungrouped tab has no chip', () => {
    const bar = barOf([tab('a'), tab('b', 'g'), tab('c', 'g')], [g('g')])
    expect(bar.map((i) => (i.kind === 'chip' ? `chip:${i.group.id}:${i.count}` : i.tab.node))).toEqual(['a', 'chip:g:2', 'b', 'c'])
  })
  it('Given a folded group Then only its chip is drawn', () => {
    const bar = barOf([tab('a'), tab('b', 'g'), tab('c', 'g'), tab('d')], [g('g', { collapsed: true })])
    expect(bar.map((i) => (i.kind === 'chip' ? `chip:${i.group.id}:${i.count}` : i.tab.node))).toEqual(['a', 'chip:g:2', 'd'])
  })
  it('Given a folded group that holds the open tab Then the chip and that tab are drawn, and the others are not', () => {
    const bar = barOf([tab('a'), tab('b', 'g'), tab('c', 'g'), tab('d')], [g('g', { collapsed: true })], 'c')
    expect(bar.map((i) => (i.kind === 'chip' ? `chip:${i.group.id}:${i.count}` : i.tab.node))).toEqual(['a', 'chip:g:2', 'c', 'd'])
  })
  it('Given a folded group and the open tab is another one Then only the chip is drawn', () => {
    const bar = barOf([tab('a'), tab('b', 'g'), tab('c', 'g')], [g('g', { collapsed: true })], 'a')
    expect(bar.map((i) => (i.kind === 'chip' ? `chip:${i.group.id}:${i.count}` : i.tab.node))).toEqual(['a', 'chip:g:2'])
  })
  it('Given a tab of a group that is not known Then it is drawn as an ungrouped tab', () => {
    const bar = barOf([tab('a', 'zzz')], [])
    expect(bar).toHaveLength(1)
    expect(bar[0]).toMatchObject({ kind: 'tab', group: undefined })
  })
})

describe('nodesOf', () => {
  it('Given a group Then its tabs are listed in tab order', () => expect(nodesOf([tab('a', 'g'), tab('b'), tab('c', 'g')], 'g')).toEqual(['a', 'c']))
})

describe('saving and restoring', () => {
  it('Given tabs worth keeping Then a group keeps only those rows, and a group with none is not kept', () => {
    const tabs = [tab('a', 'g'), tab('screen:home', 'g'), tab('s', 'h')]
    const saved = savedOf(tabs, [g('g', { name: 'Shop', colour: 'red', collapsed: true }), g('h')], (n) => !n.startsWith('screen:') && n !== 's')
    expect(saved).toEqual([{ id: 'g', name: 'Shop', colour: 'red', collapsed: true, rows: ['a'] }])
  })
  it('Given saved groups and the tabs that came back Then each group is on its tabs, together', () => {
    const saved = [{ ...g('g', { name: 'Shop' }), rows: ['a', 'c'] }]
    const out = restoredOn([tab('a'), tab('b'), tab('c')], saved)
    expect(marks(out.tabs)).toBe('a:g,c:g,b')
    expect(out.groups.map((x) => x.name)).toEqual(['Shop'])
  })
  it('Given a row that did not come back Then it is left out, and a group with no tab is dropped', () => {
    const saved = [{ ...g('g'), rows: ['gone', 'a'] }, { ...g('h'), rows: ['nothere'] }]
    const out = restoredOn([tab('a')], saved)
    expect(marks(out.tabs)).toBe('a:g')
    expect(out.groups.map((x) => x.id)).toEqual(['g'])
  })
  it('Given a row in two saved groups Then the first group has it', () => {
    const saved = [{ ...g('g'), rows: ['a'] }, { ...g('h'), rows: ['a', 'b'] }]
    expect(marks(restoredOn([tab('a'), tab('b')], saved).tabs)).toBe('a:g,b:h')
  })
})

describe('dropIndex', () => {
  const tabs = [tab('a'), tab('b', 'g'), tab('c', 'g'), tab('d'), tab('e')]
  it('Given every tab visible Then a slot is the index just before the tab there', () => {
    expect(dropIndex(tabs, ['a'], ['b', 'c', 'd', 'e'], 0)).toBe(0)
    expect(dropIndex(tabs, ['a'], ['b', 'c', 'd', 'e'], 2)).toBe(2)
  })
  it('Given a slot past the last tab Then it is the end', () => expect(dropIndex(tabs, ['a'], ['b', 'c', 'd', 'e'], 4)).toBe(4))
  it('Given a folded group whose tabs are not drawn Then a slot counts only the drawn ones and the index still counts all', () => {
    // b and c are folded away: the bar draws a, d, e. Dragging e to slot 1 (before d) lands before d, after the folded tabs.
    expect(dropIndex(tabs, ['e'], ['a', 'd'], 1)).toBe(3)
  })
  it('Given a whole group dragged Then none of its tabs is counted', () => {
    expect(dropIndex(tabs, ['b', 'c'], ['a', 'd', 'e'], 2)).toBe(2)
  })
  it('Given nothing else is drawn Then the drop is at the end', () => expect(dropIndex([tab('a')], ['a'], [], 0)).toBe(0))
})

describe('colourChoices', () => {
  it('Given a colour Then it is the first choice, with every other colour after it, once', () => {
    const got = colourChoices('green')
    expect(got[0]).toEqual({ id: 'green', label: 'Green' })
    expect(got).toHaveLength(8)
    expect(new Set(got.map((c) => c.id)).size).toBe(8)
  })
})

describe('putIn', () => {
  const t = (node: string, group?: string): Grouped => ({ node, group })

  it('Given a tab dropped between two tabs of a group Then it is in the group, at that place', () => {
    const got = putIn([t('a'), t('g1', 'G'), t('x'), t('g2', 'G')], 'x', 'G')

    expect(got.map((x) => [x.node, x.group])).toEqual([['a', undefined], ['g1', 'G'], ['x', 'G'], ['g2', 'G']])
  })

  it('Given a tab dropped just before the first tab of a group Then it is the group\'s first tab', () => {
    const got = putIn([t('a'), t('x'), t('g1', 'G'), t('g2', 'G')], 'x', 'G')

    expect(got.map((x) => x.group)).toEqual([undefined, 'G', 'G', 'G'])
  })

  it('Given a tab already in the group Then nothing changes', () => {
    const tabs = [t('g1', 'G'), t('g2', 'G')]

    expect(putIn(tabs, 'g1', 'G')).toBe(tabs)
  })
})
