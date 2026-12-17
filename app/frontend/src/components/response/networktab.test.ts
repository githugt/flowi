import { describe, expect, it } from 'vitest'
import pane from './ResponsePane.svelte?raw'
import net from './NetworkView.svelte?raw'

describe('the Network tab', () => {
  it('Given the response pane Then Network is a tab of Advanced, for every kind of request, and Simple never shows it', () => {
    expect(pane).toContain("...(app.advanced ? [{ id: 'network', label: 'Network' }] : [])")
    // Simple falls back to the response unless the tab is one of the ones it has.
    expect(pane).not.toMatch(/pickedTab === 'network'/)
  })

  it('Given the pane Then a response with no network record says so, and otherwise NetworkView draws what Go laid out', () => {
    expect(pane).toContain("tab === 'network' && !r.network.kind")
    expect(pane).toContain('<NetworkView net={r.network} />')
  })

  it('Given NetworkView Then it draws the steps, the fact cards and the certificates, each tone-coloured, and repeats no headers or body', () => {
    for (const piece of ['net.steps', 'net.sections', 'net.certs', 'net.note', 'var(--ok)', 'var(--warn)', 'var(--fail)']) expect(net, piece).toContain(piece)
    expect(net).not.toMatch(/<Parts|<Code|<JsonNode/)
  })

  it('Given NetworkView Then every stage Go names has an icon', () => {
    for (const stage of ['lookup', 'connect', 'tls', 'redirect', 'request', 'wait', 'response', 'attempt', 'call', 'run']) expect(net, stage).toMatch(new RegExp(`\\b${stage}:`))
  })
})
