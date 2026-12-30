import { afterEach, beforeEach, describe, expect, it, vi } from 'vitest'
import { fake } from '$lib/testing/fakewails'

vi.mock('@wailsio/runtime', async () => (await import('$lib/testing/fakewails')).fake.runtime())
vi.mock('../../../bindings/github.com/githugt/flowi/app/internal/bridge', async () => (await import('$lib/testing/fakewails')).fake.bridge())

// The window's state, driven through a fake Go: the order answers and events arrive in is the test's to set.
// Before: app.svelte.ts held every race of the window (which click chooses the tab, which late event is dropped,
// whether a failed save closes a tab) and had no test; the ratchet only read its source.

const node = (id: string, kind: string, label = id) => ({ id, kind, label, children: [] })
const tree = (...nodes: ReturnType<typeof node>[]) => ({ roots: nodes, environments: [], selected: '' })

async function freshWindow() {
  vi.resetModules() // a new `app` and `ui`, so listeners and tabs of the last test are gone
  const { app } = await import('./app.svelte')
  const { ui } = await import('./ui.svelte')
  const { on } = await import('./bus')
  return { app, ui, on }
}

beforeEach(() => {
  fake.reset()
  vi.useFakeTimers()
})
afterEach(() => vi.useRealTimers())

/** The answers of a window that starts clean: nothing to restore, no welcome. */
function quietStart() {
  fake.answer('PanelsService.State', () => ({ log: [], problems: [], summary: '', history: [], opening: '' }))
  fake.answer('WorkspaceService.Tree', () => tree(node('r:A', 'request', 'Login'), node('f:B', 'flow', 'Checkout'), node('r:C', 'request', 'Logout')))
  fake.answer('SessionService.Restore', () => [])
  fake.answer('SessionService.ShowWelcome', () => false)
  fake.answer('SettingsService.State', () => new Promise(() => {})) // the settings screen is not under test
  fake.answer('TrashService.Sweep', () => undefined)
}

describe('app.open', () => {
  it('should let the newest click choose the tab when an older open answers last', async () => {
    // Arrange
    const { app } = await freshWindow()
    const slow = fake.deferred<unknown>()
    fake.answer('RequestService.Open', () => slow.promise)
    fake.answer('FlowService.Open', () => ({ node: 'f:B' }))

    // Act
    const first = app.open(node('r:A', 'request'))
    await app.open(node('f:B', 'flow'))
    slow.resolve({ node: 'r:A' })
    await first

    // Assert
    expect(app.active).toBe('f:B')
    expect(app.tabs.map((t) => t.node).sort()).toEqual(['f:B', 'r:A'])
  })

  // Before: the snippet is made a moment after Open, and its event can come first; the older answer to Open then replaced it, so the Code tab and the
  // URL bar's code button were empty until the format was changed.
  it('should keep the view an event brought while Open was answering, which has the snippet, over the older one Open gives', async () => {
    // Arrange
    const { app } = await freshWindow()
    quietStart()
    const slow = fake.deferred<unknown>()
    fake.answer('RequestService.Open', () => slow.promise)
    await app.init()

    // Act
    const opening = app.open(node('r:A', 'request'))
    fake.emit('request', { node: 'r:A', snippet: { text: 'curl http://x', format: 'curl' } })
    slow.resolve({ node: 'r:A', snippet: { text: '', format: 'curl' } })
    await opening

    // Assert
    expect(app.requests['r:A']?.snippet.text).toBe('curl http://x')
  })

  it('should use the answer to Open when no event came, and when the document was open already', async () => {
    // Arrange
    const { app } = await freshWindow()
    quietStart()
    let n = 0
    fake.answer('RequestService.Open', () => ({ node: 'r:A', snippet: { text: `v${++n}` } }))
    await app.init()

    // Act
    await app.open(node('r:A', 'request'))
    const first = app.requests['r:A']?.snippet.text
    await app.open(node('r:A', 'request'))

    // Assert
    expect(first).toBe('v1')
    expect(app.requests['r:A']?.snippet.text).toBe('v2')
  })

  it('should not open a second tab for a document that is open, and say why when Go refuses to open one', async () => {
    // Arrange
    const { app } = await freshWindow()
    fake.answer('RequestService.Open', (id: string) => (id === 'r:bad' ? Promise.reject(new Error('file is gone')) : { node: id }))

    // Act
    await app.open(node('r:A', 'request'))
    await app.open(node('r:A', 'request'))
    await app.open(node('r:bad', 'request'))

    // Assert
    expect(app.tabs.map((t) => t.node)).toEqual(['r:A'])
    expect(app.error).toBe('file is gone')
  })

  it('should open a group or a collection as nothing: they only expand', async () => {
    // Arrange
    const { app } = await freshWindow()

    // Act
    await app.open(node('c:1', 'collection'))

    // Assert
    expect(app.tabs).toEqual([])
    expect(fake.calls).toEqual([])
  })
})

