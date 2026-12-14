import { describe, expect, it, vi } from 'vitest'
import { DEFAULT_PATHS, DEFAULT_SUGGEST, suggestFor, UNBOUNDED_SUGGEST } from './exprcomplete'
import { httpMembers, requestJson, requestVocabulary, responsePaths, unique } from './vocabulary'
import type { ResponseView } from '$lib/app/types'

// What Go says a request can read and name, as the two calls return it.
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', () => ({
  SystemService: {
    ExpressionVocabulary: async () => [
      { insert: 'status', detail: 'the HTTP status' },
      { insert: 'body', detail: 'the response body' },
      { insert: 'headers', detail: 'response headers' },
      { insert: 'response.', detail: 'the response' },
      { insert: 'request.', detail: 'the request' },
      { insert: 'len(', detail: 'length' },
    ],
  },
  RequestService: { ExpressionNames: async () => [{ insert: 'example_id', detail: 'kept by create (collection)' }] },
}))

describe('unique', () => {
  it('keeps the first of a repeated name, so the live response wins over the saved one', () => {
    const got = unique([
      { insert: 'body.id', detail: 'from the last response' },
      { insert: 'body.name', detail: 'from the last response' },
      { insert: 'body.id', detail: 'from example' },
    ])

    expect(got).toEqual([
      { insert: 'body.id', detail: 'from the last response' },
      { insert: 'body.name', detail: 'from the last response' },
    ])
  })
})

describe('responsePaths of a dataset response', () => {
  const response = {
    table: { columns: ['id', 'name'], rows: [[1, 'Ada']], rowCount: 1, truncated: false },
    messages: [],
  } as unknown as ResponseView

  it('offers the columns of the first row, the way a check reads them', () => {
    const got = responsePaths(response, 'dataset', true).map((i) => i.insert)

    expect(got).toContain('rows[0].id')
    expect(got).toContain('rows[0].name')
  })

  it('writes a column that is not a plain name with brackets', () => {
    const odd = { table: { columns: ['Full Name', 'order-id', 'a"b'], rows: [], rowCount: 0, truncated: false }, messages: [] } as unknown as ResponseView

    const got = responsePaths(odd, 'dataset', true).map((i) => i.insert)

    expect(got).toEqual(['rows[0]["Full Name"]', 'rows[0]["order-id"]', 'rows[0]["a\\"b"]'])
  })

  it('offers nothing before the query has run', () => {
    expect(responsePaths(undefined, 'dataset', true)).toEqual([])
  })

  it('offers nothing for a query that returned no table', () => {
    expect(responsePaths({ messages: [] } as unknown as ResponseView, 'dataset', true)).toEqual([])
  })
})

// Before: typing "response." or "request." offered nothing, and the request body's fields were never offered.
describe('httpMembers', () => {
  const response = { bodyJson: { id: 7, name: 'Rex' } } as unknown as ResponseView

  it('offers the response as a whole, with the fields of its body', () => {
    const got = httpMembers(response, undefined).map((i) => i.insert)

    expect(got).toEqual(expect.arrayContaining(['response.status', 'response.headers', 'response.time', 'response.body', 'response.body.id', 'response.body.name']))
  })
  it('offers the request, with the fields of the JSON body written in the editor', () => {
    const got = httpMembers(response, '{"content":"v2","owner":{"id":1}}').map((i) => i.insert)

    expect(got).toEqual(expect.arrayContaining(['request.method', 'request.url', 'request.body', 'request.json', 'request.json.content', 'request.json.owner.id']))
    expect(got.filter((i) => i === 'request.json')).toHaveLength(1)
  })
  it('offers request.json without fields when the body is not JSON', () => {
    const got = httpMembers(response, 'plain text').map((i) => i.insert)

    expect(got).toContain('request.json')
    expect(got.some((i) => i.startsWith('request.json.'))).toBe(false)
  })
})

describe('requestJson', () => {
  it('reads a placeholder as a value, so a body with {{names}} still gives its shape', () => {
    expect(requestJson('{"name":"flowi-{{$int(1,1000)}}","n":{{count}}}')).toEqual({ name: 'flowi-0', n: 0 })
  })
  it('is undefined for anything that is not a JSON object or list', () => {
    expect(requestJson('')).toBeUndefined()
    expect(requestJson('hello')).toBeUndefined()
    expect(requestJson('{broken')).toBeUndefined()
  })
})

