import { describe, expect, it } from 'vitest'
import app from '../../App.svelte?raw'
import tree from '../../components/shell/TreeItem.svelte?raw'
import copyButton from '../../components/ui/CopyButton.svelte?raw'
import editor from '../../components/request/RequestEditor.svelte?raw'
import clip from '$lib/ui/clip?raw'
import toasts from '../../components/display/Toasts.svelte?raw'
import runsTab from '../../components/run/RunsTab.svelte?raw'
import schedules from '../../components/screens/SchedulesScreen.svelte?raw'
import runDock from '../../components/run/RunDock.svelte?raw'
import outputDock from '../../components/step/OutputDock.svelte?raw'
import changes from '../../components/screens/ChangesScreen.svelte?raw'
import secrets from '../../components/screens/SecretsScreen.svelte?raw'
import envManage from '../../components/screens/EnvManageScreen.svelte?raw'
import envCompare from '../../components/screens/EnvCompareScreen.svelte?raw'
import responsePane from '../../components/response/ResponsePane.svelte?raw'
import skeleton from '../../components/display/Skeleton.svelte?raw'
import status from '../../components/display/Status.svelte?raw'
import stepCard from '../../components/flow/StepCard.svelte?raw'
import stepsPanel from '../../components/flow/StepsPanel.svelte?raw'
import runTimeline from '../../components/run/RunTimeline.svelte?raw'
import motion from '$lib/ui/motion?raw'
import modal from '../../components/ui/Modal.svelte?raw'
import resultsPanel from '../../components/response/ResultsPanel.svelte?raw'
import footerPanel from '../../components/shell/Footer.svelte?raw'
import home from '../../components/screens/HomeScreen.svelte?raw'
import jsonNode from '../../components/code/JsonNode.svelte?raw'
import activityList from '../../components/shell/ActivityList.svelte?raw'
// @ts-ignore
const { readFileSync } = (await import('node:fs')) as { readFileSync: (url: URL, enc: string) => string }
const sheet = readFileSync(new URL('../../app.css', import.meta.url), 'utf8')

// "Motion and feel": the tab strip, the tree, the Copy buttons, the Send button and the live dot all run on the one
// motion system of app.css (--t-* and --ease-*), whose reduced-motion rule is what keeps them still. These tests keep
// a new animation from stepping outside it.
const style = (text: string) => /<style[^>]*>([\s\S]*?)<\/style>/.exec(text)?.[1] ?? ''
const reduced = sheet.slice(sheet.indexOf('@media (prefers-reduced-motion: reduce)'))

