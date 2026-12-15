import { describe, expect, it } from 'vitest'
import { PER_GROUP, TIER, cutRanges, findAnything, flatHits, historyQuery, matchWord, nodesById, parseFindTokens, pastGroups, previewOf, recentFinds, snippetAround, type FindEntry, type HistoryHit } from './find'
import type { TreeNode } from '$lib/app/types'

const req = (id: string, title: string, over: Partial<FindEntry> = {}): FindEntry => ({ id, kind: 'request', title, node: id, ...over })
const titles = (entries: FindEntry[], query: string, kind = 'request') => (findAnything(entries, query).find((g) => g.kind === kind)?.hits ?? []).map((h) => h.entry.title)

describe('matchWord', () => {
  // [text, word, tier]: one row for each rung of the ranking, then what is not a match.
  const rows: [string, string, number | undefined][] = [
    ['Login', 'login', TIER.exact],
    ['Login user', 'login', TIER.prefix],
    ['User login', 'login', TIER.wordStart],
    ['/v1/matchFace', 'face', TIER.wordStart],
    ['/v1/matchFace', 'match', TIER.wordStart],
    ['Relogin', 'login', TIER.substring],
    ['Café menu', 'cafe', TIER.prefix],
    ['Login', 'lgn', undefined],
  ]
  it.each(rows)('%s read for %s gives tier %s', (text, word, tier) => {
    expect(matchWord(text, word)?.tier).toBe(tier)
  })

  it('finds letters in order when fuzzy is allowed, close together, from three letters', () => {
    expect(matchWord('Login', 'lgn', true)?.tier).toBe(TIER.fuzzy)
    expect(matchWord('Login', 'lg', true)).toBeUndefined()
    expect(matchWord('List orders for the whole shop today', 'lot', true)).toBeUndefined()
    expect(matchWord('ListExamples', 'step', true)).toBeUndefined()
  })

  it('reports where the word falls, in the text as written', () => {
    expect(matchWord('User login', 'login')?.ranges).toEqual([[5, 10]])
    expect(matchWord('Login', 'lgn', true)?.ranges).toEqual([[0, 1], [2, 3], [4, 5]])
  })

  it('reports no stretches when folding changed the length, rather than wrong ones', () => {
    expect(matchWord('straße', 'strasse')).toBeUndefined()
    expect(matchWord('İstanbul', 'istanbul')?.tier).toBe(TIER.exact)
  })
})

describe('findAnything ranking', () => {
  const entries = [
    req('1', 'Relogin'),
    req('2', 'User login'),
    req('3', 'Login user'),
    req('4', 'login'),
    req('5', 'Lazy graph note', { fields: [] }),
    req('6', 'Sign in', { fields: [{ label: 'URL', text: 'https://api.test/login' }] }),
  ]

  it('orders exact, prefix, word start and substring, a field counting as its tier (the URL /login starts a word)', () => {
    expect(titles(entries, 'login')).toEqual(['login', 'Login user', 'User login', 'Sign in', 'Relogin'])
  })

  it('puts a name that only holds the letters in order after every real match', () => {
    const list = [req('1', 'Login'), req('2', 'Reset lgn flow'), req('3', 'Sign in', { fields: [{ label: 'URL', text: '/login' }] })]

    expect(titles(list, 'lgn')).toEqual(['Reset lgn flow', 'Login'])
  })

  it('lets a better tier outrank the name, and the name outrank the same tier elsewhere', () => {
    const list = [req('a', 'Zeta', { fields: [{ label: 'URL', text: '/orders' }] }), req('b', 'Orders list'), req('c', 'My orders')]

    expect(titles(list, 'orders')).toEqual(['Orders list', 'My orders', 'Zeta'])
    expect(titles([req('a', 'Zeta', { fields: [{ label: 'URL', text: '/orders' }] }), req('b', 'Reorders')], 'orders')).toEqual(['Zeta', 'Reorders'])
  })

  it('needs every word to match, each anywhere in the entry', () => {
    const list = [req('1', 'Create order', { method: 'POST', where: 'Shop / orders' }), req('2', 'Create refund', { method: 'POST', where: 'Shop / refunds' })]

    expect(titles(list, 'post orders create')).toEqual(['Create order'])
    expect(titles(list, 'create zzz')).toEqual([])
  })

  it('keeps the index order for entries of equal score and equal title length', () => {
    const list = [req('b', 'Pay one'), req('a', 'Pay two'), req('c', 'Pay six')]

    expect(findAnything(list, 'pay')[0].hits.map((h) => h.entry.id)).toEqual(['b', 'a', 'c'])
  })

  it('gives the same order for the same input every time', () => {
    const list = Array.from({ length: 30 }, (_, i) => req(String(i), `Item ${i % 3}`))

    const once = findAnything(list, 'item', { perGroup: 100 })[0].hits.map((h) => h.entry.id)
    const again = findAnything(list, 'item', { perGroup: 100 })[0].hits.map((h) => h.entry.id)

    expect(again).toEqual(once)
    expect(once.slice(0, 3)).toEqual(['0', '1', '2'])
  })
})

