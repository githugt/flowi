import { describe, expect, it } from 'vitest'
import pane from '../../components/response/ResponsePane.svelte?raw'
import node from '../../components/code/JsonNode.svelte?raw'
import line from '../../components/request/SendLine.svelte?raw'
import editor from '../../components/request/RequestEditor.svelte?raw'

// "Send, then see what changed": how the pieces are joined. The rules themselves are tested where they live
// (baseline, diffmarks, ignorepaths, sendline); these keep the joins from coming apart.
const style = (text: string) => /<style[^>]*>([\s\S]*?)<\/style>/.exec(text)?.[1] ?? ''

describe('the response pane marks a response against the last good one', () => {
  it('asks the comparison the Actions menu already has, for the baseline that skips errors', () => {
    // Before: the comparison was only on demand and took the send right before, an error included.
    expect(pane).toContain('RequestService.CompareIgnoring(node, id, ignore)')
    expect(pane).toContain('pickBaseline(exchanges, pickedBaseline || null)')
    expect(pane).toContain('isBaselineCode(r?.code)')
    expect(pane).toContain('buildMarks(diffed.diff, baselineAt)')
  })

  it('does not ask Go again for an event that changed nothing it uses', () => {
    // Before: Go sends a whole new view per event and an effect that read it asked again each time.
    expect(pane).toMatch(/const baselineId = \$derived\(baseline\?\.id\)/)
    expect(pane).toMatch(/const shown = shownId\s+const id = baselineId/)
    expect(pane).not.toMatch(/\$effect\(\(\) => \{[^}]*RequestService\.CompareWith\(view\./)
  })

  it('gives the tree the marks, the only-changes rows and the one-click ignore', () => {
    expect(pane).toContain('visible={treeVisible}')
    expect(pane).toContain('marks={treeMarks}')
    expect(pane).toContain('only={onlyShown}')
    expect(pane).toContain('onignore={diffOn ? ignoreNow : undefined}')
  })

  it('keeps only-changes with the rest of the pane state and falls back to the whole body when nothing changed', () => {
    expect(pane).toContain('respOnlyChanges: onlyChanges')
    expect(pane).toMatch(/onlyShown = \$derived\(diffOn && onlyChanges && !!marks && marks\.total > 0\)/)
  })

  it('draws the marks only when the person has switched the view on, and keeps the chip either way', () => {
    // Before: the marks, only-changes, compare menu and ignore were always on; there was no way to read a plain body.
    expect(pane).toContain("from '$lib/response/diffview.svelte'")
    expect(pane).toContain('const treeMarks = $derived(diffOn ? marks : null)')
    expect(pane).toMatch(/onlyShown = \$derived\(diffOn && onlyChanges/)
    expect(pane).toContain("onclick={showChanges}>{compact ? 'Changes' : 'Show changes'}</Button>")
    // from the pretty text it goes to the tree, where the marks are
    expect(pane).toMatch(/function showChanges\(\) \{\s*if \(tree && diffOn\) return setDiffView\(false\)\s*if \(!tree\) chosenFormat = 'tree'/)
    // Before: with only the headers changed, the button marked nothing on the body that was in front.
    expect(pane).toContain("if (marks && !marks.total && marks.headers) section = 'headers'")
    // the chip is outside the switch; the menus that only make sense with the view are inside it
    expect(pane).toMatch(/\{#if app\.advanced && tab === 'received' && marks\}\s*<span class="chg"/)
    expect(pane).toContain("{#if app.advanced && tab === 'received' && tree && diffOn && baselineChoices(exchanges).length}")
    expect(pane).toContain("{#if app.advanced && tab === 'received' && tree && diffOn && ignored.length}")
  })

  it('shows a skeleton while the send runs, and pops the status once on arrival', () => {
    // Before: the pane drew its own shimmering bars; it now holds the shared Skeleton, which waits a moment and does not loop.
    expect(pane).toContain('<Skeleton rows={5} label="Waiting for the response" />')
    expect(pane).not.toContain('skelshim')
    expect(pane).toContain('class:pop={settling}')
  })
})

describe('the tree draws the marks', () => {
  it('puts a symbol in the margin, a tint, what the value was, and the gone values in place', () => {
    expect(node).toContain('data-mark={mark?.kind}')
    expect(node).toContain('markSymbol[mark.kind]')
    expect(node).toContain('class="was"')
    expect(node).toContain('{#each gone as g (g.path)}')
  })

  it('opens a branch that holds a change, unless the person shut it', () => {
    expect(node).toContain('folds[path] ?? all ?? (deep || depth < 2 || inside > 0)')
  })
})

describe('the send line', () => {
  it('sits in the address bar, which holds it', () => {
    expect(editor).toContain('<SendLine ')
    expect(style(editor)).toMatch(/\.addr \{ position: relative;/)
  })

  it('is told the end of a send in the effect body, not in a cleanup', () => {
    // Before: the cleanup read the props from before the update that ended the send, so every send looked unanswered.
    expect(line).not.toMatch(/return \(\) => \{[^}]*untrack/)
    expect(line).toContain('const running = $derived(sending)')
  })
})

describe('the send line is a rainbow', () => {
  it('paints a spectrum of status tokens across the track, uncovers it with the fill, and slides it while sending', () => {
    // Before: the line was one colour (the accent, or one stage colour), so it read as a plain blue bar.
    const css = style(line)

    expect(css).toMatch(/--spectrum: [^;]*var\(--st-pink\)[^;]*var\(--st-teal\)[^;]*var\(--st-purple\)/)
    expect(css).toMatch(/linear-gradient\(90deg, var\(--spectrum\), var\(--spectrum\)\)/)
    expect(css).toContain('clip-path: inset(0 calc(100% - var(--fill)) 0 0')
    expect(css).toMatch(/animation: spectrum [\d.]+s linear infinite/)
    expect(css).not.toMatch(/background: var\(--accent\)/)
  })
})

describe('motion', () => {
  it('uses the motion tokens, so the reduced-motion rule of app.css reaches it', () => {
    // (the pane has older transitions of its own: only the status pop is looked at there)
    const popOnly = style(pane).split('\n').filter((l) => l.includes('statuspop')).join('\n')
    for (const css of [popOnly, style(node), style(line)]) {
      for (const m of css.matchAll(/(?:animation|transition)\s*:([^;}]+)/g)) {
        if (m[1].trim() === 'none') continue
        // The spectrum's slide is an ambient loop, not feedback: app.css clamps every keyframe animation under reduced motion.
        if (/\binfinite\b/.test(m[1])) continue
        expect(m[1], m[0]).toMatch(/var\(--t-(?:fast|base|slow)\)/)
      }
    }
    // Before: the pane's own skeleton looped with a reduced-motion rule of its own; the shared Skeleton has no loop, so there is nothing to switch off.
    expect(style(pane)).not.toContain('skelshim')
    expect(style(line)).toContain('prefers-reduced-motion: reduce')
  })

  it('keeps the feedback animations to 200 ms or less, and the arriving response as long as the mockup lets it settle', async () => {
    // @ts-ignore
    const { readFileSync } = (await import('node:fs')) as { readFileSync: (url: URL, enc: string) => string }
    const sheet = readFileSync(new URL('../../app.css', import.meta.url), 'utf8')
    const ms = (name: string) => Number(new RegExp(`--t-${name}:\\s*(\\d+)ms`).exec(sheet)?.[1])

    // The status pop and the wash of the marks use --t-base; the line's width uses --t-fast.
    expect(ms('base')).toBeLessThanOrEqual(200)
    expect(ms('fast')).toBeLessThanOrEqual(200)
    // Before: the pop and the wash both ran on --t-base (180 ms) and the marks looked flat beside the mockup, whose pop takes
    // the slow step and whose wash holds, then settles over 1.6 s: six slow steps, still tokens, still zero under reduced motion.
    // Before (this change): the 1.6 s was written as six --t-slow steps; it is now the one --t-wash token the other washes share.
    expect(style(pane)).toMatch(/animation: statuspop var\(--t-slow\)/)
    expect(style(node)).toMatch(/markwash var\(--t-wash\) var\(--ease-out\)/)
    expect(style(node)).toMatch(/animation: lnin var\(--t-slow\)/)
    expect(pane).toContain("tokenMs('--t-wash')")
  })
})