describe('the motion system', () => {
  it('has the two new curves beside the old ones, in app.css and nowhere else', () => {
    expect(sheet).toMatch(/--ease-inout:\s*cubic-bezier\(/)
    expect(sheet).toMatch(/--ease-pop:\s*cubic-bezier\(/)
    // One set of durations, not a second one: the mockup's own --m-* tokens were not copied over, its --m-wash became --t-wash.
    expect(sheet.match(/--t-(?:fast|base|slow):\s*[1-9]\d*ms/g)).toHaveLength(3)
    expect(sheet).not.toMatch(/--m-(?:fast|base|slow|wash)/)
    // Before: --t-wash was deliberately not a token ("nothing lingers"); the mockup's status changes, new rows, toasts and
    // skeletons need a tint that fades back over 1.6 s, a ring of 0.9 s, a shimmer of 1.2 s and a stagger of 25 ms.
    expect(sheet).toMatch(/--t-wash:\s*1600ms/)
    expect(sheet).toMatch(/--t-ping:\s*900ms/)
    expect(sheet).toMatch(/--t-shimmer:\s*1200ms/)
    expect(sheet).toMatch(/--t-stagger:\s*25ms/)
  })

  it('zeroes the speeds and runs every keyframe once and at once under reduced motion, which covers the new animations', () => {
    // every duration token goes to zero, the new long ones (wash, ping, shimmer, stagger) with the three speeds
    expect(reduced).toMatch(/:root \{ --t-fast: 0ms; --t-base: 0ms; --t-slow: 0ms; --t-wash: 0ms; --t-ping: 0ms; --t-shimmer: 0ms; --t-stagger: 0ms; \}/)
    expect(reduced).toMatch(/\*, \*::before, \*::after \{ animation-duration: 0\.01ms !important; animation-iteration-count: 1 !important; animation-delay: 0s !important; \}/)
  })

  it('does the same when animations are turned off in Settings', () => {
    expect(sheet).toContain(":root[data-animations='off'] { --t-fast: 0ms; --t-base: 0ms; --t-slow: 0ms; --t-wash: 0ms; --t-ping: 0ms; --t-shimmer: 0ms; --t-stagger: 0ms; }")
    expect(sheet).toMatch(/\[data-animations='off'\] \*::after \{\s*animation-duration: 0\.01ms !important; animation-iteration-count: 1 !important;/)
  })

  it('has no millisecond or second literal in the new motion except the looping pulse of the live dot', () => {
    // the tree's kidsopen, the copy swap and the Send fade; the tab's own transition is the background
    const lines = [
      ...style(tree).split('\n').filter((l) => l.includes('kidsopen')),
      ...style(copyButton).split('\n'),
      ...style(editor).split('\n').filter((l) => l.includes('.send .main::before')),
      ...style(app).split('\n').filter((l) => l.includes('transition:') || l.includes('livepulse')),
    ]
    const literal = lines.filter((l) => /(?:animation|transition)[^;]*\d+m?s\b/.test(l.replace(/var\([^)]*\)/g, '')))

    expect(literal.map((l) => l.trim())).toEqual([expect.stringContaining('animation: livepulse 1.8s')])
  })
})

describe('tabs', () => {
  it('open and close with the room transition, quietly while a session is being restored', () => {
    expect(app).toContain('in:room={{ quiet: !app.restored }}')
    expect(app).toContain('out:room')
    expect(app).toContain("import { drawer, room } from '$lib/ui/motion'")
  })
})

describe('the sidebar', () => {
  it('slides in from the left edge when it is unfolded, and back off it when it is folded', () => {
    // Before: folding was at once, and the sidebar seemed to vanish when opening a flow folded it.
    expect(app).toContain('<div class="side" in:drawer out:tuck>')
    // Folding, it moves over the work, which is not laid out again on every frame.
    expect(fnBody('tuck')).toContain('position: absolute')
    expect(fnBody('tuck')).toContain("tokenMs('--t-slow')")
    expect(fnBody('drawer')).toContain("tokenMs('--t-slow')")
    // Its margin moves, not its width: the contents are not laid out again on the way.
    expect(fnBody('drawer')).toContain('margin-left: ${-width * u}px')
  })
})

describe('the live dot', () => {
  it('sits on the verb, so a connection opening moves nothing, and pulses only while it is live', () => {
    expect(app).toContain('tabLive(t.node, app.lives, app.flows)')
    expect(app).toContain('{#if live}<span class="livedot" aria-hidden="true"></span>{/if}')
    expect(style(app)).toMatch(/\.livedot \{[^}]*position: absolute/)
    // the halo moves with transform and opacity only
    expect(style(app)).toMatch(/@keyframes livepulse \{ from \{ transform: scale\(1\); opacity: 0\.6; \} to \{ transform: scale\(3\); opacity: 0; \} \}/)
  })
})

describe('trees', () => {
  it('draw the rows of a group in full while it unrolls, so WebKit does not skip them for good', () => {
    // Before: the rows of a group opened by hand kept content-visibility: auto while the grid row grew from 0fr;
    // WebKitGTK never painted them again and the tree showed an empty gap.
    expect(style(tree)).toContain('.leaf { content-visibility: auto;')
    expect(style(tree)).toContain('.kids.opening :global(.leaf) { content-visibility: visible; }')
  })

  it('unroll a group opened by hand, not one opened by a search or when the tree is built', () => {
    expect(tree).toContain('opening = !shown && (node.children?.length ?? 0) <= ANIMATED_KIDS')
    expect(tree).toContain('class:opening')
    // Before: the group opened over --t-base (180 ms) and all its rows arrived together; the mockup's tree takes 280 ms and the
    // children ease in 25 ms apart, each from 4 px to the left.
    expect(style(tree)).toContain('animation: kidsopen var(--t-slow) var(--ease-out)')
  })

  it('bring the first rows of a group in one after another, the last of them done when the group is', () => {
    expect(style(tree)).toContain('animation: kidin var(--t-base) var(--ease-out) both; animation-delay: calc(var(--i, 0) * var(--t-stagger))')
    expect(style(tree)).toMatch(/@keyframes kidin \{ from \{ opacity: 0; transform: translateX\(-4px\); \} \}/)
    expect(tree).toContain("style:--i={pos ? Math.min(pos - 1, STAGGERED - 1) : undefined}")
    // 4 steps of 25 ms + the 180 ms of a row = 280 ms, the group's own time: the group's animationend then ends them all
    expect(tree).toContain('const STAGGERED = 5')
  })

  it('turn the chevron over the base duration', () => {
    // Before: the twist took --t-fast (120 ms); the mockup's chevron turns with the rows' base time.
    expect(style(tree)).toContain('transition: transform var(--t-base) var(--ease-out); }\n  .twist.open')
  })
})

describe('copy in place', () => {
  it('says "Copied" on the button, tells a screen reader, and keeps the toast for a failure', () => {
    expect(copyButton).toContain("copy(text, what, '', true)")
    expect(clip).toContain('if (result.ok && inPlace) ui.said = message.text')
    expect(clip).toContain('else ui.toast(')
  })

  it('is used where a plain Copy button was', () => {
    // Before: the address was a permanent "SendsTo" row; it is the ResolvedAddress popover now.
    for (const name of ['request/ResolvedAddress', 'code/CliLine', 'env/VariableCard']) {
      const src = readFileSync(new URL(`../../components/${name}.svelte`, import.meta.url), 'utf8')
      expect(src, name).toContain('<CopyButton ')
    }
  })
})

describe('send', () => {
  it('crossfades Send into Cancel in place: one button, the red a layer that fades in', () => {
    // Before: Cancel was a new element that appeared at once, because a gradient and a new element cannot transition.
    expect(editor).not.toContain('sendswap')
    expect(editor.match(/<button class="act main[ "]/g)).toHaveLength(1)
    expect(style(editor)).toContain('transition: opacity var(--t-fast) var(--ease-out)')
    expect(style(editor)).toContain('.send.cancel .main::before { opacity: 1; }')
  })
})

// The second part of "Motion and feel": a status that changes, rows coming and going, toasts, docks opening, what is
// shown while content is on its way, and a group of the tree closing. All of it runs on the same tokens.
const fnBody = (name: string) => {
  const from = motion.indexOf(`export function ${name}(`)
  return motion.slice(from, motion.indexOf('\n}\n', from))
}
const declarations = (text: string) => style(text).split('\n').filter((l) => /(?:animation|transition)\s*:/.test(l))
const literal = (lines: string[]) => lines.filter((l) => /(?:animation|transition)[^;]*\d+m?s\b/.test(l.replace(/var\([^)]*\)/g, '')))

