import { describe, expect, it } from 'vitest'

describe('the chain builder is reachable where a value is missing', () => {
  // Before: a request that needed an order id or a token showed what was missing and nothing that could get it.
  it('should open from the missing-values bar, the request menu and the tree menu, and be mounted with the other dialogs', async () => {
    const bar = (await import('../../components/env/MissingBar.svelte?raw')).default as string
    const editor = (await import('../../components/request/RequestEditor.svelte?raw')).default as string
    const menus = (await import('$lib/menu/menus?raw')).default as string
    const overlays = (await import('../../components/overlays/Overlays.svelte?raw')).default as string

    expect(bar).toContain('buildChain(reach')
    expect(bar).toContain('v.name && !v.secret')
    expect(editor).toContain("label: 'Build a flow that reaches this request…'")
    expect(menus).toContain("label: 'Build a flow that reaches this request…'")
    // Before: imported with the window's first code; it is fetched when the dialog first opens.
    expect(overlays).toContain("import('../flow/ChainDialog.svelte')")
    expect(overlays).toContain('<m.default ask={ui.chain} />')
  })

  it('should ask Go again after every choice and create through the one writer, never decide a source itself', async () => {
    const dialog = (await import('../../components/flow/ChainDialog.svelte?raw')).default as string

    expect(dialog).toContain('CollectionService.PlanChain(')
    expect(dialog).toContain('CollectionService.CreateChain(')
    expect(dialog).toContain('void refresh()')
    expect(dialog).toContain('if (mine !== latest) return')
  })
})

describe('trying the draft chain from the dialog', () => {
  const source = async () => (await import('../../components/flow/ChainDialog.svelte?raw')).default as string
  const style = (text: string) => /<style[^>]*>([\s\S]*?)<\/style>/.exec(text)?.[1] ?? ''

  // Before: the only way to see whether a mapping worked was to create the flow, open it and run it.
  it('should run the draft through Go, with the environment chosen, and stop it through the existing cancel path', async () => {
    const dialog = await source()

    expect(dialog).toContain('CollectionService.TryChain(ask.collection, goal, choices(), tryEnv, confirmed)')
    expect(dialog).toContain('CollectionService.CancelTryChain(ask.collection, goal)')
    expect(dialog).toContain('>Try it</Button>')
    expect(dialog).toContain("onEvent('chaintry'")
  })

  it('should ask first in a protected environment, with the lines of the writing steps, as a flow\'s run does', async () => {
    const dialog = await source()
    const at = dialog.indexOf('async function tryIt(')
    const body = dialog.slice(at, dialog.indexOf('async function runTry(', at))

    expect(body).toContain('runNeedsConfirm(tryEnv, app.tree?.protected ?? [])')
    expect(body).toContain('CollectionService.TryChainWrites(')
    expect(body).toContain('if (lines.length) text = writesQuestion(tryEnv, lines)')
    expect(body).toMatch(/catch \{\s*text = writesUnknownQuestion\(tryEnv\)/)
    expect(body).toContain('void runTry(true)')
  })

  it('should drop an answer once a choice has changed, stop a try that is still going when the dialog closes, and keep Create out of its way', async () => {
    const dialog = await source()

    expect(dialog).toContain('tried.sig === sig')
    expect(dialog).toContain('if (trying) void CollectionService.CancelTryChain(')
    expect(dialog).toContain('disabled={!canCreate(plan) || trying}')
  })

  // Before: the confirm shared the dialog's layer and was mounted first, so on a protected environment it opened behind the chain dialog.
  it('should show the shared confirm above the dialog it was asked from', async () => {
    const overlays = (await import('../../components/overlays/Overlays.svelte?raw')).default as string

    expect(overlays).toMatch(/<Modal title=\{ui\.dialog\.title\} width=\{400\} layer="above"/)
  })

  it('should offer the cleanup of a stopped try through Go, asking first in a protected environment about the cleanup writes only', async () => {
    const dialog = (await import('../../components/flow/ChainDialog.svelte?raw')).default as string
    const at = dialog.indexOf('async function cleanUp(')
    const body = dialog.slice(at, dialog.indexOf('async function runCleanUp(', at))

    expect(dialog).toContain('{#if canCleanUp(answer)}')
    expect(dialog).toContain('CollectionService.RunChainCleanup(ask.collection, goal, choices(), env, confirmed)')
    expect(body).toContain('runNeedsConfirm(')
    expect(body).toContain('CollectionService.TryChainCleanupWrites(')
    expect(body).toContain('ui.confirm(')
  })

  it('should add no motion of its own: no keyframes,no spinner, no time written in the dialog\'s styles, and the one-shot pop-in for the answer', async () => {
    const dialog = await source()

    expect(style(dialog)).not.toMatch(/@keyframes|animation|transition|\d(?:ms|s)\b/)
    expect(dialog).toContain('class="callout pop-in"')
    expect(dialog).not.toContain('loading={trying}')
  })
})


describe('the chain builder without a missing value', () => {
  // Before: a request that needs something created first (a list needs items) had no variable to start the builder from.
  it('should be offered on the request itself, in its collection row menu and in the command palette', async () => {
    const editor = (await import('../../components/request/RequestEditor.svelte?raw')).default as string
    const menus = (await import('$lib/menu/menus?raw')).default as string
    const app = (await import('$lib/app/app.svelte?raw')).default as string
    const commands = (await import('$lib/menu/commands?raw')).default as string

    expect(editor).toContain('label="Build a flow that reaches this request…"')
    expect(menus).toContain("label: 'Build a flow that reaches a request…'")
    expect(app).toContain("action === 'build-flow'")
    expect(commands).toContain("act('build-flow', 'Build a flow that reaches a request…'")
  })

  it('should let the dialog choose the request to reach, and send the related requests the person adds', async () => {
    const dialog = (await import('../../components/flow/ChainDialog.svelte?raw')).default as string

    expect(dialog).toContain('label="Request to reach"')
    expect(dialog).toContain('extras: $state.snapshot(extras)')
    expect(dialog).toContain('aria-label="Requests named like this one"')
    expect(dialog).toContain('toggleExtra(r.request, on)')
  })

  // Before: the builder could not say which field of a request never sent holds a value, and changed requests nowhere.
  it('should offer to send an unseen source through Go, and show what Create changes before it does', async () => {
    const dialog = (await import('../../components/flow/ChainDialog.svelte?raw')).default as string

    expect(dialog).toContain('CollectionService.ChainGoals(ask.collection)')
    expect(dialog).toContain('CollectionService.LookChain(ask.collection, goal, path, choices(), tryEnv, confirmed)')
    expect(dialog).toContain('CollectionService.LookChainWrites(')
    expect(dialog).toContain('{#each plan.edits as e (e.request)}')
  })
})
