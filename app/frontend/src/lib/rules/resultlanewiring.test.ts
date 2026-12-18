import { describe, expect, it } from 'vitest'
import lane from '../../components/response/ResultsPanel.svelte?raw'
import footer from '../../components/shell/Footer.svelte?raw'
import panelTabs from '../../components/ui/PanelTabs.svelte?raw'
import pane from '../../components/response/ResponsePane.svelte?raw'
import editor from '../../components/request/RequestEditor.svelte?raw'
import outcomes from '../../components/request/OutcomesEditor.svelte?raw'
import tree from '../../components/code/JsonNode.svelte?raw'
import xmlTree from '../../components/code/XmlNode.svelte?raw'
import pick from '../../components/response/PickBar.svelte?raw'
import shared from '$lib/response/resulttry.svelte.ts?raw'

describe('the results in the footer', () => {
  it('asks Go to try the rules on the response on screen, and edits the same data as the sections do', () => {
    // Before: an extraction or an outcome rule was only tried by sending, and each lived in a tab away from the response.
    expect(shared).toContain('RequestService.TryResult(node)')
    expect(lane).toContain('trackResultTry(() => view)')
    expect(lane).toContain('RequestService.SetOutcomes(')
    expect(lane).toContain('RequestService.SetAssert(')
    expect(lane).toContain('<AssertCards')
    expect(lane).toContain("evaluate={(lines) => RequestService.EvalChecks(view.node, lines)}")
  })

  it('is drawn with the shared pieces: no button or select of its own, and no colour or size of its own', () => {
    expect(lane).not.toMatch(/<button\b/)
    expect(lane).not.toMatch(/<select\b/)
    expect(lane).not.toMatch(/#[0-9a-fA-F]{3,8}\b|rgba?\(/)
    expect(lane).not.toMatch(/font-size:\s*\d+px/)
  })

  it('keeps its motion short and on the tokens, which are instant under reduced motion', () => {
    // Before: the whole drawer faded in and rose 4 px on --t-base, and came up from behind its strip (motion.ts sheet). The footer panel
    // rises now (motion.ts dock) and only what is in the tab arrives a beat later.
    expect(lane).toMatch(/animation: resin var\(--t-base\) var\(--ease-out\) var\(--t-fast\) backwards/)
    expect(lane).toContain('prefers-reduced-motion: reduce')
    expect(lane).not.toContain('transition:sheet')
    expect(lane).not.toMatch(/\d+ms/)
  })

  it('is a panel of the footer that the response opens, and draws nothing of its own over the response', () => {
    // Before: ResponsePane drew `<ResultLane ... />` at the foot of the body of an HTTP request: a strip that opened a drawer over the response.
    expect(footer).toContain("{:else if open === 'results' && request}")
    expect(footer).toContain('<ResultsPanel view={request} />')
    expect(pane).not.toContain('<ResultLane')
    expect(pane).not.toContain('drawerH')
    expect(pane).not.toContain('laneOpen')
    expect(pane).toContain("toggleFooterTab('results')")
    expect(pane).toContain('resultsChip(resultTry(view.node))')
    expect(lane).not.toContain('pickedValue')
  })

  it('takes the actions on a clicked value to the line under that value, and adds no row for them', () => {
    // Before: a row of copy buttons above the tree (it moved the tree on every click) and a pick bar below it.
    expect(tree).toContain('{#if actions && selected === path}')
    expect(xmlTree).toContain('{#if actions && selected === path}')
    expect(pane).toContain('actions={pickActions}')
    expect(pane).toContain('<PickBar {view} {picked}')
    expect(pane).not.toContain('Extract as variable…')
    expect(pick).toContain('RequestService.SetAssert(view.node, [...checks, fromValue.line])')
    expect(pick).toContain('RequestService.SetOutcomes(view.node,')
    expect(pick).not.toMatch(/<button\b/)
  })

  it('shows what a check or an outcome written from the response did, in the footer', () => {
    expect(pane).toContain("onadded={(section) => { showResultsSection(view.node, section); openFooterTab('results') }}")
  })

  it('opens the Extract and Outcomes sections of the request from its links', () => {
    // Before: the lane was given `onsection` by the pane, which got it from the editor.
    expect(lane).toContain("app.onMenu('panel:Extract')")
    expect(lane).toContain("app.onMenu('panel:Outcomes')")
    expect(editor).not.toContain('onsection=')
  })

  it('asks once for the request and shares the answer with the editor sections and the tree', () => {
    // Before: only the lane asked, so the Extract and Outcomes tabs, where the rules are written, could not say what a rule did.
    expect(editor).toContain('trackResultTry(() => view)')
    expect(editor).toContain('live={view.kind === \'http\' ? resultTry(node) : null}')
    expect(editor).toContain('extractLive(resultTry(node), i, e.Name)')
    expect(outcomes).toContain('outcomeChip(live, i, name)')
    expect(pane).toContain('resultTry(view.node)?.reads')
  })

  it('routes an outcome from the panel with the menu, and says when it cannot', () => {
    expect(lane).toContain('RequestService.RouteChoices(view.node, outcome)')
    expect(lane).toContain('RequestService.RouteOutcome(view.node, outcome, c.flowNode, c.from, c.to)')
    expect(lane).toContain('refreshResultTry(view.node)')
    expect(lane).toContain('<Menu at={routeAt}')
    expect(lane).toContain('NO_ROUTE')
  })

  it('marks the values something reads in the tree, with a words for a screen reader', () => {
    expect(tree).toContain('readTitle(readers)')
    expect(tree).toContain('class="reads"')
    expect(tree).toContain("name=\"eye\"")
  })
})

describe('the response keeps the whole height of its pane', () => {
  const style = (text: string) => /<style[^>]*>([\s\S]*?)<\/style>/.exec(text)?.[1] ?? ''

  it('sizes the pane by its border box, so its bottom edge is the room it is given', () => {
    // Before: height 100% plus 24 px of padding made the pane 24 px too tall, and the lane at its foot ran over the footer.
    expect(style(pane)).toMatch(/\n\s*section \{ box-sizing: border-box; position: relative;/)
  })

  it('says on which response it tried the rules in a tooltip and a note, not in a line of its own under the chips', () => {
    // Before: the sentence wrapped under the chips at the foot of the pane and floated over the footer.
    expect(lane).toContain('Tried on the response from ${tried.at}: nothing was sent.')
    expect(lane).toContain('Tried on the response from {tried.at}: nothing was sent.')
  })

  it('leaves no room for a drawer at the foot of the body, and no strip', () => {
    // Before: the body was padded by the open drawer's height, and the strip took a row of the pane for ever.
    expect(pane).not.toContain('style:padding-bottom')
    expect(pane).not.toContain('style:scroll-padding-bottom')
    expect(pane).not.toContain('const drawerCap')
  })
})

describe('the results as the footer lays them out', () => {
  const style = (text: string) => /<style[^>]*>([\s\S]*?)<\/style>/.exec(text)?.[1] ?? ''

  it('is a verdict band over three columns side by side, Checks, Extract and Outcomes, with the sections it had', () => {
    // Before: one section at a time under tabs, in a drawer a third of the pane high.
    expect(lane).toContain('class="band {tone}"')
    expect(lane).toContain('aria-label="Assertions"')
    expect(lane).toContain('aria-label="Extract"')
    expect(lane).toContain('aria-label="Outcomes"')
    expect(lane).toMatch(/<AssertCards\s+rows/)
    expect(style(lane)).toMatch(/\.cols \{[^}]*grid-template-columns: repeat\(3, minmax\(0, 1fr\)\)/)
    expect(style(lane)).toMatch(/\.band \{[^}]*border-bottom: 1px solid var\(--line\)/)
  })

  it('falls back to one column at a time under tabs when the panel itself is narrow', () => {
    expect(lane).toContain('<Tabs bare items={tabs}')
    expect(style(lane)).toContain('@container (max-width: 760px)')
    expect(style(lane)).toContain('container-type: inline-size')
  })

  it('says it only tries HTTP responses, for another kind of request', () => {
    expect(lane).toContain("view.kind === 'http'")
    expect(lane).toContain('Rules are tried on HTTP responses')
  })
})

describe('the footer tabs', () => {
  it('draws the tabs of the open editor, with a mark for the verdict, and a menu for what does not fit', () => {
    expect(footer).toContain('tabsFor(kind)')
    // Before: "Results 1/1" sat in the footer beside the same figure in the response; the tab is drawn while it is open.
    expect(footer).toContain(".filter((id) => id !== 'results' || open === 'results')")
    expect(footer).toContain("if (id === 'results') return { ...base, mark: !!chip.mark }")
    expect(footer).toContain("if (id === 'inspector') return { ...base, mark: runMark !== '' }")
    expect(footer).toContain('room={tabRoom}')
    expect(panelTabs).toContain('fitTabs(')
    expect(panelTabs).toContain('<Menu {at}')
  })
})

describe('the response chrome gives the body the room', () => {
  const style = (text: string) => /<style[^>]*>([\s\S]*?)<\/style>/.exec(text)?.[1] ?? ''

  it('lets go of the picked value on a press outside the tree, on Escape and when another response arrives', () => {
    // Before: a clicked value stayed selected until another was clicked.
    expect(pane).toContain('<svelte:document onpointerdown={letGoOfPick} />')
    expect(pane).toContain('function letGoOfPick(e: PointerEvent)')
    expect(pane).toContain('function pickKey(e: KeyboardEvent)')
    expect(pane).toContain("if (e.key !== 'Escape' || !picked")
    expect(pane).toContain('const key = `${view.node}|${shownId}|${r?.at}`')
    // A menu or a dialog opened from the pick is not outside, and the dialog keeps the path it was opened for.
    expect(pane).toContain('const KEEPS_PICK =')
    // Only a row or the actions keep it inside the body box: the empty space under the tree lets go.
    expect(pane).toContain("bodyEl?.contains(t) && t.closest('.row, .actions')")
    expect(pane).toMatch(/function extract\(\) \{\s*\/\/[^\n]*\n\s*const path = picked/)
    expect(pane).toContain('RequestService.ExtractAsVariable(view.node, name, path)')
  })

  it('gives way to the pane width: a narrow pane drops the secondary words, and every action is in the one ⋯ menu', () => {
    expect(pane).toContain('bind:clientWidth={paneW}')
    expect(pane).toContain('const compact = $derived(paneW > 0 && paneW < 600)')
    // Before: Copy body was a ghost button and Actions a secondary one with a label; now the menu holds Copy body, and its button is a ghost ⋯.
    expect(pane).toContain("...(tab === 'received' ? [{ label: 'Copy body', onselect: copyBody }] : [])")
    expect(pane).not.toContain('>Copy body</Button>')
    expect(pane).toContain('<IconButton icon="more" size="md"')
    expect(pane).toContain("label: 'Expand all'")
    expect(pane).not.toContain('<Button small variant="ghost" onclick={() => foldAll(true)}>Expand all</Button>')
  })

  it('shares 40% of the pane among the rows above the body, and shows the checks once', () => {
    // Before: notes, header, comparison and headers stacked without a limit, and the checks were counted twice.
    expect(style(pane)).toMatch(/\.chrome \{[^}]*max-height: 40%;[^}]*overflow: auto;/)
    expect(pane).toContain('<div class="chrome">')
    expect(pane).toContain("{#if tally && view.kind !== 'http'}")
  })
})