describe('a request update that leaves out the response', () => {
  // Before: every update carried the whole response, nine times in one send.
  const response = (rev: number) => ({ rev, code: '200' })

  it('should keep the response the window holds', async () => {
    // Arrange
    const { app } = await freshWindow()
    quietStart()
    fake.answer('RequestService.Open', (id: string) => ({ node: id, response: response(3) }))
    await app.init()
    await app.open(node('r:A', 'request'))

    // Act
    fake.emit('request', { node: 'r:A', dirty: true, responseKept: 3 })

    // Assert
    expect(app.requests['r:A']?.dirty).toBe(true)
    expect(app.requests['r:A']?.response?.rev).toBe(3)
    expect(fake.called('RequestService.Response', 'r:A')).toBe(false)
  })

  it('should ask for a response that never reached the window', async () => {
    // Arrange
    const { app } = await freshWindow()
    quietStart()
    fake.answer('RequestService.Open', (id: string) => ({ node: id, response: response(3) }))
    fake.answer('RequestService.Response', () => response(4))
    await app.init()
    await app.open(node('r:A', 'request'))

    // Act
    fake.emit('request', { node: 'r:A', dirty: true, responseKept: 4 })
    await vi.advanceTimersByTimeAsync(0)

    // Assert
    expect(app.requests['r:A']?.response?.rev).toBe(4)
    expect(app.requests['r:A']?.dirty).toBe(true)
  })
})

describe('closing the Workbench tab', () => {
  it('should forget what was chosen there, and keep it while the tab is only left', async () => {
    // Arrange
    const { app } = await freshWindow()
    quietStart()
    await app.init()
    const { workbenchDraft } = await import('$lib/collection/workbenchdraft.svelte')
    app.openScreen('screen:workbench', 'Workbench')
    workbenchDraft.statement = 'SELECT 1'

    // Act
    app.openScreen('screen:home', 'Home')
    const left = workbenchDraft.statement
    await app.close('screen:workbench')

    // Assert
    expect(left).toBe('SELECT 1')
    expect(workbenchDraft.statement).toBe('')
  })
})

describe('late events for a closed tab', () => {
  it('should drop a request event that arrives after its tab closed, and take events again once it is reopened', async () => {
    // Arrange
    const { app } = await freshWindow()
    quietStart()
    fake.answer('RequestService.Open', (id: string) => ({ node: id, dirty: false }))
    await app.init()
    await app.open(node('r:A', 'request'))

    // Act
    await app.close('r:A')
    fake.emit('request', { node: 'r:A', dirty: true })
    const afterClose = app.requests['r:A']
    await app.open(node('r:A', 'request'))
    fake.emit('request', { node: 'r:A', dirty: true })

    // Assert
    expect(afterClose).toBeUndefined()
    expect(app.requests['r:A']?.dirty).toBe(true)
    expect(fake.called('RequestService.Open', 'r:A')).toBe(true)
  })

  it('should drop a flow run that arrives for a flow that is not open', async () => {
    // Arrange
    const { app } = await freshWindow()
    quietStart()
    await app.init()
    fake.answer('FlowService.Open', () => ({ node: 'f:B', run: null }))
    await app.open(node('f:B', 'flow'))
    await app.close('f:B')

    // Act
    fake.emit('flowrun', { node: 'f:B', run: { status: 'passed' } })

    // Assert
    expect(app.flows['f:B']).toBeUndefined()
  })

  it('should keep the held tree when an event repeats it, so readers are not woken for nothing', async () => {
    // Arrange
    const { app } = await freshWindow()
    quietStart()
    await app.init()
    const held = app.tree

    // Act
    fake.emit('workspace', JSON.parse(JSON.stringify(tree(node('r:A', 'request', 'Login'), node('f:B', 'flow', 'Checkout'), node('r:C', 'request', 'Logout')))))
    const same = app.tree
    fake.emit('workspace', tree(node('r:A', 'request', 'Login')))

    // Assert
    expect(same).toBe(held)
    expect(app.tree?.roots).toHaveLength(1)
  })
})

