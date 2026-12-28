import { describe, expect, it } from 'vitest'
import type { RecIgnored, RecRequest } from '$lib/app/types'
import { changesExisting, duplicateNote, isMember, keptCount, requestRows, addable, credentialsLine, defaultEnvironment, barText, draftToRule, emptyDraft, ignoredHeading, keepLabel, keptLine, nameSource, notReady, previewLine, proxyUrl, sameReason, picksType, ruleKinds, startTicked, suggest, toggled, usedBy, valueHint, withKind, withOp } from './recorder'

const req = (over: Partial<RecRequest>): RecRequest => ({ key: 'k', method: 'GET', path: '/a', name: 'A', nameFrom: 'rule', folder: '', status: '', calls: 1, statuses: [200], examples: [], secrets: 0, known: false, saved: null, set: '', variation: 0, of: '', base: false, action: '', proposed: '', why: '', ...over })
const counts = { calls: 22, requests: 5, known: 0, ignored: 17, unsupported: 0, failed: 0, secrets: 0, dropped: 0 }

describe('proxyUrl', () => {
  it('says localhost with the port, whatever loopback address it listens on', () => {
    expect(proxyUrl('127.0.0.1:8787')).toBe('http://localhost:8787')
    expect(proxyUrl('[::1]:9000')).toBe('http://localhost:9000')
  })
})

describe('notReady', () => {
  it('names what is missing, one thing at a time, in the order the form asks', () => {
    expect(notReady({ upstream: '', place: 'c' })).toMatch(/which API/)
    expect(notReady({ upstream: 'api.example.com', place: 'c' })).toMatch(/http/)
    expect(notReady({ upstream: 'https://api.example.com', place: '' })).toMatch(/where the requests/)
    expect(notReady({ upstream: ' https://api.example.com ', place: 'c' })).toBe('')
  })
})

describe('rule drafts', () => {
  it('has no rule until there is a value', () => {
    expect(draftToRule(emptyDraft())).toBeNull()
    expect(draftToRule({ kind: 'path', op: 'starts', value: ' /health ' })).toMatchObject({ kind: 'path', op: 'starts', value: '/health' })
  })
  it('writes a method in capitals', () => {
    expect(draftToRule({ kind: 'method', op: 'is', value: 'options' })?.value).toBe('OPTIONS')
  })
  // Before: a rule was one free text box matched against everything, so `options` also hid /order/options.
  it('gives each kind only the comparisons it has, and starts a type at its first class', () => {
    expect(withKind({ kind: 'path', op: 'contains', value: 'x' }, 'method')).toEqual({ kind: 'method', op: 'is', value: '' })
    expect(withKind({ kind: 'method', op: 'is', value: 'GET' }, 'path').op).toBe('starts')
    expect(withKind(emptyDraft(), 'type')).toEqual({ kind: 'type', op: 'is', value: 'image' })
    expect(withKind({ kind: 'path', op: 'contains', value: 'x' }, 'path')).toEqual({ kind: 'path', op: 'contains', value: 'x' })
  })
  it('previews in plain words', () => {
    expect(previewLine({ matching: 3, total: 22 })).toBe('Would ignore 3 of the 22 calls so far.')
    expect(previewLine({ matching: 0, total: 5 })).toBe('Would ignore none of the 5 calls so far.')
    expect(previewLine({ matching: 0, total: 0 })).toBe('No calls yet to try it on.')
    expect(previewLine({ matching: 0, total: 3, error: 'A path starts with /.' })).toBe('A path starts with /.')
  })
})

describe('names', () => {
  it('tells where a name came from, and nothing for the person’s own', () => {
    expect(nameSource(req({ nameFrom: 'description' }))).toBe('API description')
    expect(nameSource(req({ nameFrom: 'rule' }))).toBe('guessed')
    expect(nameSource(req({ nameFrom: 'path' }))).toBe('guessed')
    expect(nameSource(req({ nameFrom: 'you' }))).toBe('')
  })
})

describe('barText', () => {
  it('counts calls, requests and what was ignored', () => {
    expect(barText({ state: 'recording', paused: false, counts, addr: '127.0.0.1:8787' })).toBe('Recording on http://localhost:8787 · 22 calls · 5 requests · 17 ignored')
    expect(barText({ state: 'recording', paused: true, counts: { ...counts, calls: 1, requests: 1, ignored: 0 }, addr: '' })).toBe('Paused · 1 call · 1 request')
    expect(barText({ state: 'stopping', paused: false, counts, addr: '' })).toBe('Stopping…')
  })
})

