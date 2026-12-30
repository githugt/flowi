import { describe, expect, it } from 'vitest'
import type { NotebookBlock, NotebookNeed } from '$lib/app/types'
import {
  alreadyIn,
  movedName,
  bodyLabel, namesApart, checksText, draftChanged, notebookTree, splitNotebookName, runSet, draftOf, formOf, nameFromTitle, needRows, notebookNode, notebookOf, optionsText, resultTone, runSummary, suggestionLabel, validNotebookName, verdictMark,
} from './notebooks'

const block = (over: Partial<NotebookBlock> = {}): NotebookBlock => ({
  index: 0, number: 1, startsAt: 0, name: 'login', kind: 'request', target: 'auth/login', label: 'Login', method: 'POST', node: 'r:C1:R1', gives: [], description: '', problem: '', env: '', version: '', values: { email: 'a@example.com' }, expect: '', assert: [], ...over,
})
const need = (over: Partial<NotebookNeed>): NotebookNeed => ({ name: 'x', where: '', default: '', fromEnv: false, suggest: [], ...over })

describe('the notebook tab', () => {
  it('names a notebook by its collection and name and reads it back, even when the collection id has a slash', () => {
    expect(notebookOf(notebookNode('C1', 'sign-in'))).toEqual({ scope: 'C1', name: 'sign-in' })
    expect(notebookOf(notebookNode('C1', 'guides/start'))).toEqual({ scope: 'C1', name: 'guides/start' }) // a folder's notebook keeps its folder
  })

  it('is not a notebook for any other node or a half-written one', () => {
    expect(notebookOf('screen:home')).toBeNull()
    expect(notebookOf('notebook:C1')).toBeNull()
    expect(notebookOf('notebook:C1/')).toBeNull()
  })
})

describe('a block draft', () => {
  it('is not changed by blank checks or empty values, which Go leaves out', () => {
    // Before: n/a. A form that showed "Unsaved changes" for a blank row would write nothing different.
    const b = block({ assert: ['status == 200'] })
    const d = draftOf(b)
    d.assert = ['status == 200', '  ']
    d.values = { ...d.values, code: '' }

    expect(draftChanged(b, d)).toBe(false)
  })

  it('is changed by a value, a check, the expected status or an option', () => {
    const b = block()
    const edits: ((d: ReturnType<typeof draftOf>) => void)[] = [(d) => (d.values.email = 'x'), (d) => void d.assert.push('status == 1'), (d) => (d.expect = '201'), (d) => (d.env = 'staging'), (d) => (d.name = 'other')]
    for (const edit of edits) {
      const d = draftOf(b)
      edit(d)
      expect(draftChanged(b, d)).toBe(true)
    }
  })

  it('writes a form with the block\'s own target', () => {
    const f = formOf(block(), { ...draftOf(block()), expect: '201' })

    expect(f).toMatchObject({ kind: 'request', target: 'auth/login', expect: '201', values: { email: 'a@example.com' } })
  })
})

describe('the rows of what a block needs', () => {
  it('has a row for each value the block must give and leaves out what the environment holds', () => {
    const { rows, fromEnv } = needRows([need({ name: 'email', where: 'in the body' }), need({ name: 'base_url', fromEnv: true })], {})

    expect(rows.map((r) => r.name)).toEqual(['email'])
    expect(fromEnv).toEqual(['base_url'])
  })

  it('keeps a row for an environment name the block gives a value to, so the override can be seen', () => {
    const { rows, fromEnv } = needRows([need({ name: 'base_url', fromEnv: true })], { base_url: 'http://x' })

    expect(rows.map((r) => r.name)).toEqual(['base_url'])
    expect(fromEnv).toEqual([])
  })

  it('shows a value the block gives that nothing reads, marked, so nothing written is hidden', () => {
    const { rows } = needRows([need({ name: 'email' })], { email: 'a', stale: 'b' })

    expect(rows.map((r) => [r.name, r.extra])).toEqual([['email', false], ['stale', true]])
  })
})

describe('the words of the closed sections', () => {
  it('says what a block checks', () => {
    expect(checksText({ expect: '', assert: [] })).toBe('none')
    expect(checksText({ expect: '201', assert: ['a', ' ', 'b'] })).toBe('expects 201 · 2 checks')
    expect(checksText({ expect: '', assert: ['a'] })).toBe('1 check')
  })

  it('says what the options set, or that they are the defaults', () => {
    expect(optionsText({ number: '', name: '', env: '', version: '' })).toBe('defaults')
    expect(optionsText({ number: '', name: 'create', env: 'staging', version: '2' })).toBe('named create · staging · version 2')
    expect(optionsText({ number: '1', name: '', env: '', version: '' })).toBe('number 1')
  })
  it('carries a number the block sets through the draft and the form', () => {
    // Before: blocks were numbered by their place only.
    const b = block({ number: 1, startsAt: 1 })

    expect(draftOf(b).number).toBe('1')
    expect(formOf(b, draftOf(b)).number).toBe('1')
    expect(draftOf(block()).number).toBe('')
    expect(draftChanged(b, { ...draftOf(b), number: '4' })).toBe(true)
  })
})

describe('results', () => {
  it('marks a verdict and tones a status', () => {
    expect([verdictMark('passed'), verdictMark('failed'), verdictMark('error'), verdictMark('skipped')]).toEqual(['✓', '✗', '✗', '–'])
    expect([resultTone('passed'), resultTone('error'), resultTone('skipped')]).toEqual(['ok', 'bad', 'quiet'])
  })

  it('sums a run up', () => {
    const r = (status: string) => ({ index: 0, status, summary: '', http: 0, millis: 0, problem: '', lines: [], body: '', lang: '', values: [], checks: [], steps: [] })

    expect(runSummary({})).toBe('Not run yet')
    expect(runSummary({ 0: r('passed'), 1: r('passed'), 2: r('error') })).toBe('2 passed · 1 failed')
  })

  it('reads a reference to an earlier block as the chip says it', () => {
    expect(suggestionLabel('{{blocks.login.token}}')).toEqual({ block: 'login', value: 'token' })
    expect(suggestionLabel('{{blocks.create.body.items[0].id}}')).toEqual({ block: 'create', value: 'body.items[0].id' })
    expect(suggestionLabel('ada@example.com')).toBeNull()
  })
})