describe('no new literal durations', () => {
  it('in the CSS of the status colours, the skeleton and the opening panel', () => {
    // the step card's ports keep an older 0.15s fade of their own, which this work did not add: only its band is looked at
    const lines = [status, stepsPanel, runTimeline, skeleton, changes, tree].flatMap(declarations).concat(declarations(stepCard).filter((l) => l.includes('.band')))

    expect(literal(lines).map((l) => l.trim())).toEqual([])
    expect(lines.length).toBeGreaterThan(8)
  })

  it('in the transitions of motion.ts: each reads its duration from a token, or is 0', () => {
    for (const name of ['row', 'dock', 'fold']) {
      const body = fnBody(name)

      // Before: `duration:` was the property; `row` now holds it in a const so that it can leave out its css at 0 ms (a fake DOM, or reduced motion, has no animation to cancel).
      expect(body, name).toMatch(/(?:duration|const duration =) ?:? ?params\.quiet \? 0 : tokenMs\('--t-(?:fast|base|slow)'\)/)
      expect(body, name).toContain("tokenEase('--ease-")
      expect(body, name).not.toMatch(/duration:\s*\d*[1-9]/)
    }
  })

  it('and the skeleton shimmers on a layer of its own, by transform, and shows itself after a short wait', () => {
    // Before: "only live things loop", so the skeleton held still and a long wait looked frozen; the mockup's bars shimmer.
    // Under reduced motion app.css runs every keyframe once and at once, so the light is never seen to move.
    expect(declarations(skeleton)).toEqual([
      expect.stringContaining('animation: skeletonin var(--t-base) var(--ease-out) var(--t-slow) both'),
      expect.stringContaining('animation: shimmer var(--t-shimmer) linear infinite'),
    ])
    expect(style(skeleton)).toContain('@keyframes shimmer { to { transform: translateX(100%); } }')
    expect(style(skeleton)).not.toContain('background-position')
  })
})