describe('app.init', () => {
  it('should say why it could not start and leave the session unrestored when Go fails', async () => {
    // Arrange
    const { app } = await freshWindow()
    quietStart()
    fake.answer('WorkspaceService.Tree', () => Promise.reject(new Error('workspace locked')))

    // Act
    await app.init()

    // Assert
    expect(app.error).toBe('Could not start: workspace locked')
    expect(app.restored).toBe(false)
    expect(fake.called('SessionService.Restore')).toBe(false)
  })

  it('should bring back the tabs of the last session behind each other and choose the last, and sweep drafts once', async () => {
    // Arrange
    const { app } = await freshWindow()
    quietStart()
    fake.answer('SessionService.Restore', () => ['r:A', 'f:B', 'gone'])
    fake.answer('RequestService.Open', (id: string) => ({ node: id }))
    fake.answer('FlowService.Open', (id: string) => ({ node: id }))

    // Act
    await app.init()

    // Assert
    expect(app.tabs.map((t) => t.node)).toEqual(['r:A', 'f:B'])
    expect(app.active).toBe('f:B')
    expect(app.restored).toBe(true)
    expect(fake.callsTo('TrashService.Sweep')).toEqual([[['r:A', 'f:B']]])
  })

  it('should open the Welcome page on the first launch and Home after that', async () => {
    // Arrange
    const first = await freshWindow()
    quietStart()
    fake.answer('SessionService.ShowWelcome', () => true)

    // Act
    await first.app.init()
    const welcome = first.app.active

    // Assert
    expect(welcome).toBe('screen:welcome')

    // Arrange (second launch)
    fake.reset()
    const later = await freshWindow()
    quietStart()
    await later.app.init()
    expect(later.app.active).toBe('screen:home')
  })

  it('should run one draft sweep at a time: a slow pass is not overlapped by the next tick', async () => {
    // Arrange
    const { app } = await freshWindow()
    quietStart()
    const slow = fake.deferred<void>()
    fake.answer('TrashService.Sweep', () => slow.promise)

    // Act
    await app.init()
    await vi.advanceTimersByTimeAsync(30 * 60 * 1000)
    const during = fake.callsTo('TrashService.Sweep').length
    slow.resolve()
    await vi.advanceTimersByTimeAsync(30 * 60 * 1000)

    // Assert
    expect(during).toBe(1)
    expect(fake.callsTo('TrashService.Sweep').length).toBe(2)
  })
})

describe('closing a tab with unsaved edits', () => {
  async function openDirty() {
    const w = await freshWindow()
    quietStart()
    fake.answer('RequestService.Open', (id: string) => ({ node: id, dirty: true }))
    await w.app.init()
    w.app.tabs = [] // the Home tab init opens is not under test
    await w.app.open(node('r:A', 'request', 'Login'))
    return w
  }

  it('should ask first, and close at once when nothing is unsaved', async () => {
    // Arrange
    const { app, ui } = await openDirty()
    fake.answer('RequestService.Open', (id: string) => ({ node: id, dirty: false }))
    await app.open(node('r:C', 'request', 'Logout'))

    // Act
    await app.requestClose('r:C')
    const clean = app.tabs.map((t) => t.node)
    await app.requestClose('r:A')

    // Assert
    expect(clean).toEqual(['r:A'])
    expect(ui.dialog).toMatchObject({ kind: 'unsaved', text: 'Login has changes that are not saved.' })
    expect(app.tabs.map((t) => t.node)).toEqual(['r:A'])
  })

  it('should close only after the save has landed, which Go reports as an event', async () => {
    // Arrange
    const { app, ui } = await openDirty()
    await app.requestClose('r:A')
    const dialog = ui.take()
    if (dialog?.kind !== 'unsaved') throw new Error('no unsaved dialog')

    // Act
    const saving = dialog.save() as unknown as Promise<void>
    await vi.advanceTimersByTimeAsync(100) // the write has not finished: the tab must stay
    const waiting = app.tabs.length
    fake.emit('request', { node: 'r:A', dirty: false })
    await vi.advanceTimersByTimeAsync(100)
    await saving

    // Assert
    expect(fake.called('RequestService.Save', 'r:A')).toBe(true)
    expect(waiting).toBe(1)
    expect(app.tabs).toEqual([])
  })

  it('should keep the tab and say why when the save fails', async () => {
    // Arrange
    const { app, ui } = await openDirty()
    await app.requestClose('r:A')
    const dialog = ui.take()
    if (dialog?.kind !== 'unsaved') throw new Error('no unsaved dialog')

    // Act
    const saving = dialog.save() as unknown as Promise<void>
    await vi.advanceTimersByTimeAsync(10)
    fake.emit('request', { node: 'r:A', dirty: true, error: 'disk full' })
    await vi.advanceTimersByTimeAsync(100)
    await saving

    // Assert
    expect(app.tabs.map((t) => t.node)).toEqual(['r:A'])
    expect(ui.toasts.map((t) => [t.text, t.level])).toEqual([['Not saved: disk full. The tab stays open.', 'error']])
  })

  it('should give up waiting for a save that never reports and keep the tab', async () => {
    // Arrange
    const { app, ui } = await openDirty()
    await app.requestClose('r:A')
    const dialog = ui.take()
    if (dialog?.kind !== 'unsaved') throw new Error('no unsaved dialog')

    // Act
    const saving = dialog.save() as unknown as Promise<void>
    await vi.advanceTimersByTimeAsync(6000)
    await saving

    // Assert
    expect(app.tabs.map((t) => t.node)).toEqual(['r:A'])
    expect(ui.toasts[0]?.text).toBe('Not saved. The tab stays open so the edits are not lost.')
  })
})