describe('a notebook name', () => {
  it('takes what the library takes', () => {
    expect(validNotebookName('first-login')).toBe(true)
    expect(validNotebookName('Refund runbook')).toBe(true)
    expect(['', '-x', '..', 'a..b', 'x.', 'a/', '/a', 'a//b', 'a/.b', 'a/b.', 'a /b'].map(validNotebookName)).toEqual(Array(11).fill(false))
    expect(['guides/start', 'a/b/c d'].map(validNotebookName)).toEqual([true, true])
  })

  it('is suggested from a title', () => {
    expect(nameFromTitle('Place your first order!')).toBe('place-your-first-order')
    expect(nameFromTitle('   ')).toBe('')
    expect(validNotebookName(nameFromTitle('Sign in — OAuth (v2)'))).toBe(true)
  })
})

describe('what a Run of one block runs', () => {
  const blocks = [{ index: 0, name: 'login' }, { index: 1, name: 'create' }, { index: 2, name: 'pay' }, { index: 3, name: '' }]
  const values: Record<number, Record<string, string>> = {
    0: { email: 'a@example.com' },
    1: { token: '{{blocks.login.token}}' },
    2: { order: '{{blocks.create.orderId}}' },
    3: { x: '{{ blocks.pay.status }}', y: '{{blocks.later.x}}' },
  }
  const of = (i: number) => values[i]

  it('is the block alone when it uses nothing from another', () => {
    expect(runSet(blocks, of, 0)).toEqual([0])
  })

  it('adds the blocks it uses, and those they use, in page order', () => {
    expect(runSet(blocks, of, 2)).toEqual([0, 1, 2])
    expect(runSet(blocks, of, 3)).toEqual([0, 1, 2, 3])
  })

  it('ignores a name that is not a block above it', () => {
    expect(runSet([{ index: 0, name: 'a' }, { index: 1, name: 'b' }], (i): Record<string, string> => (i === 0 ? { v: '{{blocks.b.x}}' } : {}), 0)).toEqual([0])
  })
})

describe('notebookTree', () => {
  const list = [
    { name: 'sign-in', blocks: 2, problems: 0 },
    { name: 'guides/start/first', blocks: 1, problems: 1 },
    { name: 'guides/overview', blocks: 3, problems: 0 },
    { name: 'a-first', blocks: 1, problems: 0 },
  ]

  it('puts the notebooks in the folders they sit in, folders first and each level by name', () => {
    // Before: n/a. A notebook's folder was part of its file name, so it could not be told from a notebook.
    const rows = notebookTree(list)

    expect(rows.map((r) => [r.label, r.folder])).toEqual([['guides', true], ['a-first', false], ['sign-in', false]])
    const guides = rows[0]
    expect(guides.children.map((r) => [r.label, r.folder])).toEqual([['start', true], ['overview', false]])
    expect(guides.children[0].children[0]).toMatchObject({ id: 'guides/start/first', label: 'first', blocks: 1, problems: 1 })
  })

  it('keeps only what a search matches, with the folders that lead to it', () => {
    const rows = notebookTree(list, 'FIRST')

    expect(rows.map((r) => r.label)).toEqual(['guides', 'a-first'])
    expect(rows[0].children.map((r) => r.label)).toEqual(['start'])
  })

  it('splits a name into its folders and its page', () => {
    expect(splitNotebookName('guides/start/first')).toEqual({ folders: ['guides', 'start'], page: 'first' })
    expect(splitNotebookName('sign-in')).toEqual({ folders: [], page: 'sign-in' })
  })
})

describe('the line that folds a response', () => {
  it('says what the body is and how big', () => {
    // Before: n/a. The response is folded, so its size is said where it is folded.
    expect(bodyLabel('json', '{"a":1}')).toBe('json · 7 B')
    expect(bodyLabel('', 'x'.repeat(2048))).toBe('text · 2.0 KB')
    expect(bodyLabel('text', 'é')).toBe('text · 2 B')
  })
})

describe('a block name beside its title', () => {
  it('is left out when it only repeats the title or the request path', () => {
    // Before: every named block showed "named login", also on a request called Login.
    expect(namesApart('login', 'Login', 'auth/login')).toBe(false)
    expect(namesApart('login', 'Sign in', 'auth/login')).toBe(false)
    expect(namesApart('user-login', 'User login', 'x')).toBe(false)
    expect(namesApart('session', 'Login', 'auth/login')).toBe(true)
    expect(namesApart('', 'Login', 'auth/login')).toBe(false)
  })
})

describe('moving a notebook into a folder', () => {
  it('keeps its own last part and puts the folder in front, or none for the top of the collection', () => {
    // Before: n/a. A notebook stayed in the folder it was made in.
    expect(movedName('sign-in', 'guides/start')).toBe('guides/start/sign-in')
    expect(movedName('old/sign-in', 'guides')).toBe('guides/sign-in')
    expect(movedName('old/sign-in', '')).toBe('sign-in')
  })

  it('knows a notebook already in the folder', () => {
    expect(alreadyIn('guides/sign-in', 'guides')).toBe(true)
    expect(alreadyIn('sign-in', '')).toBe(true)
    expect(alreadyIn('sign-in', 'guides')).toBe(false)
  })
})