describe('a status that changes', () => {
  it('recolours over the base duration in the pill, the step card, the step list, the timeline and the tree', () => {
    const colour = 'var(--t-base) var(--ease-out)'

    expect(style(status)).toContain(`transition: background-color ${colour}, color ${colour}`)
    expect(style(stepCard)).toContain(`.band { fill: var(--raised); pointer-events: none; transition: fill ${colour}; }`)
    expect(style(stepsPanel)).toContain(`transition: color ${colour}`)
    expect(style(stepsPanel)).toContain(`transition: background-color ${colour}`)
    expect(style(runTimeline)).toContain(`transition: background-color ${colour}`)
    expect(style(tree)).toContain(`margin-left: var(--sp-1); transition: color ${colour}`)
  })
})

describe('rows coming and going', () => {
  it('ease a saved run in and out, not the list read when the tab opens', () => {
    expect(runsTab).toContain('{#each shownRuns as r, i (r.id)}')
    expect(runsTab).toContain('in:row={{ quiet: seen !== view.node }} out:row')
    expect(runsTab).toContain("import { arrived, row } from '$lib/ui/motion'")
    // Before: a new run opened its place and nothing else; the mockup also washes it in the accent for a moment.
    expect(runsTab).toContain('use:arrived={{ quiet: seen !== view.node }}')
    expect(schedules).toContain('use:washed={{ quiet: !settled }}')
  })

  it('ease a schedule in and out, not the first answer, and hold a skeleton rather than a false "No schedules yet"', () => {
    expect(schedules).toContain('in:row={{ quiet: !settled }} out:row')
    expect(schedules).toContain('{#if arrived}')
    expect(schedules).toContain('<Skeleton rows={3} label="Reading the schedules" />')
  })

  it('close the padding and borders with the height, so a row does not stop short and jump', () => {
    const body = fnBody('row')

    for (const part of ['padding-top', 'padding-bottom', 'border-top-width', 'border-bottom-width', 'opacity']) expect(body).toContain(part)
  })
})

describe('toasts', () => {
  it('rise in on the slow token (the first pass) and leave sideways while the others close the gap, with the pause on pointer and focus kept', () => {
    expect(style(toasts)).toContain('animation: rise var(--t-slow) var(--ease-out)')
    expect(toasts).toContain('out:row={{ gap: 8, slide: 16 }}')
    expect(toasts).toContain('onpointerenter={() => ui.pause(t.id)}')
    expect(toasts).toContain('onfocusin={() => ui.pause(t.id)}')
    expect(style(toasts)).toContain('gap: var(--sp-2)')
  })
})

describe('docks opening', () => {
  // Before: the run inspector had its own `in:dock` over the canvas; the footer panel (run inspector, results, Activity…) has it now.
  it('rise in when they are opened, and go at once: the footer panel, and the box under a step', () => {
    expect(footerPanel).toContain('<div class="panel" in:dock>')
    expect(runDock).not.toContain('in:dock')
    expect(outputDock).toContain('<div class="shell" in:rise>')
    expect(footerPanel).not.toContain('out:dock')
    expect(outputDock).not.toContain('out:rise')
  })

  it('fade the file pane of the changes screen in each time another file is picked', () => {
    expect(changes).toContain('{#key key(cur)}')
    expect(changes).toContain('<div class="pane pop-in">')
  })
})