describe('ignored', () => {
  const g = (over: Partial<RecIgnored>): RecIgnored => ({ reason: 'Static files', rule: 'static', method: 'GET', path: '/a.png', key: '', calls: [1], statuses: [200], canAdd: true, ...over })
  it('adds back only what can be recorded', () => {
    const groups = [g({ calls: [1, 2] }), g({ reason: 'CORS preflight', calls: [3] }), g({ reason: 'not supported yet: WebSocket', canAdd: false, calls: [4] })]
    expect(addable(groups)).toEqual([1, 2, 3])
    expect(sameReason(groups, 'Static files')).toEqual([1, 2])
    expect(sameReason(groups, 'not supported yet: WebSocket')).toEqual([])
  })
  it('has a heading with the count', () => {
    expect(ignoredHeading(0)).toBe('Nothing ignored')
    expect(ignoredHeading(17)).toBe('Ignored (17)')
  })
})

describe('review', () => {
  it('starts with failed requests unticked', () => {
    const rs = [req({ key: 'a', statuses: [200] }), req({ key: 'b', statuses: [500] }), req({ key: 'c', statuses: [404, 200] }), req({ key: 'd', statuses: [] })]
    expect(startTicked(rs)).toEqual(['a', 'c', 'd'])
  })
  it('toggles a key', () => {
    expect(toggled(['a'], 'b')).toEqual(['a', 'b'])
    expect(toggled(['a', 'b'], 'a')).toEqual(['b'])
  })
  it('words the keep button and what was kept', () => {
    expect(keepLabel(0)).toBe('Keep nothing')
    expect(keepLabel(1)).toBe('Keep 1 request')
    expect(keepLabel(5)).toBe('Keep 5 requests')
    expect(keptLine({ requests: 5, examples: 8, flows: 1 })).toBe('Kept 5 requests, 8 examples, 1 flow.')
    expect(keptLine({ requests: 1, examples: 0, flows: 0 })).toBe('Kept 1 request.')
  })
})

describe('suggest', () => {
  const list = ['https://pokeapi.co', 'https://slow-api.free.beeceptor.com', 'http://localhost:9000', 'https://api.shop.test', 'https://api.pay.test', 'https://api.mail.test'].map((url) => ({ url }))

  // Before: three chips in the order the requests were found, whatever was typed.
  it('should offer the first few and say how many more there are', () => {
    expect(suggest(list, '', false)).toEqual({ rows: list.slice(0, 4), more: 2 })
  })

  it('should offer all of them when asked to', () => {
    expect(suggest(list, '', true).rows).toHaveLength(6)
  })

  it('should narrow to what the typed text is part of, and offer nothing for an address already typed in full', () => {
    expect(suggest(list, 'API.', true).rows.map((r) => r.url)).toEqual(['https://pokeapi.co', 'https://slow-api.free.beeceptor.com', 'https://api.shop.test', 'https://api.pay.test', 'https://api.mail.test'])
    expect(suggest(list, 'beeceptor', false)).toEqual({ rows: [list[1]], more: 0 })
    expect(suggest(list, 'https://pokeapi.co', false)).toEqual({ rows: [], more: 0 })
  })

  it('should count requests in words', () => {
    expect([usedBy(1), usedBy(14)]).toEqual(['1 request', '14 requests'])
  })
})

describe('rule comparisons', () => {
  // Before: a method, status or type rule had only "is", and a path rule no "does not contain" or "ends with".
  it('should offer every kind its opposites, and the path its endings too', () => {
    const ops = (k: string) => ruleKinds.find((r) => r.kind === k)!.ops.map((o) => o.label)
    for (const k of ['method', 'status', 'type']) expect(ops(k)).toEqual(['is', 'is not', 'includes', 'does not include'])
    expect(ops('path')).toEqual(['starts with', 'does not start with', 'contains', 'does not contain', 'ends with', 'does not end with', 'matches', 'does not match', 'is', 'is not'])
  })

  it('should keep a comparison the new kind has and fall back to its first when it has none', () => {
    expect(withKind({ kind: 'method', op: 'isnot', value: 'GET' }, 'status').op).toBe('isnot')
    expect(withKind({ kind: 'path', op: 'notcontains', value: 'x' }, 'method').op).toBe('is')
  })

  it('should pick a response type from the list for "is" and write it for a list of them', () => {
    const d = { kind: 'type' as const, op: 'is' as const, value: 'font' }
    expect(picksType(d)).toBe(true)
    expect(picksType({ ...d, op: 'notin' })).toBe(false)
    expect(withOp({ ...d, op: 'in', value: 'image, font' }, 'isnot')).toEqual({ kind: 'type', op: 'isnot', value: 'image' })
    expect(withOp(d, 'in')).toEqual({ kind: 'type', op: 'in', value: 'font' })
  })

  it('should say a list is separated with commas', () => {
    expect(valueHint('method', 'in')).toBe('GET, HEAD  (separate them with commas)')
    expect(valueHint('status', 'is')).toBe('304, or 3xx for a whole group')
  })
})

