import { describe, expect, it } from 'vitest'
import { commandList, filterCommands, itemCommands, overviewCommands, type Command, type PaletteContext } from './commands'

const run = () => {}
const cmd = (id: string, title: string, keys = ''): Command => ({ id, title, keys, icon: '', run })
const all = [cmd('new-request', 'New request', '⌘N'), cmd('new-flow', 'New flow'), cmd('replayer', 'Open Replayer'), cmd('settings', 'Open Settings', '⌘,')]

describe('filterCommands', () => {
  it('lists every command for a blank query', () => {
    expect(filterCommands(all, '  ')).toEqual(all)
  })

  it('keeps the commands that contain every typed word, in any order', () => {
    expect(filterCommands(all, 'flow new').map((c) => c.id)).toEqual(['new-flow'])
    expect(filterCommands(all, 'open').map((c) => c.id)).toEqual(['replayer', 'settings'])
  })

  it('puts a title that starts with the query before one that only contains it', () => {
    expect(filterCommands(all, 'n').map((c) => c.id).slice(0, 2)).toEqual(['new-request', 'new-flow'])
    expect(filterCommands([cmd('a', 'Open Replayer'), cmd('b', 'Replayer help')], 'replayer').map((c) => c.id)).toEqual(['b', 'a'])
  })

  it('is empty when nothing matches', () => {
    expect(filterCommands(all, 'zzz')).toEqual([])
  })
})

describe('filterCommands with a status and tags', () => {
  const mark = (name: string) => ({ name, color: 'blue', icon: 'code' })
  const item = (id: string, title: string, status?: string, tags: string[] = []): Command => ({ id, title, keys: '', icon: '', run, status: status ? mark(status) : undefined, tags })
  const items = [item('a', 'Login', 'production', ['smoke', 'auth']), item('b', 'Pay', 'review', ['payments']), item('c', 'Health', undefined, ['smoke'])]

  it('Given a tag term When filtering Then only the items with that tag stay, and commands never match', () => {
    // Before: the palette read the title and where an item lives, so a tag or a status could not be searched.
    expect(filterCommands([...items, cmd('x', 'New request')], 'tag:smoke').map((c) => c.id)).toEqual(['a', 'c'])
    expect(filterCommands(items, '#pay').map((c) => c.id)).toEqual(['b'])
  })

  it('Given a status term When filtering Then the item with that status stays', () => {
    expect(filterCommands(items, 'status:rev').map((c) => c.id)).toEqual(['b'])
  })

  it('Given a word that is a status or a tag When filtering Then it matches the item as it does its title', () => {
    expect(filterCommands(items, 'production').map((c) => c.id)).toEqual(['a'])
    expect(filterCommands(items, 'login tag:smoke').map((c) => c.id)).toEqual(['a'])
  })

  it('Given itemCommands When built Then the status and tags of the row come along', () => {
    const roots = [{ id: 'r', kind: 'request', label: 'Login', status: mark('review'), tags: ['smoke'] }] as never
    const [c] = itemCommands(roots, [], () => {})
    expect(c.status?.name).toBe('review')
    expect(c.tags).toEqual(['smoke'])
  })
})

