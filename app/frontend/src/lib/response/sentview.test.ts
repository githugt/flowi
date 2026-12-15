import { describe, expect, it } from 'vitest'
import type { PartView } from '$lib/app/types'
import { bodyLabel, bodyViews, compactJson, headersLabel, jsonTree, markSegments, sentSections, sizeOfText, splitRequestLine } from './sentview'

const line: PartView = { heading: '', kind: 'lines', lines: ['POST https://shop.example.test/orders'] }
const headers: PartView = { heading: 'Headers', kind: 'table', rows: [{ key: 'Accept', value: 'application/json' }] }
const body: PartView = { heading: 'Body', kind: 'code', code: '{\n  "a": 1\n}', lang: 'json' }

describe('sentSections', () => {
  it('Given the parts of an HTTP send When sorted Then the line, the headers and the body each have their place', () => {
    const s = sentSections([line, headers, body])

    expect(s.line).toEqual({ method: 'POST', url: 'https://shop.example.test/orders' })
    expect(s.headers).toBe(headers)
    expect(s.bodies).toEqual([body])
    expect(s.rest).toEqual([])
  })

  it('Given a message request with two messages When sorted Then both are bodies, in order', () => {
    const m2: PartView = { ...body, heading: 'Message sent', code: '"two"' }

    expect(sentSections([line, { ...body, heading: 'Message sent' }, m2]).bodies.map((b) => b.code)).toEqual([body.code, '"two"'])
  })

  it('Given a send with no headers and no body When sorted Then there is only the line', () => {
    const s = sentSections([line])

    expect(s.headers).toBeNull()
    expect(s.bodies).toEqual([])
  })

  it('Given a part Go lays out that is none of those When sorted Then it is kept in rest, not lost', () => {
    const extra: PartView = { heading: 'With (as written)', kind: 'table', rows: [] }

    expect(sentSections([line, extra]).rest).toEqual([extra])
  })
})

describe('splitRequestLine', () => {
  it('Given a verb and an address When split Then both come back', () => {
    expect(splitRequestLine('GRPC localhost:50051/shop.Orders/Create')).toEqual({ method: 'GRPC', url: 'localhost:50051/shop.Orders/Create' })
  })
  it('Given an address alone When split Then there is no verb', () => {
    expect(splitRequestLine('localhost')).toEqual({ method: '', url: 'localhost' })
  })
})

describe('labels by kind of request', () => {
  it('Given each kind When asked Then a body is a Body, a Message, Messages or a Query, and gRPC headers are Metadata', () => {
    expect(bodyLabel('http', 1)).toBe('Body')
    expect(bodyLabel('grpc', 1)).toBe('Message')
    expect(bodyLabel('async', 3)).toBe('Messages')
    expect(bodyLabel('dataset', 1)).toBe('Query')
    expect(headersLabel('grpc')).toBe('Metadata')
    expect(headersLabel('http')).toBe('Headers')
  })
})

describe('JSON bodies', () => {
  it('Given a JSON body When asked for views Then it has Pretty, Tree and Compact; any other text has none to choose', () => {
    expect(bodyViews('{"a":1}').map((v) => v.id)).toEqual(['pretty', 'tree', 'compact'])
    expect(bodyViews('SELECT 1')).toEqual([])
    expect(bodyViews('42')).toEqual([])
  })
  it('Given pretty JSON When compacted Then it is on one line, and text that is not JSON is null', () => {
    expect(compactJson('{\n  "a": 1,\n  "b": [1, 2]\n}')).toBe('{"a":1,"b":[1,2]}')
    expect(compactJson('SELECT 1')).toBeNull()
    expect(jsonTree('{"a":1}')).toEqual({ a: 1 })
    expect(jsonTree('"x"')).toBeUndefined()
  })
})

describe('markSegments', () => {
  const seg = [{ text: '{"name": "Ada Lovelace"}', cls: 'str' }, { text: '\n', cls: '' }]

  it('Given a query When marked Then each match is a hit that keeps its colour, case ignored', () => {
    const r = markSegments(seg, 'ADA')

    expect(r.hits).toBe(1)
    expect(r.segments.filter((s) => s.hit).map((s) => [s.text, s.cls])).toEqual([['Ada', 'str']])
    expect(r.segments.map((s) => s.text).join('')).toBe('{"name": "Ada Lovelace"}\n')
  })
  it('Given no query When marked Then nothing changes and there are no hits', () => {
    expect(markSegments(seg, '  ')).toEqual({ segments: seg, hits: 0 })
  })
  it('Given a query twice in one segment When marked Then both are hits', () => {
    expect(markSegments([{ text: 'aXbXc', cls: '' }], 'x').hits).toBe(2)
  })
})

describe('sizeOfText', () => {
  it('Given a small and a larger text When sized Then bytes and kilobytes', () => {
    expect(sizeOfText('abc')).toBe('3 B')
    expect(sizeOfText('x'.repeat(2500))).toBe('2.5 KB')
  })
})