describe('tabs by menu', () => {
  async function threeTabs() {
    const w = await freshWindow()
    fake.answer('RequestService.Open', (id: string) => ({ node: id }))
    fake.answer('FlowService.Open', (id: string) => ({ node: id }))
    fake.answer('WorkspaceService.Tree', () => tree(node('r:A', 'request'), node('f:B', 'flow'), node('r:C', 'request')))
    fake.answer('PanelsService.State', () => ({ log: [], problems: [], summary: '', history: [], opening: '' }))
    fake.answer('SessionService.Restore', () => [])
    fake.answer('SessionService.ShowWelcome', () => false)
    fake.answer('SettingsService.State', () => new Promise(() => {}))
    await w.app.init()
    w.app.tabs = []
    for (const [id, kind] of [['r:A', 'request'], ['f:B', 'flow'], ['r:C', 'request']]) await w.app.open(node(id, kind))
    return w
  }

  it('should wrap round at both ends with next and previous, and jump with tab-N, clamped to the last', async () => {
    // Arrange
    const { app } = await threeTabs()

    // Act
    app.onMenu('next-tab')
    const wrapped = app.active
    app.onMenu('previous-tab')
    const back = app.active
    app.onMenu('tab-2')
    const second = app.active
    app.onMenu('tab-9')

    // Assert
    expect(wrapped).toBe('r:A')
    expect(back).toBe('r:C')
    expect(second).toBe('f:B')
    expect(app.active).toBe('r:C')
  })

  it('should reopen the tab closed last, skipping one that is already open again, and none when the tree lost it', async () => {
    // Arrange
    const { app } = await threeTabs()
    await app.close('f:B')
    await app.close('r:A')

    // Act
    await app.open(node('r:A', 'request')) // reopened by hand: Ctrl+Shift+T must not open it twice
    await app.reopenClosedTab()
    const brought = app.tabs.map((t) => t.node)
    await app.reopenClosedTab() // nothing left to bring back

    // Assert
    expect(brought).toEqual(['r:C', 'r:A', 'f:B'])
    expect(app.tabs).toHaveLength(3)
  })
})

describe('Go events that reach the user', () => {
  it('should offer Undo for a delete, run it against the deleted ids and show a problem Go reports', async () => {
    // Arrange
    const { app, ui } = await freshWindow()
    quietStart()
    await app.init()
    fake.answer('TrashService.Undo', () => 'name taken')

    // Act
    fake.emit('deleted', { text: 'Deleted Login', ids: ['r:A', 'r:C'] })
    const toast = ui.toasts[0]
    toast.action?.run()
    await vi.advanceTimersByTimeAsync(0)

    // Assert
    expect(toast.text).toBe('Deleted Login')
    expect(fake.callsTo('TrashService.Undo')).toEqual([[['r:A', 'r:C']]])
    expect(ui.toasts.map((t) => [t.text, t.level])).toContainEqual(['name taken', 'error'])
  })

  it('should keep the Undo toast eight seconds', async () => {
    // Arrange
    const { app, ui } = await freshWindow()
    quietStart()
    await app.init()
    fake.emit('deleted', { text: 'Deleted Login', ids: ['r:A'] })

    // Act
    await vi.advanceTimersByTimeAsync(7999)
    const before = ui.toasts.length
    await vi.advanceTimersByTimeAsync(1)

    // Assert
    expect(before).toBe(1)
    expect(ui.toasts).toEqual([])
  })

  it('should show a notice with its level', async () => {
    // Arrange
    const { app, ui } = await freshWindow()
    quietStart()
    await app.init()

    // Act
    fake.emit('notice', { text: 'Imported 3 requests', level: 'info' })

    // Assert
    expect(ui.toasts.map((t) => [t.text, t.level])).toEqual([['Imported 3 requests', 'info']])
  })
})

