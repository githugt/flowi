import { describe, expect, it } from 'vitest'
import app from '../../App.svelte?raw'
import sidebar from './Sidebar.svelte?raw'
import rail from './Rail.svelte?raw'
import footer from './Footer.svelte?raw'
import palette from './CommandPalette.svelte?raw'
import state from '$lib/app/app.svelte.ts?raw'
import commands from '$lib/menu/commands.ts?raw'

// Where the Search box, Home and Activity are found. Before: the search opened only by a shortcut nothing on screen named,
// Home was a logo with no name, and the Activity chip was drawn only while something ran.

describe('search in plain sight', () => {
  it('Given the footer When read Then a Find field with the key shown opens the search, and the sidebar head has no search icon', () => {
    // Before: a small search icon sat beside the workspace selector, in the busiest part of the window.
    expect(footer).toContain('class="find"')
    expect(footer).toContain("onclick={() => app.onMenu('jump')}")
    expect(footer).toContain("{isMac() ? '⌘K' : 'Ctrl K'}")
    // It sits at the right of the footer, in the group with where you are, and not in the middle.
    expect(footer.indexOf('class="find"')).toBeGreaterThan(footer.indexOf('<div class="rest"'))
    expect(footer.indexOf('class="find"')).toBeLessThan(footer.indexOf('{#if where.name}'))
    // The head has none; the list has a button that opens its own "Jump to…" field.
    expect(sidebar.slice(sidebar.indexOf('<div class="head"'), sidebar.indexOf('{#if whole}'))).not.toContain('icon="search"')
    expect(sidebar).toContain('{#if showJump}')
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
  it('Given the sidebar When read Then it has no Home button: Home is the one in the tab bar', () => {
    // Before: Home was an icon in the sidebar as well, beside the one in the tab bar.
    expect(sidebar).not.toContain('icon="home"')
    expect(sidebar).not.toContain("openScreen('screen:home'")
    expect(app).toContain("screen:home")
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
