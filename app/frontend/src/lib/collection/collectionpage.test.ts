import { describe, expect, it } from 'vitest'
import type { PageState } from './collectionpage'
import { type Drift, type Endpoint, type Impact, collectionOfRow, driftText, impactText, endpointMatches, groupCount, groupEndpoints, headline, headlineChips, headlineParts, kindSummary, levelChoices, levelShown, documentOrigin, documentOriginHint, namesSummary, pageCollection, problemBadge, pageNode, runTone, usesText, fixableByWording, findingHint, findingTone, placeAt, authUseText, blueprintText, dependencyText, overlayUseText, fileKind, filesSummary, fileStateText, type PageFile, type PageSchemas, type LinkInput, type LinkSource, candidateWhy, linkState, linksSummary, schemaSource, schemasSummary, shapeFields, variantsText, whereText } from './collectionpage'

const state = (o: Partial<Parameters<typeof headline>[0]> = {}) => ({ requestsUncalled: 0, requestsTotal: 0, problems: [], notExercised: [], failing: 0, neverRan: 0, broken: [], specTotal: 0, specErrors: 0, impactBroken: 0, driftMoved: 0, ...o }) as PageState

describe('page node', () => {
  it('names one tab for each collection and reads the collection back', () => {
    expect(pageNode('C1')).toBe('screen:collection:C1')
    expect(pageCollection(pageNode('C1'))).toBe('C1')
    expect(pageCollection('screen:checks')).toBe('')
  })
  it('takes the collection of a sidebar row, with or without the c: prefix', () => {
    expect(collectionOfRow({ id: 'c:C1', kind: 'collection' })).toBe('C1')
    expect(collectionOfRow({ id: 'C1', kind: 'collection' })).toBe('C1')
    expect(collectionOfRow({ id: 'r:C1:r1', kind: 'request' })).toBe('')
    expect(collectionOfRow(undefined)).toBe('')
  })
})

describe('headline', () => {
  it('is calm when nothing needs a look', () => {
    expect(headline(state({ requestsTotal: 3 }))).toEqual({ text: 'Nothing needs a look.', tone: 'ok' })
  })
  it('puts a failing flow first and calls it bad, and leaves what is not exercised out of the problems', () => {
    const h = headline(state({ failing: 2, neverRan: 1, requestsTotal: 4, requestsUncalled: 1 }))

    expect(h.text).toBe('2 flows failing')
    expect(h.tone).toBe('bad')
  })
  // Before: a flow that never ran and an operation no flow calls were warnings, so the page looked unwell for them.
  it('does not call what is not exercised a problem, but says it', () => {
    expect(headline(state({ neverRan: 1, requestsUncalled: 2 }))).toEqual({ text: 'Nothing needs a look. 1 flow never ran · 2 requests no flow calls.', tone: 'ok' })
  })
  it('calls an unreadable file bad', () => {
    expect(headline(state({ broken: ['pets/odd'] }))).toEqual({ text: '1 file that cannot be read', tone: 'bad' })
  })
})

describe('headline and the imported documents', () => {
  it('counts rule errors as bad and the other findings as notes', () => {
    expect(headline(state({ specTotal: 5, specErrors: 2 }))).toEqual({ text: '2 rule errors in the imported documents · 3 warnings in the imported documents', tone: 'bad' })
  })
  it('only warns for notes', () => {
    expect(headline(state({ specTotal: 1 }))).toEqual({ text: '1 warning in the imported documents', tone: 'warn' })
  })
  // Before: the line was one chip painted by its worst part, so the warnings beside a failing flow were red too.
  it('should give a warning its own tone beside a failing flow', () => {
    expect(headlineParts(state({ failing: 1, specTotal: 2 }))).toEqual([
      { text: '1 flow failing', tone: 'bad' },
      { text: '2 warnings in the imported documents', tone: 'warn' },
    ])
  })
})

describe('runTone', () => {
  it('maps a run status to a pill tone', () => {
    expect(runTone('passed')).toBe('ok')
    expect(runTone('failed')).toBe('bad')
    expect(runTone('skipped')).toBe('warn')
    expect(runTone('')).toBe('')
  })
})