describe('the vault passphrase question', () => {
  it('should not open the dialog again while it shows, since Go repeats the question every two seconds', async () => {
    // Arrange
    const { app, ui } = await freshWindow()
    quietStart()
    await app.init()

    // Act
    fake.emit('passphrase', 'unlock')
    const shown = ui.dialog
    fake.emit('passphrase', 'unlock')

    // Assert
    expect(shown).toMatchObject({ kind: 'prompt', key: 'passphrase', title: 'Unlock the vault' })
    expect(ui.dialog).toBe(shown)
  })

  it('should tell Go the question was cancelled and say the secrets stay locked', async () => {
    // Arrange
    const { app, ui } = await freshWindow()
    quietStart()
    await app.init()
    fake.emit('passphrase', 'unlock')

    // Act
    ui.dismiss()

    // Assert
    expect(fake.called('PassphraseService.Cancel')).toBe(true)
    expect(ui.toasts[0]?.text).toContain('Secrets stay locked')
  })

  it('should ask for a new passphrase twice and ask again, with the reason, when the two differ', async () => {
    // Arrange
    const { app, ui } = await freshWindow()
    quietStart()
    await app.init()
    fake.emit('passphrase', 'create')
    const first = ui.take()
    if (first?.kind !== 'prompt') throw new Error('no prompt')
    first.done('alpha', '', '')
    const second = ui.take()
    if (second?.kind !== 'prompt') throw new Error('no second prompt')

    // Act
    second.done('beta', '', '')

    // Assert
    expect(second.title).toBe('Repeat the passphrase')
    expect(fake.called('PassphraseService.Answer')).toBe(false)
    expect(ui.dialog).toMatchObject({ title: 'Create the vault passphrase' })
    expect((ui.dialog as { label: string }).label).toContain('The two passphrases were not the same')
  })

  it('should hand a matching new passphrase to Go', async () => {
    // Arrange
    const { app, ui } = await freshWindow()
    quietStart()
    await app.init()
    fake.emit('passphrase', 'create')
    const first = ui.take()
    if (first?.kind !== 'prompt') throw new Error('no prompt')
    first.done('alpha', '', '')
    const second = ui.take()
    if (second?.kind !== 'prompt') throw new Error('no second prompt')

    // Act
    second.done('alpha', '', '')

    // Assert
    expect(fake.callsTo('PassphraseService.Answer')).toEqual([['alpha']])
  })
})

describe('quitting with unsaved work', () => {
  it('should tell Go this page is alive and offer to keep the work as a draft', async () => {
    // Arrange
    const { app, ui } = await freshWindow()
    quietStart()
    await app.init()

    // Act
    fake.emit('quit-requested', { environments: 1 })
    const dialog = ui.dialog
    if (dialog?.kind !== 'unsaved') throw new Error('no unsaved dialog')
    dialog.save()
    dialog.discard()

    // Assert
    expect(fake.emitted).toEqual([{ name: 'quit-ack', data: undefined }])
    expect(dialog.text).toContain('Changes to environments cannot be kept')
    expect(fake.called('SystemService.QuitKeeping')).toBe(true)
    expect(fake.called('SystemService.Quit')).toBe(true)
  })
})

