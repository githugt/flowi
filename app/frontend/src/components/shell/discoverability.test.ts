import { describe, expect, it } from 'vitest'
import app from '../../App.svelte?raw'
import sidebar from './Sidebar.svelte?raw'
import rail from './Rail.svelte?raw'
import palette from './CommandPalette.svelte?raw'
import state from '$lib/app/app.svelte.ts?raw'
import commands from '$lib/menu/commands.ts?raw'

// Where the Search box, Home and Activity are found. Before: the search opened only by a shortcut nothing on screen named,
// Home was a logo with no name, and the Activity chip was drawn only while something ran.

describe('search in plain sight', () => {
  it('Given the sidebar head When read Then a small search icon sits beside the workspace selector, with the key in its tooltip', () => {
    // Before: a wide "Search… Ctrl+K" button sat in the tab bar, away from the workspace and costing the tabs room.
    expect(sidebar).toContain('<IconButton icon="search"')
    expect(sidebar).toContain('label="Search"')
    expect(sidebar).toContain("hint=\"Search · {isMac() ? '⌘K' : 'Ctrl+K'}\"")
    expect(sidebar).toContain("onclick={() => app.onMenu('jump')}")
    expect(sidebar.indexOf('class="ws"')).toBeLessThan(sidebar.indexOf('<IconButton icon="search"'))
    expect(sidebar.indexOf('<IconButton icon="search"')).toBeLessThan(sidebar.indexOf('title="Fold the sidebar to a rail"'))
    expect(sidebar).not.toContain('Search…')
  })

  it('Given the folded rail When read Then it has the same icon, and the tab bar has no search button any more', () => {
    expect(rail).toContain('<IconButton icon="search"')
    expect(rail).toContain("hint={`Search · ${isMac() ? '⌘K' : 'Ctrl+K'}`}")
    expect(app).not.toContain('searchbtn')
    expect(app).not.toContain('Search…')
  })

  it('Given the palette When read Then screens are found and opened, as are window actions', () => {
    expect(palette).toContain("import { goToGroup, gotoEntries } from '$lib/menu/goto'")
    expect(palette).toContain('...goToGroup(goto)')
    expect(palette).toContain('else if (e.action) app.onMenu(e.action)')
    expect(palette).toContain('else if (e.screen) app.openScreen(e.screen')
  })
})

describe('Home by name', () => {
  it('Given the sidebar When read Then Home is a named icon beside New collection, marked when it is the page in front', () => {
    const home = sidebar.indexOf('icon="home" size="sm" label="Home"')

    // Before: "Home" had a full row of its own between the workspace and the tabs.
    expect(home).toBeGreaterThan(sidebar.indexOf('<Tabs size="sm" label="Sidebar"'))
    expect(home).toBeLessThan(sidebar.indexOf('label="New collection"'))
    expect(sidebar).toContain("<span class:on={app.active === 'screen:home'}>")
    expect(sidebar).toContain("app.openScreen('screen:home', 'Home')")
    expect(sidebar).toContain("aria-current={app.active === 'screen:home' ? 'page' : undefined}")
  })

  it('Given a session with tabs to restore When the window opens Then a notice offers Home if something needs the person', () => {
    expect(state).toContain('} else void this.noteNeedsYou()')
    expect(state).toContain("label: 'Open Home'")
    expect(state).toContain('needsNote(items, readDismissedNeeds())')
  })
})

describe('Activity from anywhere', () => {
  it('Given the window When asked for Activity Then the chip is told, and the command list names it', () => {
    expect(state).toContain("if (action === 'activity') return void emit('activity')")
    expect(commands).toContain("act('activity',")
  })
})