describe('waiting', () => {
  it('holds the shape of what is coming where a list or a panel loads, after a short wait and without a flash', () => {
    expect(skeleton).toContain('var(--t-slow) both')
    for (const [name, src] of [['RunsTab', runsTab], ['RunDock', runDock], ['ChangesScreen', changes], ['SchedulesScreen', schedules]] as const) {
      expect(src, name).toContain("import Skeleton from '../display/Skeleton.svelte'")
      expect(src, name).toContain('<Skeleton ')
    }
    // Before: the Runs tab said "No saved runs yet" until the saved runs had been read.
    expect(runsTab).toContain('{#if !app.history[view.node]}')
  })

  it('holds a skeleton on the secrets and environments screens until they are read, not a blank that pops in', () => {
    // Before: the three screens drew nothing while their first answer was on its way, then the whole list at once.
    for (const [name, src] of [['SecretsScreen', secrets], ['EnvManageScreen', envManage], ['EnvCompareScreen', envCompare]] as const) {
      expect(src, name).toContain("import Skeleton from '../display/Skeleton.svelte'")
      expect(src, name).toContain("{:else if load.status === 'loading'}")
      expect(src, name).toContain('<Skeleton ')
    }
  })

  it('uses the shared skeleton for the response on its way, with no shimmer of its own', () => {
    // Before: the response pane drew its own bars with a 1.3s linear loop and a hand-written reduced-motion rule.
    expect(responsePane).toContain("import Skeleton from '../display/Skeleton.svelte'")
    expect(responsePane).toContain('<Skeleton rows={5} label="Waiting for the response" />')
    expect(style(responsePane)).not.toContain('skelshim')
    expect(style(responsePane)).not.toContain('.skel ')
  })
})

describe('a group of the tree closing', () => {
  it('rolls up on the fast token for a group closed by hand, within the same size limit as the opening', () => {
    expect(tree).toContain('out:fold={{ quiet: !closing }}')
    expect(tree).toContain('closing = open && !query && (node.children?.length ?? 0) <= ANIMATED_KIDS')
    expect(fnBody('fold')).toContain("tokenMs('--t-fast')")
  })
})

