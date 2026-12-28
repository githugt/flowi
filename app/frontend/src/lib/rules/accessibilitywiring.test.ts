import { describe, expect, it } from 'vitest'
// @ts-ignore
import dropdown from '../../components/ui/Dropdown.svelte?raw'
// @ts-ignore
import codeEditor from '../../components/code/CodeEditor.svelte?raw'
// @ts-ignore
import codeArea from '../../components/code/CodeArea.svelte?raw'
// @ts-ignore
import treeItem from '../../components/shell/TreeItem.svelte?raw'
// @ts-ignore
import sidebar from '../../components/shell/Sidebar.svelte?raw'
// @ts-ignore
import section from '../../components/shell/SidebarSection.svelte?raw'
// @ts-ignore
import rail from '../../components/shell/Rail.svelte?raw'
// @ts-ignore
import modal from '../../components/ui/Modal.svelte?raw'
// @ts-ignore
import overlays from '../../components/overlays/Overlays.svelte?raw'
// @ts-ignore
import footer from '../../components/shell/Footer.svelte?raw'
// @ts-ignore
import hoverCard from '../../components/display/HoverCard.svelte?raw'
// @ts-ignore
import status from '../../components/display/Status.svelte?raw'
// @ts-ignore
import graphql from '../../components/request/GraphQLBody.svelte?raw'
// @ts-ignore
import typeBar from '../../components/request/RequestTypeBar.svelte?raw'
import { ZOOM_MAX } from '$lib/keys/zoom'

// The test runner leaves a ?raw CSS import empty, so the file is read from disk (the project has no Node typings).
// @ts-ignore
const { readFileSync } = (await import('node:fs')) as { readFileSync: (url: URL, enc: string) => string }
const sheet = readFileSync(new URL('../../app.css', import.meta.url), 'utf8')

// The accessibility and design-system items of v0.9-changes 7.6 that are markup and styles.

describe('Dropdown (item 56)', () => {
  it('names its button, with the chosen option, and puts the tooltip on the button', () => {
    expect(dropdown).toContain('aria-label={spoken}')
    expect(dropdown).toContain('title={hint ?? title}')
    expect(dropdown).not.toMatch(/<div class="dd"[^>]*\{title\}/)
  })
})

describe('code editors (item 57)', () => {
  it('have an accessible name through contentAttributes', () => {
    expect(codeEditor).toContain('EditorView.contentAttributes.of')
    expect(codeEditor).toContain("'aria-label': l")
    expect(codeArea).toContain('label={label || name}')
  })
})

describe('the sidebar tree (items 54, 55, 60)', () => {
  it('has the row itself as the treeitem, with level, place and the mark as aria-selected', () => {
    expect(treeItem).toMatch(/<button[^>]*role="treeitem"[^>]*aria-level=\{depth \+ 1\}/)
    expect(treeItem).toContain('aria-posinset={pos || undefined}')
    expect(treeItem).toContain('aria-selected={marked}')
    expect(treeItem).toContain('aria-expanded={branch ? shown : undefined}')
    expect(treeItem).toContain('<div class="item" role="none"')
  })
  it('has one tab stop that follows the focus, and the headings in the arrow order', () => {
    expect(treeItem).toContain('data-tree-stop tabindex="-1"')
    expect(section).toContain('data-tree-stop tabindex={-1}')
    expect(sidebar).toContain('tabStop(')
    expect(sidebar).toContain("querySelectorAll<HTMLButtonElement>('[data-tree-stop]')")
    expect(sidebar).toContain('aria-multiselectable="true"')
  })
  it('marks with Space and Shift+Arrow, moves with Alt+Arrow and opens the menu from the keyboard', () => {
    expect(treeItem).toContain("action === 'mark'")
    expect(treeItem).toContain('moveBy(')
    expect(treeItem).toContain('openMenuAtRow')
    expect(sidebar).toContain("'mark-up'")
  })
  it('shows a mark that is more than a tint', () => {
    expect(treeItem).toMatch(/\.row\.marked \{[^}]*box-shadow/)
  })
})

describe('the folded rail (item 59)', () => {
  it('opens on click, not on focus, moves the focus into the panel and says which group is open', () => {
    expect(rail).not.toContain('onfocus={() => enter(g.id)}')
    expect(rail).toContain('openGroup(g.id')
    expect(rail).toContain('aria-expanded={peek && shown === g.id}')
    expect(rail).toContain('aria-controls="rail-panel"')
    expect(rail).toContain('id="rail-panel"')
  })
})