describe('spec rule levels', () => {
  const rule = { name: 'path-case', about: '', default: 'off', level: 'error', chosen: true }
  it('offers the default first, named with its level', () => {
    expect(levelChoices(rule).map((c) => c.label)).toEqual(['Default (off)', 'Off', 'Note', 'Warning', 'Error'])
    expect(levelChoices(rule)[0].value).toBe('')
  })
  it('shows the choice, or the default when nothing was chosen', () => {
    expect(levelShown(rule)).toBe('error')
    expect(levelShown({ ...rule, chosen: false, level: 'off' })).toBe('')
  })
})

const ep = (o: Partial<Endpoint>): Endpoint => ({ node: 'n', path: 'p', name: '', summary: '', verb: 'GET', where: '/x', folder: '', tags: [], operation: '', versions: [], used: [], statuses: [], unread: 0, impact: { consumers: 0, broken: 0, unknown: 0, contract: '', notes: [] }, drift: { checked: false, at: '', via: [], new: 0, missing: 0, changed: 0, noSchema: false, notes: [] }, writes: '', checkable: true, assertions: [], ...o })

describe('groupEndpoints', () => {
  const list = [
    ep({ path: 'a', where: '/otp', verb: 'GET', tags: ['test'], folder: 'otp' }),
    ep({ path: 'b', where: '/otp', verb: 'POST', tags: ['generate', 'mobile'] }),
    ep({ path: 'c', where: '/mobile', verb: 'POST', status: { name: 'review', color: '', icon: '', from: '', inherited: false, unknown: false } }),
  ]
  it('groups by URL path, so the methods of one path sit together', () => {
    const g = groupEndpoints(list, 'path')

    expect(g.map((x) => [x.key, x.endpoints.length])).toEqual([['/mobile', 1], ['/otp', 2]])
  })
  it('puts an endpoint with several tags in each, and the untagged last', () => {
    const g = groupEndpoints(list, 'tags')

    expect(g.map((x) => x.key)).toEqual(['generate', 'mobile', 'test', 'No tag'])
    expect(g[0].endpoints[0].path).toBe('b')
  })
  it('groups by folder, the top level last', () => {
    expect(groupEndpoints(list, 'folder').map((x) => x.key)).toEqual(['otp', 'Top level'])
  })
  it('groups by status, those without one last', () => {
    expect(groupEndpoints(list, 'status').map((x) => x.key)).toEqual(['review', 'No status'])
  })
  it('counts methods for a path and endpoints for the rest', () => {
    expect(groupCount(1, 'path')).toBe('1 method')
    expect(groupCount(2, 'path')).toBe('2 methods')
    expect(groupCount(1, 'tags')).toBe('1 endpoint')
  })
})

describe('endpointMatches', () => {
  it('needs every word somewhere in the verb, path, name, summary, tags or operation', () => {
    const e = ep({ verb: 'POST', where: '/otp/{id}/call', summary: 'Send an OTP via call', tags: ['generate'] })

    expect(endpointMatches(e, 'post call')).toBe(true)
    expect(endpointMatches(e, 'generate otp')).toBe(true)
    expect(endpointMatches(e, 'get call')).toBe(false)
    expect(endpointMatches(e, '')).toBe(true)
  })
})

// Before: the page said which flows call an operation, not whether what they read from it still fits or whether it moved.
describe('headline and what reads an operation', () => {
  it('puts a reader that no longer fits among the bad things, and moved responses among the warnings', () => {
    expect(headline(state({ impactBroken: 2 }))).toEqual({ text: '2 operations that something reads wrongly', tone: 'bad' })
    expect(headline(state({ driftMoved: 1 }))).toEqual({ text: '1 operation whose responses moved', tone: 'warn' })
  })
})

const impact = (o: Partial<Impact> = {}): Impact => ({ consumers: 0, broken: 0, unknown: 0, contract: '', notes: [], ...o })
const drift = (o: Partial<Drift> = {}): Drift => ({ checked: true, at: '', via: [], new: 0, missing: 0, changed: 0, noSchema: false, notes: [], ...o })

