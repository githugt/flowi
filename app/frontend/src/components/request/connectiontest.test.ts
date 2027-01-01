import { describe, expect, it } from 'vitest'

describe('Test connection on every kind of request', () => {
  it('should sit beside the address of every kind of request and call the bridge', async () => {
    // Before: no protocol had a "Test connection"; a wrong broker or DSN showed only after a full send or a 30 s timeout, and
    // an HTTP request, a gRPC call and a data file had none at all.
    const editor = (await import('./RequestEditor.svelte?raw')).default as string
    const button = (await import('./ConnectionTest.svelte?raw')).default as string

    expect(button).toContain('RequestService.TestConnection(node)')
    expect(button).toContain('aria-busy={info.busy || undefined}')
    expect(editor.match(/<ConnectionTest \{node\} info=\{view\.connection\} \{kind\} \/>/g)?.length).toBe(1)
    for (const kind of ["tools('http')", "tools('grpc')", "tools(fileSource ? 'file' : 'connect')", "tools('connect')"]) expect(editor).toContain(kind)
  })

  it('should sit inside the address field, at its right edge, with the other controls on the address', async () => {
    // Before: the icons were separate buttons after the address field, on the bar's own colour, and a hover only greyed them.
    const editor = (await import('./RequestEditor.svelte?raw')).default as string

    expect(editor.match(/<div class="addrfield">/g)?.length).toBe(4)
    expect(editor).toContain('.addrfield { flex: 1; min-width: 0; display: flex; align-items: center; background: var(--bg);')
    // Before: all four tinted in the accent colour on hover. Each has its own now, so they are told apart by more than the drawing.
    expect(editor).toContain('.tool :global(.iconbtn:hover:not(:disabled)) { color: var(--tone); background: var(--tone-t); }')
    for (const tone of ['t-info', 't-ok', 't-data', 't-warn']) expect(editor).toContain(`<span class="tool ${tone}">`)
  })

  it('should be an icon button named Check connection, like the rest of the toolbar', async () => {
    // Before: it was a text button, "Check connection", in a row of icons.
    const button = (await import('./ConnectionTest.svelte?raw')).default as string

    expect(button).toContain('<IconButton icon="pulse" label="Check connection"')
    expect(button).not.toContain('>Check connection</Button>')
  })

  it('should show the verdict by role status in the colours for ok and failed', async () => {
    const button = (await import('./ConnectionTest.svelte?raw')).default as string

    expect(button).toContain('role="status"')
    expect(button).toContain('var(--ok)')
    expect(button).toContain('var(--fail-text)')
  })

  it('should put the whole reason of a failure in the response pane, with a short status in the toolbar', async () => {
    // Before: the reason was one clipped red line in the toolbar, `Failed: connecting to kafka://localhost:9092:…`.
    const button = (await import('./ConnectionTest.svelte?raw')).default as string
    const pane = (await import('../response/ResponsePane.svelte?raw')).default as string
    const banner = (await import('../response/ConnectionFailed.svelte?raw')).default as string

    expect(button).toContain('connectionVerdict(info, kind)')
    expect(button).toContain('title={verdict.full}')
    expect(button).toContain('<span class="sr-only">{verdict.full}</span>')
    expect(pane).toContain("{#if testFailed && tab === 'received'}<ConnectionFailed node={view.node} info={testFailed} />{/if}")
    expect(banner).toContain('<Problem text={info.detail} />')
    expect(banner).not.toContain('role="alert"') // the toolbar's status is the live region
  })
})