describe('findAnything groups', () => {
  const entries: FindEntry[] = [
    { id: 'v1', kind: 'variable', title: 'base_url', detail: 'environment variable', where: 'staging', node: 'e:s' },
    { id: 's1', kind: 'schedule', title: 'base nightly', screen: 'screen:schedules' },
    { id: 'f1', kind: 'flow', title: 'Base flow', node: 'f1' },
    req('r1', 'Base request'),
    { id: 'e1', kind: 'environment', title: 'base-env', node: 'e1' },
    { id: 'a1', kind: 'auth', title: 'base auth', screen: 'screen:auths' },
  ]

  it('lists the kinds in a fixed order whatever order the index had', () => {
    expect(findAnything(entries, 'base').map((g) => g.title)).toEqual(['Requests', 'Flows', 'Environments', 'Variables', 'Authentications', 'Schedules'])
  })

  it('leaves out a kind with no hit', () => {
    expect(findAnything(entries, 'nightly').map((g) => g.kind)).toEqual(['schedule'])
  })

  it('caps each group and says how many were left out', () => {
    const many = Array.from({ length: PER_GROUP + 4 }, (_, i) => req(String(i), `Pay ${i}`))

    const [group] = findAnything(many, 'pay')

    expect(group.hits).toHaveLength(PER_GROUP)
    expect(group.more).toBe(4)
  })

  it('walks the hits in the order they are listed', () => {
    expect(flatHits(findAnything(entries, 'base')).map((h) => h.entry.id)).toEqual(['r1', 'f1', 'e1', 'v1', 'a1', 's1'])
  })

  it('finds nothing for a blank query', () => {
    expect(findAnything(entries, '   ')).toEqual([])
  })
})

describe('findAnything what is searched', () => {
  const entries: FindEntry[] = [
    req('r1', 'Match face', { method: 'POST', where: 'Hyperverge / face', tags: ['smoke'], status: 'review', fields: [{ label: 'URL', text: 'https://api.test/v1/matchFace' }, { label: 'Headers', text: 'X-Trace, appid' }] }),
    { id: 'f1', kind: 'flow', title: 'Onboarding', fields: [{ label: 'Step', text: 'Verify identity' }, { label: 'Step', text: 'Send welcome mail' }], node: 'f1' },
    { id: 'v1', kind: 'variable', title: 'hv_app_key', detail: 'secret', where: 'staging', node: 'e:s' },
  ]
  const hit = (query: string) => flatHits(findAnything(entries, query))[0]

  it('finds a request by the path of its URL and says where it matched', () => {
    expect(hit('/v1/matchface')?.why).toEqual({ label: 'URL', text: 'https://api.test/v1/matchFace', ranges: [[16, 29]] })
  })

  it('finds a request by a header name, a tag or a status', () => {
    expect(hit('appid')?.why?.label).toBe('Headers')
    expect(hit('smoke')?.why?.label).toBe('Tag')
    expect(hit('review')?.why?.label).toBe('Status')
  })

  it('finds a flow by the name of a step', () => {
    expect(hit('welcome')?.entry.id).toBe('f1')
    expect(hit('welcome')?.why?.text).toBe('Send welcome mail')
  })

  it('finds a variable by its name and never shows a why for what the row shows already', () => {
    expect(hit('hv_app')?.entry.id).toBe('v1')
    expect(hit('hv_app')?.why).toBeUndefined()
    expect(hit('hv_app')?.title).toEqual([[0, 6]])
  })

  it('does not show a why for the method or the place, the row shows them', () => {
    expect(hit('post')?.why).toBeUndefined()
    expect(hit('hyperverge')?.why).toBeUndefined()
  })

  it('narrows by the sidebar terms, which only requests and flows can answer for tags', () => {
    expect(flatHits(findAnything(entries, 'tag:smoke')).map((h) => h.entry.id)).toEqual(['r1'])
    expect(flatHits(findAnything(entries, 'type:grpc'))).toEqual([])
    expect(flatHits(findAnything(entries, 'face status:review')).map((h) => h.entry.id)).toEqual(['r1'])
    expect(flatHits(findAnything(entries, 'in:hyperverge')).map((h) => h.entry.id)).toEqual(['r1'])
  })

  it('narrows to the rows the Problems panel lists for has:problems', () => {
    expect(flatHits(findAnything(entries, 'has:problems', { problems: new Set(['r1']) })).map((h) => h.entry.id)).toEqual(['r1'])
  })
})