// The third part of "Motion and feel": the rest of what the mockups show that was missing, all on the same tokens.
describe('a status change', () => {
  it('rings out once and tints its row in the new status colour, then fades back', () => {
    // Before: a status only recoloured over --t-base; a failure that came while looking elsewhere was easy to miss.
    expect(sheet).toMatch(/@keyframes wash \{ 0%, 35% \{ background-color: var\(--wash/)
    expect(sheet).toMatch(/@keyframes ping \{ from \{ opacity: \.9; transform: scale\(1\); \} to \{ opacity: 0; transform: scale\(3\); \} \}/)
    expect(sheet).toContain('[data-changed] { animation: wash var(--t-wash) var(--ease-out); }')
    expect(sheet).toContain('[data-changed] .pingmark::after { animation: ping var(--t-ping) var(--ease-out); }')
    expect(sheet).toContain("[data-changed='bad'] { --wash: var(--fail-t); }")
  })

  it('is on the step list and the tree row, and the action only marks a row whose status changes', () => {
    expect(stepsPanel).toContain('<li use:changed={r.status}')
    expect(stepsPanel).toContain('class="mark pingmark {r.status}"')
    expect(tree).toContain('use:changed={result}')
    expect(tree).toContain('class="result pingmark {result}"')
    expect(fnBody('changed')).toContain('if (next === last) return')
  })

  it('washes the rows of the Activity list that come while it is open, and not the ones it opened with', () => {
    expect(activityList).toContain('in:row={{ quiet: !life.open }} out:row use:arrived={{ quiet: !life.open }}')
    expect(activityList.match(/use:arrived/g)).toHaveLength(3)
  })

  it('washes the marks of a diff over the wash token, which the response pane waits for', () => {
    expect(style(jsonNode)).toContain('markwash var(--t-wash) var(--ease-out)')
  })
})

describe('toasts drain', () => {
  it('draw a line along the foot that shrinks over the time the toast stays, wait while it is held, and start again when it is let go', () => {
    // Before: a toast gave no sign of how long it would stay; the mockup's hairline shrinks over its life.
    expect(style(toasts)).toContain('@keyframes drain { to { transform: scaleX(0); } }')
    expect(style(toasts)).toContain('animation: drain var(--life, 4000ms) linear forwards')
    expect(style(toasts)).toContain('.toast:hover .drain, .toast:focus-within .drain { animation-play-state: paused; }')
    expect(toasts).toContain('style:--life="{left(t.id, t.life)}ms"')
    expect(toasts).toContain('Math.min(life ?? 4000, 4000)')
    expect(readFileSync(new URL('../../lib/app/ui.svelte.ts', import.meta.url), 'utf8')).toContain('{ ...t, life }')
  })

  it('rise from 8 px at 98%, as the mockup does', () => {
    expect(style(toasts)).toContain('@keyframes rise { from { opacity: 0; transform: translateY(8px) scale(.98); } }')
  })
})

describe('docks and drawers', () => {
  it('slide the footer panel (the run inspector and results with it) in whole over the slow duration', () => {
    expect(fnBody('dock')).toContain("tokenMs('--t-slow')")
    expect(fnBody('dock')).toContain('translateY(${u * 100}%)')
  })

  // Before: the result lane was a drawer that came up from behind its strip (sheet) over the response; it is a tab of the footer now.
  it('bring what is in the inspector and in results in a beat after the panel has risen', () => {
    expect(style(runDock)).toContain('.callout, .split, .note { animation: dockin var(--t-base) var(--ease-out) var(--t-fast) backwards; }')
    expect(style(resultsPanel)).toContain('animation: resin var(--t-base) var(--ease-out) var(--t-fast) backwards')
    expect(resultsPanel).not.toContain('transition:sheet')
  })

  it('keep the sheet, which puts a drawer back quicker than it came, for a drawer that floats over a pane', () => {
    expect(fnBody('sheet')).toContain("tokenMs(leaving ? '--t-fast' : '--t-slow')")
    expect(fnBody('sheet')).toContain('clip-path')
  })
})

describe('dialogs', () => {
  it('fade the layer in and raise the box from 98% on opening, and fade it out quicker on closing', () => {
    // Before: a dialog and its layer appeared and vanished in one frame (only a popover had an animation).
    expect(style(modal)).toContain('animation: scrimin var(--t-base) var(--ease-out)')
    expect(style(modal)).toContain('animation: dialogin var(--t-base) var(--ease-out)')
    expect(style(modal)).toContain('@keyframes dialogin { from { opacity: 0; transform: translateY(5px) scale(.98); } }')
    expect(modal).toContain('out:veil|global')
    expect(modal).toContain('out:pop|global')
    expect(fnBody('pop')).toContain("tokenMs('--t-fast')")
  })
})

describe('the cards of the home page', () => {
  it('arrive one after another over the stagger token', () => {
    expect(home).toContain('style:--i={Math.min(i, 6)}')
    expect(style(home)).toContain('animation-delay: calc(var(--i, 0) * var(--t-stagger)); animation-fill-mode: backwards;')
  })
})

// Before: the press put the class "ring" on a clicked button, which the tool pages style as a donut chart (toolkit.css):
// the button turned into the chart's grey, with its centre disc as a filled oval over the label.
describe('the class names the press of a key puts on a button', () => {
  const press = readFileSync(new URL('../ui/press.ts', import.meta.url), 'utf8')
  const styles = import.meta.glob(['../../*.css', '../../**/*.svelte'], { query: '?raw', import: 'default', eager: true }) as Record<string, string>

  it('are styled by nothing but the key', () => {
    const names = [...new Set([...press.matchAll(/classList\.add\('([^']+)'\)/g)].map((m) => m[1]))]
    const clashes: string[] = []
    for (const [file, text] of Object.entries(styles)) {
      const css = file.endsWith('.css') ? readFileSync(new URL(file, import.meta.url), 'utf8') : (text.match(/<style[^>]*>[\s\S]*<\/style>/)?.[0] ?? '')
      for (const name of names) {
        for (const [selector] of css.matchAll(new RegExp(`[^{};]*\\.${name}(?![\\w-])[^{};]*\\{`, 'g'))) {
          if (!selector.includes('button.key')) clashes.push(`${file}: ${selector.trim()}`)
        }
      }
    }

    expect(clashes).toEqual([])
    // what was looked at: both names, and the stylesheet the clash was in
    expect(names).toEqual(['key-down', 'key-ring'])
    expect(Object.keys(styles).some((f) => f.endsWith('toolkit.css'))).toBe(true)
  })
})