describe('impactText', () => {
  it('says nothing reads an operation, then how many readers fit, then which do not', () => {
    expect(impactText(impact())).toEqual({ text: 'nothing reads its responses', tone: '' })
    expect(impactText(impact({ consumers: 3, contract: 'example' }))).toEqual({ text: '3 readers, all fit its pinned example', tone: 'ok' })
    expect(impactText(impact({ consumers: 1, contract: 'response' }))).toEqual({ text: '1 reader, all fit its last saved response', tone: 'ok' })
    expect(impactText(impact({ consumers: 3, broken: 1 }))).toEqual({ text: '3 readers, 1 no longer fits its contract', tone: 'bad' })
    expect(impactText(impact({ consumers: 2, unknown: 2 })).tone).toBe('warn')
  })
})

describe('driftText', () => {
  it('is quiet until a check ran, then says no change, nothing to compare with, or what moved', () => {
    expect(driftText(drift({ checked: false }))).toEqual({ text: 'not checked', tone: '' })
    expect(driftText(drift())).toEqual({ text: 'no change', tone: 'ok' })
    expect(driftText(drift({ noSchema: true })).tone).toBe('warn')
    expect(driftText(drift({ new: 2 }))).toEqual({ text: '2 moved: 2 new', tone: 'warn' })
    expect(driftText(drift({ new: 1, missing: 1, changed: 2 }))).toEqual({ text: '4 moved: 1 new, 1 missing, 2 changed', tone: 'bad' })
  })
})

describe('headline and notes', () => {
  it('should count suggestions without calling them a problem', () => {
    const got = headline(state({ specNotes: 3 }))

    expect(got).toEqual({ text: 'Nothing needs a look. 3 suggestions in the imported documents.', tone: 'ok' })
  })

  it('should leave suggestions out of a line that already lists problems', () => {
    const got = headline(state({ failing: 1, specNotes: 3 }))

    expect(got.text).toBe('1 flow failing')
  })
})

describe('kindSummary', () => {
  it('should say how many descriptions there are of each kind, in the order they come', () => {
    const specs = [{ kind: 'OpenAPI' }, { kind: 'AsyncAPI' }, { kind: 'AsyncAPI' }, { kind: '' }]
    expect(kindSummary(specs)).toBe('4 descriptions: 1 OpenAPI, 2 AsyncAPI, 1 Other')
    expect(kindSummary([{ kind: 'OpenAPI' }])).toBe('1 description: 1 OpenAPI')
  })
})

describe('headlineChips', () => {
  // Before: with no problem the line was one chip that carried the suggestions too; with problems each was a chip.
  it('should give the suggestions a chip of their own, beside "Nothing needs a look" or the problems', () => {
    expect(headlineChips(state({ specNotes: 2 }))).toEqual([
      { text: 'Nothing needs a look', tone: 'ok' },
      { text: '2 suggestions in the imported documents', tone: 'info' },
    ])
    expect(headlineChips(state({ failing: 1, specNotes: 1 }))).toEqual([
      { text: '1 flow failing', tone: 'bad' },
      { text: '1 suggestion in the imported documents', tone: 'info' },
    ])
    expect(headlineChips(state({}))).toEqual([{ text: 'Nothing needs a look', tone: 'ok' }])
  })
  it('should give what is not exercised a chip of its own, in the information tone', () => {
    expect(headlineChips(state({ neverRan: 1, requestsUncalled: 3 }))).toEqual([
      { text: 'Nothing needs a look', tone: 'ok' },
      { text: '1 flow never ran', tone: 'info' },
      { text: '3 requests no flow calls', tone: 'info' },
    ])
  })
})

describe('the table of names', () => {
  it('should name who reads a value, shortly', () => {
    expect(usesText([])).toBe('nothing')
    expect(usesText([{ name: 'login' }, { name: 'login' }])).toBe('login')
    expect(usesText([{ name: 'a' }, { name: 'b' }])).toBe('a, b')
    expect(usesText([{ name: 'a' }, { name: 'b' }, { name: 'c' }, { name: 'd' }])).toBe('a, b and 2 more')
  })

  it('should say how many names are read and not defined, and how many are defined and never read', () => {
    expect(namesSummary([{ state: 'ok' }])).toBe('Every name that is read is defined.')
    expect(namesSummary([{ state: 'undefined' }, { state: 'undefined' }, { state: 'unused' }])).toBe('2 names read here but not defined; 1 defined but never read.')
  })
})