describe('commandList', () => {
  const ran: string[] = []
  const ctx = (over: Partial<PaletteContext> = {}): PaletteContext => ({
    environments: ['dev', 'prod'],
    selected: 'dev',
    themes: ['dark', 'light'],
    theme: 'dark',
    canSend: true,
    selectEnvironment: (n) => ran.push('env:' + n),
    setTheme: (n) => ran.push('theme:' + n),
    ...over,
  })
  const titles = (c: PaletteContext) => commandList(() => {}, c).map((x) => x.title)

  it('offers each environment but the one in use, and a way to use none', () => {
    expect(titles(ctx())).toEqual(expect.arrayContaining(['Use environment prod', 'Use no environment']))
    expect(titles(ctx())).not.toContain('Use environment dev')
    expect(titles(ctx({ selected: '' }))).not.toContain('Use no environment')
  })

  it('offers each theme but the one in use', () => {
    expect(titles(ctx())).toContain('Theme: light')
    expect(titles(ctx())).not.toContain('Theme: dark')
  })

  // Before: nothing hid a credential on screen, so a talk or a screenshot showed the Authorization header whole.
  it('offers to blur secrets, and to show them again once they are', () => {
    const calls: boolean[] = []
    const set = (on: boolean) => calls.push(on)

    const off = commandList(() => {}, ctx({ hideSensitive: false, setHideSensitive: set })).find((x) => x.id === 'hide-sensitive')
    const on = commandList(() => {}, ctx({ hideSensitive: true, setHideSensitive: set })).find((x) => x.id === 'hide-sensitive')
    off?.run()
    on?.run()

    expect(off?.title).toMatch(/Blur secrets/)
    expect(on?.title).toMatch(/Show secrets/)
    expect(calls).toEqual([true, false])
    expect(titles(ctx())).not.toContain('Blur secrets on screen (talk or screenshot mode)')
  })

  // Before: with the Simple | Advanced switch hidden, only the settings page could change the view.
  it('offers to switch the view to the one not in use, even with the switch hidden', () => {
    const calls: string[] = []
    const set = (v: 'simple' | 'advanced') => calls.push(v)

    const fromAdvanced = commandList(() => {}, ctx({ advanced: true, setView: set })).find((x) => x.id === 'view')
    const fromSimple = commandList(() => {}, ctx({ advanced: false, setView: set })).find((x) => x.id === 'view')
    fromAdvanced?.run()
    fromSimple?.run()

    expect(fromAdvanced?.title).toMatch(/Simple/)
    expect(fromSimple?.title).toMatch(/Advanced/)
    expect(calls).toEqual(['simple', 'advanced'])
  })

  it('offers sending only when a request is open', () => {
    expect(titles(ctx())).toContain('Send the request')
    expect(titles(ctx({ canSend: false }))).not.toContain('Send the request')
  })

  // Before: the code panel could only be reached from the tabs, and not from the keyboard.
  it('offers the code of the request only when a request is open', () => {
    expect(titles(ctx())).toContain('Show the snippet of the request')
    expect(titles(ctx({ canSend: false }))).not.toContain('Show the snippet of the request')
  })

  it('runs the chosen environment, theme and send', () => {
    const sent: string[] = []
    const list = commandList((a) => sent.push(a), ctx())
    list.find((c) => c.title === 'Use environment prod')!.run()
    list.find((c) => c.title === 'Theme: light')!.run()
    list.find((c) => c.title === 'Use no environment')!.run()
    list.find((c) => c.title === 'Send the request')!.run()
    expect(ran).toEqual(['env:prod', 'theme:light', 'env:'])
    expect(sent).toContain('send')
  })
})

describe('itemCommands', () => {
  const tree = [
    {
      id: 'c:shop', label: 'Shop', kind: 'collection', children: [
        { id: 'f:shop:pets', label: 'Pets', kind: 'folder', children: [{ id: 'r:shop:get', label: 'Get pet', kind: 'request', method: 'GET' }] },
        { id: 'f:shop:checkout', label: 'Checkout', kind: 'flow' },
      ],
    },
    { id: 'e:dev', label: 'dev', kind: 'environment' },
  ]

  it('lists requests, flows and environments, not the folders', () => {
    const got = itemCommands(tree, [], () => {})

    expect(got.map((c) => c.id)).toEqual(['item:r:shop:get', 'item:f:shop:checkout', 'item:e:dev'])
  })

  it('names a request with its method and where it lives', () => {
    const [first] = itemCommands(tree, [], () => {})

    expect(first.title).toBe('GET Get pet')
    expect(first.detail).toBe('Shop › Pets')
  })

  it('puts the open tabs first, in their order', () => {
    const got = itemCommands(tree, ['e:dev', 'f:shop:checkout'], () => {})

    expect(got.map((c) => c.id)).toEqual(['item:e:dev', 'item:f:shop:checkout', 'item:r:shop:get'])
  })

  it('opens the node when run, and is found by where it lives', () => {
    let opened = ''
    const got = itemCommands(tree, [], (n) => (opened = n.id))

    filterCommands(got, 'pets')[0].run()

    expect(opened).toBe('r:shop:get')
  })
})