describe('what a keep says', () => {
  // Before: a keep that only changed requests the collection had said "Kept 0 requests".
  it('should not count requests when it only changed ones that were there', () => {
    expect(keptLine({ requests: 0, examples: 2, flows: 0, replaced: 1, scenarios: ['priority-vip'] })).toBe('Kept 2 examples, 1 replaced, 1 scenario (priority-vip).')
    expect(keptLine({ requests: 0, examples: 0, flows: 0 })).toBe('Kept 0 requests.')
    expect(keptLine({ requests: 1, examples: 0, flows: 0, versions: 2 })).toBe('Kept 1 request, 2 versions added.')
  })
})

describe('credentials', () => {
  // Before: the requests read {{secret.authorization}} and nothing said where it was meant to be stored.
  it('should say what the calls carried and offer an environment, the one in use first', () => {
    expect(credentialsLine([], ['local'])).toBe('')
    expect(credentialsLine(['authorization', 'x_api_key'], ['local'])).toContain('(authorization, x_api_key)')
    expect(credentialsLine(['authorization'], [])).toContain('no environment')
    expect(defaultEnvironment(['local', 'staging'], 'staging')).toBe('staging')
    expect(defaultEnvironment(['local', 'staging'], '')).toBe('local')
    expect(defaultEnvironment([], 'x')).toBe('')
  })

  it('should say where the secrets went, or why they did not', () => {
    const base = { requests: 2, examples: 0, flows: 0 }
    expect(keptLine({ ...base, environment: 'local', secrets: ['authorization'] })).toBe('Kept 2 requests. 1 secret (authorization) stored in local.')
    expect(keptLine({ ...base, environment: 'local', secrets: [], secretsError: 'the vault is locked' })).toBe('Kept 2 requests. Some credentials were not stored: the vault is locked')
  })
})

describe('duplicates', () => {
  const base = req({ key: 'a', set: 'GET /pets', base: true })
  const other = req({ key: 'b', set: 'GET /pets', action: 'scenario', why: 'priority: normal → vip' })
  const alone = req({ key: 'c', path: '/z' })

  // Before: the table listed every request flat, whatever it duplicated.
  it('should list the base with the others under it, and a request that is alone as it is', () => {
    const rows = requestRows([base, alone, other])
    expect(rows.map((r) => (r.kind === 'request' ? `${r.r.key}:${r.depth}` : 'saved'))).toEqual(['a:0', 'b:1', 'c:0'])
  })

  it('should put the collection’s own request above the recorded ones that duplicate it', () => {
    const saved = { path: 'pets/get-pets-id', name: 'Get a pet' }
    const rows = requestRows([req({ key: 'x', set: 'GET /pets/*', saved }), req({ key: 'y', set: 'GET /pets/*', saved })])
    expect(rows.map((r) => r.kind)).toEqual(['saved', 'request', 'request'])
    expect(rows.slice(1).every((r) => r.kind === 'request' && r.depth === 0)).toBe(true)
  })

  it('should count what is kept without the duplicates that are left out, and know when keeping changes a saved request', () => {
    const left = req({ key: 'd', set: 'GET /pets', action: 'leave' })
    expect(keptCount([base, other, left, alone], ['a', 'b', 'c', 'd'])).toBe(3)
    expect(changesExisting([base, other], ['a', 'b'])).toBe(true)
    expect(changesExisting([base, left], ['a', 'd'])).toBe(false)
    expect(isMember(base)).toBe(false)
    expect(isMember(other)).toBe(true)
  })

  it('should say why a request is marked', () => {
    expect(duplicateNote(alone)).toBe('')
    expect(duplicateNote(base)).toContain('measured against')
    expect(duplicateNote(req({ ...other, saved: { path: 'p', name: 'Get a pet' } }))).toContain('“Get a pet”')
    expect(duplicateNote(req({ ...other, variation: 1 }), 'Create an order')).toBe('Another look at Create an order: it sent something different.')
  })
})