// The words a check can start with, in the order the field offers them: the fields of the response, then what the
// response and the request hold as a whole, then the request's own names, then the roots and functions of Go.
describe('requestVocabulary', () => {
  const response = { bodyJson: { id: 7, name: 'Rex' } } as unknown as ResponseView
  const inserts = async (...args: Parameters<typeof requestVocabulary>) => (await requestVocabulary(...args)()).map((i) => i.insert)

  it('an HTTP check: body fields, response.*, headers, request.*, own names, then the roots', async () => {
    const got = await inserts('request.check', 'n1', response, 'http', '{"content":"v2"}')

    expect(got).toEqual([
      'body', 'body.id', 'body.name', // the last response; "body" also comes from Go, and the first one wins
      'response.status', 'response.headers', 'response.text', 'response.time', 'response.cookies',
      'response.body', 'response.body.id', 'response.body.name',
      'headers["content-type"]',
      'request.method', 'request.url', 'request.headers', 'request.body', 'request.json', 'request.json.content',
      'example_id',
      'status', 'headers', 'response.', 'request.', 'len(',
    ])
  })
  it('keeps the detail of the first one: the live response says more than a root of the same name', async () => {
    const items = await requestVocabulary('request.check', 'n1', response, 'http')()

    expect(items.find((i) => i.insert === 'body')?.detail).toBe('from the last response')
  })
  it('an HTTP check before any send still offers response.* and request.*', async () => {
    const got = await inserts('request.check', 'n1', null, 'http')

    expect(got).toEqual(expect.arrayContaining(['response.status', 'response.body', 'request.method', 'request.json']))
    expect(got.some((i) => i.startsWith('body.'))).toBe(false)
  })
  it('other kinds of request, and other fields, get no response.* or request.* members', async () => {
    for (const [context, kind] of [['message.check', 'async'], ['dataset.check', 'dataset'], ['request.fields', 'http'], ['message.filter', 'async']] as const) {
      const got = await inserts(context, 'n1', null, kind)

      expect(got.filter((i) => i.startsWith('response.') && i.length > 'response.'.length), `${context} ${kind}`).toEqual([])
      expect(got, `${context} ${kind}`).not.toContain('request.method')
    }
  })
  it('typing a prefix lists every name with it, in that order, when nothing limits the list', async () => {
    const vocabulary = await requestVocabulary('request.check', 'n1', response, 'http', '{"content":"v2","n":1}')()

    const s = suggestFor('request.json.', 'request.json.'.length, vocabulary, UNBOUNDED_SUGGEST)

    expect(s?.items.map((i) => i.insert)).toEqual(['request.json.content', 'request.json.n'])
    expect(suggestFor('response.', 9, vocabulary, UNBOUNDED_SUGGEST)?.items.map((i) => i.insert)).toEqual([
      'response.status', 'response.headers', 'response.text', 'response.time', 'response.cookies', 'response.body', 'response.body.id', 'response.body.name',
    ])
  })
  it('a field list longer than the default limit is cut after the first entries, and unbounded lists all of them', async () => {
    const wide = { bodyJson: Object.fromEntries(Array.from({ length: 20 }, (_, i) => [`f${String(i).padStart(2, '0')}`, i])) } as unknown as ResponseView
    const vocabulary = await requestVocabulary('request.check', 'n1', wide, 'http')()

    const cut = suggestFor('body.f', 6, vocabulary, DEFAULT_SUGGEST)
    const all = suggestFor('body.f', 6, vocabulary, UNBOUNDED_SUGGEST)

    expect(cut?.items).toHaveLength(DEFAULT_SUGGEST.limit)
    expect(all?.items).toHaveLength(20)
    expect(all?.items.slice(0, DEFAULT_SUGGEST.limit)).toEqual(cut?.items)
  })
  it('lists fewer response fields when the paths are shallower', () => {
    const deep = { bodyJson: { a: { b: { c: 1 } } } } as unknown as ResponseView

    const shallow = responsePaths(deep, 'http', false, { ...DEFAULT_PATHS, depth: 1 }).map((i) => i.insert)
    const members = httpMembers(deep, undefined, { ...DEFAULT_PATHS, depth: 1 }).map((i) => i.insert)

    expect(shallow).toEqual(['body', 'body.a'])
    expect(members).toContain('response.body.a')
    expect(members).not.toContain('response.body.a.b')
  })
})