describe('previewOf', () => {
  it('says why when the match is not in the row, else what the entry is', () => {
    const entries: FindEntry[] = [
      req('r1', 'Match face', { fields: [{ label: 'URL', text: 'https://api.test/v1' }] }),
      { id: 'f1', kind: 'flow', title: 'Onboarding', node: 'f1', fields: [{ label: 'Step', text: 'a' }, { label: 'Step', text: 'b' }] },
      { id: 's1', kind: 'schedule', title: 'nightly', detail: '0 3 * * *', fields: [{ label: 'Flow', text: 'signup' }] },
      { id: 'v1', kind: 'variable', title: 'region', detail: 'collection variable', where: 'Shop' },
    ]

    expect(previewOf(flatHits(findAnything(entries, 'face'))[0])).toBe('https://api.test/v1')
    expect(previewOf(flatHits(findAnything(entries, 'v1'))[0])).toBe('URL: https://api.test/v1')
    expect(previewOf(flatHits(findAnything(entries, 'onboarding'))[0])).toBe('2 steps')
    expect(previewOf(flatHits(findAnything(entries, 'nightly'))[0])).toBe('0 3 * * * · signup')
    expect(previewOf(flatHits(findAnything(entries, 'region'))[0])).toBe('collection variable · Shop')
  })
})

describe('recentFinds', () => {
  const entries = [req('a', 'A'), req('b', 'B'), { id: 'v', kind: 'variable', title: 'V', node: 'a' } as FindEntry]

  it('offers the open items in the order given, as one group', () => {
    const [g] = recentFinds(entries, ['b', 'a', 'gone'])

    expect(g.title).toBe('Open now')
    expect(g.hits.map((h) => h.entry.id)).toEqual(['b', 'a'])
  })

  it('is empty when nothing is open', () => {
    expect(recentFinds(entries, [])).toEqual([])
  })
})

describe('cutRanges and nodesById', () => {
  it('cuts a text at the stretches and keeps the whole text', () => {
    expect(cutRanges('Login user', [[0, 5]])).toEqual([{ text: 'Login', hit: true }, { text: ' user', hit: false }])
    expect(cutRanges('abc', [])).toEqual([{ text: 'abc', hit: false }])
    expect(cutRanges('abcd', [[0, 1], [1, 2], [3, 4]]).map((p) => p.text)).toEqual(['ab', 'c', 'd'])
  })

  it('indexes every row of the tree by id', () => {
    const roots: TreeNode[] = [{ id: 'c', label: 'C', kind: 'collection', children: [{ id: 'r', label: 'R', kind: 'request' }] }]

    expect([...nodesById(roots).keys()]).toEqual(['c', 'r'])
  })
})

describe('the uses:, response: and last: terms', () => {
  // Before: "uses:token" was a plain word that nothing contained, so it emptied the list.
  it('takes the three terms out of the query and drops one with nothing after it', () => {
    expect(parseFindTokens('login uses:api_key response:404 last:failed last: USES:Token')).toEqual({ rest: 'login', uses: ['api_key', 'Token'], response: ['404'], last: ['failed'] })
    expect(parseFindTokens('tag:smoke').rest).toBe('tag:smoke')
  })

  it('finds the requests and flows that read a name, by the start of it, and lists them with no words', () => {
    const entries = [req('r1', 'Login', { uses: ['secret.api_key', 'api_key'] }), req('r2', 'Health', { uses: ['base_url'] }), req('r3', 'Other')]

    expect(titles(entries, 'uses:api')).toEqual(['Login'])
    expect(titles(entries, 'uses:API_KEY log')).toEqual(['Login'])
    expect(titles(entries, 'uses:api health')).toEqual([])
    expect(titles(entries, 'uses:')).toEqual([])
  })

  it('leaves the workspace entries out when the question is for saved responses or the newest runs', () => {
    const entries = [req('r1', 'Login')]

    expect(findAnything(entries, 'response:404')).toEqual([])
    expect(findAnything(entries, 'login last:failed')).toEqual([])
  })

  it('asks Go about the past for a term, or for a word of three letters, and not for the rest', () => {
    expect(historyQuery('response:404 timeout')).toEqual({ words: ['timeout'], response: ['404'], last: [] })
    expect(historyQuery('last:24h')).toEqual({ words: [], response: [], last: ['24h'] })
    expect(historyQuery('ledger')?.words).toEqual(['ledger'])
    expect(historyQuery('lo')).toBeNull()
    expect(historyQuery('uses:token ledger')).toBeNull()
    expect(historyQuery('tag:smoke ledger')).toBeNull()
  })
})