describe('Find anything and the command palette', () => {
  it('should open Find anything with Cmd/Ctrl+K, close it with the same key, and leave the sidebar field to its own command', async () => {
    // Before: Cmd/Ctrl+K only moved the cursor into the sidebar's filter field.
    // Arrange
    const { app, on } = await freshWindow()
    const jumped = vi.fn()
    const off = on('jump', jumped)

    // Act
    app.onMenu('jump')
    const opened = [app.paletteOpen, app.findMode, jumped.mock.calls.length]
    app.onMenu('jump')
    const closed = [app.paletteOpen, app.findMode]
    app.onMenu('filter-sidebar')

    // Assert
    expect(opened).toEqual([true, true, 0])
    expect(closed).toEqual([false, false])
    expect(jumped).toHaveBeenCalledTimes(1)
    off()
  })

  it('should switch between Find anything and the commands without closing, and open the commands plain after a find was closed', async () => {
    // Arrange
    const { app } = await freshWindow()
    app.onMenu('jump')

    // Act
    app.onMenu('palette')
    const switched = [app.paletteOpen, app.findMode]
    app.onMenu('jump')
    const back = [app.paletteOpen, app.findMode]
    app.paletteOpen = false // Escape
    app.onMenu('palette')

    // Assert
    expect(switched).toEqual([true, false])
    expect(back).toEqual([true, true])
    expect([app.paletteOpen, app.findMode]).toEqual([true, false])
  })
})

describe('the trash rules', () => {
  const rules = (over: string) => ({ groups: [{ name: 'Appearance', fields: [{ name: 'ui.drafts_trash_over', kind: 'int', value: over, description: '', source: 'default', userSet: false }] }], appearance: { theme: 'dark', accent: '', sendButton: 'orange', density: '', hideSensitive: false } }) as never

  it('should sweep again when a trash setting changes, not at the next half hour, and not for other changes', async () => {
    // Before: a changed rule only applied at the next half-hourly pass.
    const { app } = await freshWindow()
    quietStart()
    await app.init()
    const start = fake.callsTo('TrashService.Sweep').length
    await vi.advanceTimersByTimeAsync(0) // the first pass ends

    app.noteTrashRules(rules('20')) // the first view only records the values
    const afterFirst = fake.callsTo('TrashService.Sweep').length
    app.noteTrashRules(rules('20'))
    const afterSame = fake.callsTo('TrashService.Sweep').length
    app.noteTrashRules(rules('5'))
    await vi.advanceTimersByTimeAsync(0)

    expect([start, afterFirst, afterSame]).toEqual([1, 1, 1])
    expect(fake.callsTo('TrashService.Sweep').length).toBe(2)
    const src = (await import('./app.svelte?raw')).default as string
    expect(src).toContain('this.noteTrashRules(v)') // applySettings, the one place every settings view goes through
  })
})

// Before: closing the Record tab while a recording waited for review left the recording in Go, so the tab opened again on
// the same review, and an empty one could only be left by restarting Flowi.
describe('closing the Record tab', () => {
  async function openReview(requests: number) {
    const w = await freshWindow()
    quietStart()
    await w.app.init()
    w.app.tabs = []
    w.app.openScreen('screen:record', 'Record')
    fake.emit('recorder', { state: 'review', addr: '', paused: false, counts: { calls: requests, requests, known: 0, ignored: 0, unsupported: 0, failed: 0, secrets: 0, dropped: 0 } })
    return w
  }

  it('should throw away a recording with nothing in it and close at once', async () => {
    const { app, ui } = await openReview(0)

    await app.requestClose('screen:record')

    expect(fake.called('RecorderService.Discard')).toBe(true)
    expect(ui.dialog).toBeNull()
    expect(app.tabs).toEqual([])
  })

  it('should ask before throwing away requests that were not kept, and keep the tab until the answer', async () => {
    const { app, ui } = await openReview(3)

    await app.requestClose('screen:record')
    const asked = ui.dialog
    const stillOpen = app.tabs.map((t) => t.node)
    if (asked?.kind !== 'confirm') throw new Error('no confirm dialog')
    await asked.done()

    expect(asked.title).toBe('Discard this recording?')
    expect(stillOpen).toEqual(['screen:record'])
    expect(fake.called('RecorderService.Discard')).toBe(true)
    expect(app.tabs).toEqual([])
  })

  it('should close without discarding while a recording runs, which goes on under the bar', async () => {
    const { app } = await openReview(0)
    fake.emit('recorder', { state: 'recording', addr: '127.0.0.1:8787', paused: false, counts: { calls: 2, requests: 1, known: 0, ignored: 0, unsupported: 0, failed: 0, secrets: 0, dropped: 0 } })

    await app.requestClose('screen:record')

    expect(fake.called('RecorderService.Discard')).toBe(false)
    expect(app.tabs).toEqual([])
  })
})