describe('the hover card (item 61)', () => {
  it('can be reached by the pointer and is the description of its row', () => {
    expect(hoverCard).not.toContain('pointer-events: none')
    expect(hoverCard).toContain('onpointerenter={() => hover.hold()}')
    expect(hoverCard).toContain('<Severity severity={p.severity} />')
  })
})

describe('destructive confirm dialogs (item 62)', () => {
  it('are alert dialogs with a description, and a long text scrolls', () => {
    expect(modal).toContain('aria-describedby={describedby}')
    expect(overlays).toContain('alert={destructive}')
    expect(overlays).toContain('id="dialog-text"')
    expect(overlays).toMatch(/\.dtext \{[^}]*overflow-y: auto/)
  })
})

describe('sizes that follow the font (item 64)', () => {
  it('derive the control and row heights from the font size, and allow zoom to 200%', () => {
    expect(sheet).toMatch(/--ctl-h: max\(28px, calc\(var\(--font-size, 13px\) \* 2\.15\)\)/)
    expect(sheet).toMatch(/--row-h: max\(26px, calc\(var\(--font-size, 13px\) \* 2\)\)/)
    expect(sheet).toMatch(/--tabbar-h: max\(38px/)
    expect(section).toContain('bind:offsetHeight={headH}')
    expect(ZOOM_MAX).toBe(2)
  })
})

describe('problem severity (item 66)', () => {
  it('is drawn by one component in the Problems panel and on the hover card', () => {
    expect(footer).toContain('<Severity severity={p.severity} />')
    expect(hoverCard).toContain("import Severity from './Severity.svelte'")
  })
})

describe('GraphQL and type-bar leftovers (item 67)', () => {
  it('marks Events and Timeout on the field and announces through a region that is always there', () => {
    expect(graphql).toContain('<TextInput error={countError}')
    expect(graphql).toContain("error={timeoutBad ? ")
    expect(graphql).toContain('<div class="notes" role="status">')
  })
  it('keeps the name placeholder at full strength and gives each status tone its own mark', () => {
    expect(typeBar).toMatch(/input::placeholder\) \{ color: var\(--muted\); opacity: 1; \}/)
    // Before: the marks were Unicode glyphs in ::before (a font's own ✓ ▲ ✕, and a ▲ that may come out as an emoji); they are Icons now.
    expect(status).toContain('<Icon name="check"')
    expect(status).toContain('<Icon name="alert"')
    expect(status).toContain('<Icon name="close"')
    expect(status).not.toMatch(/content:\s*'[✓▲✕]'/)
  })
})

// Before: a collection could only be made from the main menu or the Collections screen; a sidebar with collections in it had no way in.
describe('making a collection from the sidebar', () => {
  it('should put a labelled + beside the view buttons, and one under Collections on the folded rail, each opening the dialog', async () => {
    const rail = (await import('../../components/shell/Rail.svelte?raw')).default as string
    // Now the + is on the Requests heading, shown when the heading is pointed at (SidebarSection's action), and not among the view buttons.
    const section = (await import('../../components/shell/SidebarSection.svelte?raw')).default as string
    expect(sidebar).toContain("label: 'New collection', run: () => (ui.newCollection = true)")
    expect(section).toContain('{#if action}')
    expect(section).toContain('.head:hover .add, .head:focus-within .add { opacity: 1; }')
    expect(sidebar.slice(sidebar.indexOf('<span class="views"'), sidebar.indexOf('{#if showJump}'))).not.toContain('New collection')
    expect(sidebar.slice(sidebar.indexOf('<div class="head"'), sidebar.indexOf('<div class="sidecard">'))).not.toContain('New collection')
    expect(rail).toContain("g.id === 'collections'")
    expect(rail).toContain('label="New collection"')
    expect(rail).toContain('ui.newCollection = true')
  })
})

// Before: the </> button beside Send copied the snippet as well as opening the tab, so a click put something on the clipboard unasked.
describe('the code button beside Send', () => {
  it('should only open the Code panel, and the palette can open it too', async () => {
    const editor = (await import('../../components/request/RequestEditor.svelte?raw')).default as string
    const button = editor.slice(editor.indexOf('<IconButton icon="codefile"'), editor.indexOf('<IconButton icon="codefile"') + 200)

    expect(button).toContain("chosen = 'Code'")
    expect(button).not.toContain('copyOut')
    expect(editor).toContain("on('panel'")
    expect(editor).toContain('sections.includes(section)')
  })
})
