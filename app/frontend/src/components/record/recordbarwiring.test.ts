import { describe, expect, it } from 'vitest'
import bar from './RecordBar.svelte?raw'
import editor from '../request/RequestEditor.svelte?raw'
import app from '../../App.svelte?raw'
import screen from '../screens/RecordScreen.svelte?raw'
import setup from './RecordSetup.svelte?raw'
import requests from './RecordRequests.svelte?raw'
import status from '../display/Status.svelte?raw'

describe('where the recording bar sits', () => {
  it('should be in the request, above the replayer strip, and under the tab strip only where a tab has no such place', () => {
    // Before: the bar was only under the tab strip, so on a request it sat above the whole editor while the replayer's
    // strip sat below the address row.
    expect(editor).toContain('<RecordBar inline />')
    expect(editor.indexOf('<RecordBar inline />')).toBeLessThan(editor.indexOf('<ReplayBar'))
    expect(app).toContain('<RecordBar />')
    expect(bar).toContain('inline === onRequest')
  })
})

describe('the review', () => {
  it('should offer to go on recording, next to the button that keeps', () => {
    // Before: the review led only to Keep or Discard, so stopping too soon meant keeping and starting a second recording.
    expect(screen).toContain('RecorderService.Resume()')
    expect(screen.indexOf('Continue recording')).toBeLessThan(screen.indexOf('keepLabel(keptN)'))
  })
})

describe('the picture at the top', () => {
  it('should show where the requests are saved, chosen there before a recording and read there while it runs', () => {
    // Before: it showed the recorder and the API only, and the collection was a separate box further down.
    expect(setup).toContain('bind:place={form.place}')
    expect(setup).not.toContain('Save into')
    expect(screen).toContain('place={form.place} places={view.places}')
  })
})

describe('the answers column of the requests', () => {
  it('should show each status as a tinted chip with the code alone', () => {
    // Before: a plain coloured word with a tick before it, which said nothing the 200 did not.
    expect(requests).toContain('<Status mark={false} tone={statusTone(s)}>{s}</Status>')
    expect(status).toContain('{#if !mark}{:else if tone')
  })
})