// Before: the collection page opened only from the sidebar row's menu.
describe('the type:, in: and has: terms of the sidebar, in the palette', () => {
  // Before: the palette read tag: and status: only, so `type:grpc` found nothing and `in:shop` was a plain word.
  const tree = [
    {
      id: 'c:shop', label: 'Shop', kind: 'collection', children: [
        { id: 'f:shop:pets', label: 'Pets', kind: 'folder', children: [{ id: 'r:shop:get', label: 'Get pet', kind: 'request', method: 'GET', type: 'http' }] },
        { id: 'r:shop:ship', label: 'Ship', kind: 'request', type: 'grpc' },
      ],
    },
    { id: 'c:bank', label: 'Bank', kind: 'collection', children: [{ id: 'r:bank:pay', label: 'Pay', kind: 'request', type: 'http' }] },
  ] as never
  const found = (query: string, problems: string[] = []) =>
    filterCommands([...itemCommands(tree, [], () => {}), ...commandList(() => {}, ctxOf())], query, { problems: new Set(problems) }).map((c) => c.id)
  const ctxOf = () => ({ environments: [], selected: '', themes: [], theme: '', canSend: false, selectEnvironment: () => {}, setTheme: () => {} }) as PaletteContext

  it('Given type:grpc Then only the gRPC requests answer, and no command', () => {
    expect(found('type:grpc')).toEqual(['item:r:shop:ship'])
  })

  it('Given in:shop or in:pets Then the items under that collection or folder answer', () => {
    expect(found('in:shop')).toEqual(['item:r:shop:get', 'item:r:shop:ship'])
    expect(found('in:pets')).toEqual(['item:r:shop:get'])
  })

  it('Given has:problems Then only the rows the Problems panel lists answer', () => {
    expect(found('has:problems', ['r:bank:pay'])).toEqual(['item:r:bank:pay'])
  })

  it('Given terms and a word Then both must hold', () => {
    expect(found('type:http pay')).toEqual(['item:r:bank:pay'])
  })
})

describe('overviewCommands', () => {
  it('Given collections When built Then each has an overview command that opens its page by id', () => {
    const roots = [
      { id: 'c:shop', label: 'Shop', kind: 'collection' },
      { id: 'e:dev', label: 'dev', kind: 'environment' },
      { id: 'c:pets', label: 'Pets', kind: 'collection' },
    ] as never
    const opened: string[] = []

    const got = overviewCommands(roots, (id, label) => opened.push(`${id}/${label}`))
    got[1].run()

    expect(got.map((c) => c.title)).toEqual(['Overview of Shop', 'Overview of Pets'])
    expect(opened).toEqual(['pets/Pets'])
  })
})

describe('the palette reaches the chain builder and the changes review', () => {
  // Before: the chain builder was reached from a missing-value bar and a menu, the review from a footer chip that is there only when something differs.
  it('Given any context Then "Build a flow that reaches a request…" and "Review changes" are always listed and send their menu action', () => {
    const sent: string[] = []
    const ctx: PaletteContext = { environments: [], selected: '', themes: [], theme: '', canSend: false, selectEnvironment: () => {}, setTheme: () => {} }

    const list = commandList((a) => sent.push(a), ctx)
    const build = list.find((c) => c.id === 'build-flow')
    const review = list.find((c) => c.id === 'review-changes')
    build?.run()
    review?.run()

    expect(build?.title).toBe('Build a flow that reaches a request…')
    expect(review?.title).toMatch(/^Quality: Review changes/)
    expect(sent).toEqual(['build-flow', 'review-changes'])
  })
})
