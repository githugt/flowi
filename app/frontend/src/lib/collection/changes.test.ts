import { describe, expect, it } from 'vitest'
import { changeLines, changesChip, changesCollection, changesNode, findingTone, impactTone, itemPlace, itemSeverity, moveBlocked, moveQuestion, type ReviewItem } from './changes'

const item = (over: Partial<ReviewItem> = {}): ReviewItem => ({
  id: 'R1', kind: 'request', kindLabel: 'Request', state: 'modified', stateLabel: 'Changed', name: 'orders/create', file: 'requests/orders/create.req.yaml', oldFile: '',
  node: '', summary: '', formatOnly: false, problem: '', changes: [], impact: [], secrets: [], ...over,
})

describe('the Changes tab node', () => {
  it('names the collection and reads it back', () => {
    expect(changesNode('C-1')).toBe('screen:changes:C-1')
    expect(changesCollection('screen:changes:C-1')).toBe('C-1')
  })
  it('is no collection for another node', () => {
    expect(changesCollection('screen:collection:C-1')).toBe('')
    expect(changesCollection('r:C-1:R-1')).toBe('')
  })
})

describe('changesChip', () => {
  it('shows nothing for no review, a clean one or a state that is not a review', () => {
    expect(changesChip(undefined)).toBeUndefined()
    expect(changesChip({ state: 'ok', changed: 0, secrets: 0, breaks: 0 })).toBeUndefined()
    expect(changesChip({ state: 'not-repository', changed: 0, secrets: 0, breaks: 0 })).toBeUndefined()
    expect(changesChip({ state: 'no-git', changed: 3, secrets: 1, breaks: 1 })).toBeUndefined()
  })
  it('counts the items and is fail for a credential, warn for a break, info otherwise', () => {
    expect(changesChip({ state: 'ok', changed: 5, secrets: 1, breaks: 2 })).toMatchObject({ text: '5 changed', tone: 'fail' })
    expect(changesChip({ state: 'ok', changed: 2, secrets: 0, breaks: 1 })).toMatchObject({ text: '2 changed', tone: 'warn' })
    expect(changesChip({ state: 'ok', changed: 1, secrets: 0, breaks: 0 })).toMatchObject({ text: '1 changed', tone: 'info' })
  })
  it('says in its title what it found, with the number in the right form', () => {
    expect(changesChip({ state: 'ok', changed: 1, secrets: 1, breaks: 0 })?.title).toContain('1 item differ')
    expect(changesChip({ state: 'ok', changed: 3, secrets: 2, breaks: 0 })?.title).toContain('2 possible credentials')
  })
})

describe('tones', () => {
  it('draws a break as a failure and a changed behaviour as a warning', () => {
    expect(impactTone('breaks')).toBe('fail')
    expect(impactTone('changes')).toBe('warn')
    expect(impactTone('info')).toBe('info')
  })
  it('draws a likely credential as a failure', () => {
    expect(findingTone('high')).toBe('fail')
    expect(findingTone('medium')).toBe('warn')
  })
})

describe('itemSeverity', () => {
  it('is highest for a credential, a break or a file that cannot be read', () => {
    expect(itemSeverity(item({ secrets: [{ level: 'high', where: 'x', why: '', hint: '', movable: false, name: 'x', version: '', list: '', secret: 'x' }] }))).toBe(2)
    expect(itemSeverity(item({ impact: [{ level: 'breaks', text: '', users: [] }] }))).toBe(2)
    expect(itemSeverity(item({ problem: 'conflict markers' }))).toBe(2)
  })
  it('is middle for a changed behaviour and lowest for the rest', () => {
    expect(itemSeverity(item({ impact: [{ level: 'changes', text: '', users: [] }] }))).toBe(1)
    expect(itemSeverity(item({ impact: [{ level: 'info', text: '', users: [] }] }))).toBe(0)
    expect(itemSeverity(item())).toBe(0)
  })
})

describe('changeLines', () => {
  it('lays what was above what is, a line each', () => {
    const lines = changeLines({ section: 'url', version: '', label: 'URL changed', before: 'a\nb', after: 'c', detail: '' })
    expect(lines).toEqual([
      { kind: 'del', text: 'a' },
      { kind: 'del', text: 'b' },
      { kind: 'add', text: 'c' },
    ])
  })
  it('has only added lines for something new and only deleted ones for something removed', () => {
    expect(changeLines({ section: '', version: '', label: '', before: '', after: 'x', detail: '' })).toEqual([{ kind: 'add', text: 'x' }])
    expect(changeLines({ section: '', version: '', label: '', before: 'x', after: '', detail: '' })).toEqual([{ kind: 'del', text: 'x' }])
  })
})

describe('itemPlace', () => {
  it('is the file, or the old and new file of one that moved', () => {
    expect(itemPlace(item())).toBe('requests/orders/create.req.yaml')
    expect(itemPlace(item({ state: 'renamed', oldFile: 'requests/old.req.yaml', file: 'requests/new.req.yaml' }))).toBe('requests/old.req.yaml to requests/new.req.yaml')
  })
})

describe('the Changes screen wiring', () => {
  it('is reached from the footer chip and read-only: no commit, stage or revert', async () => {
    const footer = (await import('../../components/shell/Footer.svelte?raw')).default as string
    const app = (await import('../../App.svelte?raw')).default as string
    const screen = (await import('../../components/screens/ChangesScreen.svelte?raw')).default as string

    expect(footer).toContain('changesNode(where.collection)')
    expect(app).toContain("import('./components/screens/ChangesScreen.svelte')") // lazy: its own chunk
    expect(screen).toContain('CollectionService.Changes(id)')
    expect(screen).not.toMatch(/<Button[^>]*>\s*(Commit|Stage|Revert|Reset|Discard|Checkout)/)
    // Read-only on git. The one write is "Move to secrets" (the request's file and the vault), which asks first and never calls git.
    expect(screen).not.toMatch(/CollectionService\.(?!Changes\b|MoveToSecret\b)/)
    expect(screen).toMatch(/ui\.confirm\(\s*q\.title/)
  })
})

describe('Move to secrets', () => {
  // Before: a flagged credential came with advice in words and nothing to press.
  it('is blocked for a value that is not a row of a request, and without an environment, with the reason', () => {
    expect(moveBlocked({ movable: true }, 'local')).toBe('')
    expect(moveBlocked({ movable: false }, 'local')).toMatch(/by hand/)
    expect(moveBlocked({ movable: true }, '')).toMatch(/Choose an environment/)
  })
  it('asks with what is written where, and says git is not touched', () => {
    const q = moveQuestion({ name: 'X-Api-Key', secret: 'x_api_key', where: 'header X-Api-Key (version 1)' }, 'local')

    expect(q.title).toBe('Move X-Api-Key to the secrets?')
    expect(q.text).toContain('secret x_api_key for the local environment')
    expect(q.text).toContain('{{secret.x_api_key}}')
    expect(q.text).toMatch(/Nothing is staged, committed or reverted/)
  })
})