describe('problemBadge', () => {
  it('calls a missing file, a failing flow and a wrong read bad, and a moved response a warning', () => {
    expect(problemBadge('file')).toEqual({ label: 'Unreadable', tone: 'bad' })
    expect(problemBadge('flow').tone).toBe('bad')
    expect(problemBadge('contract').tone).toBe('bad')
    expect(problemBadge('drift')).toEqual({ label: 'Moved', tone: 'warn' })
  })
})

describe('documentOrigin', () => {
  // Before: the kept documents and the generated ones were two lists; one list says where each came from.
  it('words where a document came from, and what that means', () => {
    expect(documentOrigin('imported')).toBe('imported')
    expect(documentOrigin('generated')).toBe('generated')
    expect(documentOrigin('protobuf')).toBe('kept as it is')
    expect(documentOriginHint('generated')).toContain('rewritten when a request changes')
    expect(documentOriginHint('imported')).toContain('compared')
  })
})

describe('what the shared parts say about their use', () => {
  const auth = { name: 'bearer', kind: 'bearer', requests: [] as string[], defaultFor: [] as string[], inherits: 0 }
  it('says an authentication nothing here uses is not used here, since a default of the person can still reach it', () => {
    expect(authUseText(auth)).toBe('nothing here uses it')
  })
  it('counts the requests that name it, where it is the default, and who gets it from there', () => {
    expect(authUseText({ ...auth, requests: ['a', 'b'], defaultFor: ['the collection', 'admin'], inherits: 1 })).toBe(
      'named by 2 requests · default for the collection and admin · 1 more request gets it from that default',
    )
  })
  it('names the flows that apply an overlay and does not call one that no flow applies unused', () => {
    expect(overlayUseText({ name: 'slow', requests: 1, shared: 2, flows: ['checkout', 'nightly', 'soak'] })).toBe(
      'changes 1 request by name · 2 changes for every request it is used on · applied by checkout, nightly and soak',
    )
    expect(overlayUseText({ name: 'x', requests: 0, shared: 0, flows: [] })).toBe('no flow applies it (pick it when sending)')
  })
  it('counts the parameters of a blueprint', () => {
    expect(blueprintText({ name: 'poll', params: 2 })).toBe('2 parameters')
    expect(blueprintText({ name: 'poll', params: 0 })).toBe('no parameters')
  })
  it('says which flows reach into a dependency', () => {
    expect(dependencyText({ name: 'Shared', repo: '', mounted: true, reaches: ['checkout'] })).toBe('reached by checkout')
    expect(dependencyText({ name: 'Idle', repo: '', mounted: false, reaches: [] })).toBe('no flow reaches into it')
  })
})

describe('the files a collection reads', () => {
  const file = (state: PageFile['state']): PageFile => ({ path: 'a.json', kind: 'body', state, requests: ['r'], capture: false })
  it('says in plain words what each state means', () => {
    expect(fileStateText(file('found'))).toBe('there')
    expect(fileStateText(file('missing'))).toBe('not there')
    expect(fileStateText(file('outside'))).toContain('will not read it')
    expect(fileKind('proto')).toBe('.proto file')
    expect(fileKind('capture')).toBe('recorded messages')
    expect(fileKind('other')).toBe('other')
  })
  it('sums the list up, naming what is not there, what is outside and what could not be checked', () => {
    expect(filesSummary({ files: [], unchecked: 0 })).toBe('No request reads a file.')
    expect(filesSummary({ files: [file('found'), file('found')], unchecked: 0 })).toBe('2 files, all there.')
    expect(filesSummary({ files: [file('missing'), file('outside'), file('found')], unchecked: 2 })).toBe(
      '3 files: 1 not there, 1 outside the collection, 2 paths built from a variable, not checked.',
    )
  })
})