describe('body search', () => {
  // Before: a request could be found by its URL and header names but not by what its body says.
  const withBody = req('r1', 'Create order', { body: '{"customer":"ada","note":"gift wrap please","items":[1,2,3]}', fields: [{ label: 'URL', text: 'https://api.test/orders' }] })

  it('finds a word in the body and shows a stretch around it, with the word marked', () => {
    const hit = findAnything([withBody], 'gift').find((g) => g.kind === 'request')?.hits[0]

    expect(hit?.why?.label).toBe('Body')
    expect(hit?.why?.text).toContain('gift wrap')
    const [from, to] = hit!.why!.ranges[0]
    expect(hit!.why!.text.slice(from, to)).toBe('gift')
  })

  it('ranks a match in the body below the same match in the title or a field', () => {
    const inBody = req('r1', 'Alpha', { body: 'the orders are created here' })
    const inUrl = req('r2', 'Beta', { fields: [{ label: 'URL', text: 'https://api.test/orders' }] })

    expect(titles([inBody, inUrl], 'orders')).toEqual(['Beta', 'Alpha'])
  })

  it('cuts a long text round the match without losing the marked word when white space is squeezed', () => {
    const text = `${'x '.repeat(60)}needle   \n   in a haystack${' y'.repeat(60)}`
    const at = text.indexOf('needle')

    const cut = snippetAround(text, [[at, at + 6]])

    expect(cut.text.startsWith('…')).toBe(true)
    expect(cut.text.endsWith('…')).toBe(true)
    expect(cut.text).toContain('needle in a haystack')
    expect(cut.text.slice(cut.ranges[0][0], cut.ranges[0][1])).toBe('needle')
  })
})

describe('saved responses and runs', () => {
  const found: HistoryHit[] = [
    { id: 'response:a1', kind: 'response', title: 'orders/a1', detail: 'Shop · GET https://api.test/orders', status: '503', bad: true, at: '2026-12-05 09:00', snippet: '…upstream timeout…', snippetLabel: 'Response', node: 'r:C1:R1', run: '' },
    { id: 'run:R2', kind: 'run', title: 'soak', detail: 'in staging, 6 m 12 s', status: 'failed', bad: true, at: '2026-12-05 03:00', snippet: '', snippetLabel: '', node: 'f:C1:F1', run: 'R2' },
  ]

  it('groups them after the workspace, responses first, each carrying the run to open', () => {
    const groups = pastGroups(found)

    expect(groups.map((g) => [g.kind, g.title])).toEqual([['response', 'Saved responses'], ['run', 'Run history']])
    expect(groups[1].hits[0].entry.past?.run).toBe('R2')
    expect(groups[0].hits[0].entry.node).toBe('r:C1:R1')
  })

  it('says how it ended and how long ago, and what matched', () => {
    const [responses, runs] = pastGroups(found)
    const now = new Date(2026, 11, 5, 11, 0)

    expect(previewOf(responses.hits[0], now)).toBe('503 · 2 hours ago · Response: …upstream timeout…')
    expect(previewOf(runs.hits[0], now)).toBe('failed · 8 hours ago · in staging, 6 m 12 s')
  })

  it('keeps one hit for an id, because the list keys its rows by it', () => {
    const [g] = pastGroups([found[0], { ...found[0] }, { ...found[0], id: 'response:other' }])

    expect(g.hits.map((h) => h.entry.id)).toEqual([found[0].id, 'response:other'])
  })

  it('caps a group and counts the rest', () => {
    const many = Array.from({ length: 9 }, (_, i): HistoryHit => ({ ...found[0], id: `response:${i}` }))

    const [g] = pastGroups(many, 6)

    expect([g.hits.length, g.more]).toEqual([6, 3])
  })
})