describe('what the stored schemas say', () => {
  const none: PageSchemas = { total: 0, inferred: 0, document: 0, edited: 0, requests: [], without: [], shapes: [], conflicts: [], links: { inputs: [], stale: [] } }
  it('says where the schemas came from, and what to do when there are none', () => {
    expect(schemasSummary(none)).toContain('Flowi learns a schema')
    expect(schemasSummary({ ...none, total: 6, inferred: 3, document: 2, edited: 1 })).toBe('6 schemas: 3 learned from sends, 2 from an API document, 1 edited by hand.')
    expect(schemasSummary({ ...none, total: 1, inferred: 1 })).toBe('1 schema: 1 learned from sends.')
    expect(schemaSource('user')).toBe('edited by hand')
  })
  it('names a place in a request, a shape by its first fields, and a field by its types', () => {
    expect(whereText({ request: 'users/list', node: 'n', part: 'response 200', where: '$.items[]' })).toBe('response 200, $.items[]')
    expect(shapeFields(['a', 'b', 'c'])).toBe('a, b, c')
    expect(shapeFields(['a', 'b', 'c', 'd', 'e', 'f'])).toBe('a, b, c, d and 2 more')
    expect(variantsText([{ type: 'string', where: [1, 2, 3] }, { type: 'number', where: [1] }])).toBe('string in 3 places, number in 1 place')
  })
})

describe('where inputs come from', () => {
  const input = (state: string): LinkInput => ({ request: 'orders/get', node: 'n', name: 'orderId', where: ['url'], state, candidates: [], rejected: [] })
  const source = (o: Partial<LinkSource>): LinkSource => ({ from: 'orders/create', node: 'n', field: '$.id', type: 'string', status: 'suggested', band: 'likely', reasons: ['the name matches: id'], flows: [], ...o })
  it('sums the inputs up by state, worst first, and says so when there are none', () => {
    expect(linksSummary({ inputs: [], stale: [] })).toBe('No request reads a value that has to come from somewhere else.')
    expect(linksSummary({ inputs: [input('wired'), input('suggested'), input('suggested'), input('disagree'), input('nothing')], stale: [] })).toBe(
      '5 inputs: 1 fed by a flow, 2 with a suggestion, 1 where flows disagree, 1 with nothing known.',
    )
  })
  it('names the state of an input in words with a tone', () => {
    expect(linkState('ambiguous')).toEqual({ text: 'several fit', tone: 'warn' })
    expect(linkState('confirmed').tone).toBe('ok')
    expect(linkState('odd')).toEqual({ text: 'odd', tone: '' })
  })
  it('says why a source is listed: how well a suggestion fits, which flows feed a wired one', () => {
    expect(candidateWhy(source({}))).toBe('likely: the name matches: id')
    expect(candidateWhy(source({ status: 'wired', flows: ['checkout', 'nightly'], reasons: ['a flow feeds it from here'] }))).toBe('2 flows: checkout, nightly')
    expect(candidateWhy(source({ status: 'confirmed', reasons: ['confirmed by a person'] }))).toBe('confirmed by a person')
  })
})

describe('document findings', () => {
  it('knows which rules the wording editor puts right, and which it does not', () => {
    expect(fixableByWording('operation-description')).toBe(true)
    expect(fixableByWording('info-description')).toBe(true)
    expect(fixableByWording('operation-tags')).toBe(false)
  })
  it('writes a hint as a sentence, and a place as file and line', () => {
    expect(findingHint('tag it, so it is grouped')).toBe('Tag it, so it is grouped.')
    expect(findingHint('Say so.')).toBe('Say so.')
    expect(findingHint('')).toBe('')
    expect(placeAt({ what: 'x', file: 'descriptions/a.yaml', line: 12, path: '', node: '' })).toBe('descriptions/a.yaml:12')
    expect(placeAt({ what: 'x', file: 'descriptions/a.yaml', line: 0, path: '', node: '' })).toBe('descriptions/a.yaml')
    expect(findingTone('error')).toBe('bad')
    expect(findingTone('note')).toBe('info')
    expect(findingTone('warning')).toBe('warn')
  })
})
