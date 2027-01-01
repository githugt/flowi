import { describe, expect, it } from 'vitest'
import { destinationDraft, draftChanged, draftToRow, fieldsOf, newRow, testText, validName, withKind, withoutRow, withRow } from './destinations'
import type { Destination, DestinationKind } from '$lib/app/types'

const kinds: DestinationKind[] = [
  { kind: 'slack', label: 'Slack', short: '', hint: '', fields: ['url'], opens: false },
  { kind: 'pagerduty', label: 'PagerDuty', short: '', hint: '', fields: ['key', 'severity', 'url'], opens: true },
]
const team: Destination = { name: 'team', description: 'Chat', kind: 'slack', url: '{{secret.slack_hook}}', headers: '', key: '', request: '', severity: '', uses: ['checkout (Tell)'], note: '', flows: 0, lastTest: null }

describe('destination form', () => {
  it('starts as the stored destination and is not changed until something is typed', () => {
    expect(draftChanged(team, destinationDraft(team), kinds)).toBe(false)
  })

  it('is changed by an address, a description or a kind', () => {
    const d = destinationDraft(team)

    expect(draftChanged(team, { ...d, url: '{{secret.other}}' }, kinds)).toBe(true)
    expect(draftChanged(team, { ...d, description: '' }, kinds)).toBe(true)
    expect(draftChanged(team, { ...d, kind: 'pagerduty' }, kinds)).toBe(true)
  })

  it('is not changed by spaces round the address', () => {
    // Before: a space at the end counted as an edit and the form asked about unsaved changes it had none of.
    expect(draftChanged(team, { ...destinationDraft(team), url: ' {{secret.slack_hook}} ' }, kinds)).toBe(false)
  })

  it('is not changed by what a kind does not use', () => {
    // A key typed while the kind is Slack is not written, so it is not an edit either.
    expect(draftChanged(team, { ...destinationDraft(team), key: 'fake-key' }, kinds)).toBe(false)
  })

  it('does not write what the kind does not use', () => {
    // A key typed while the kind is Slack is not written.
    expect(draftToRow(team, { ...destinationDraft(team), key: 'fake-key' }, kinds).key).toBe('')
  })

  it('empties every field when another kind is picked, and keeps the description', () => {
    // Before: changing Slack to PagerDuty kept the hook address, which PagerDuty reads as its endpoint, so incidents
    // would have been sent to Slack.
    const next = withKind(destinationDraft(team), 'pagerduty')

    expect(next).toEqual({ description: 'Chat', kind: 'pagerduty', url: '', headers: '', key: '', request: '', severity: '' })
  })

  it('writes back with the name kept and the uses carried', () => {
    const row = draftToRow(team, { ...destinationDraft(team), description: 'd' }, kinds)

    expect(row.name).toBe('team')
    expect(row.uses).toEqual(['checkout (Tell)'])
  })

  it('asks for every field of a kind it does not know, so nothing is hidden', () => {
    expect(fieldsOf(kinds, 'fax')).toEqual(['url', 'headers', 'key', 'request', 'severity'])
    expect(fieldsOf(kinds, 'slack')).toEqual(['url'])
  })
})

describe('destination list', () => {
  it('makes a row from a name and a kind, trimmed', () => {
    expect(newRow(' team ', 'slack')).toMatchObject({ name: 'team', kind: 'slack', url: '', uses: [] })
  })

  it('replaces and removes by name', () => {
    const other = { ...team, name: 'oncall' }

    expect(withRow([team, other], 'team', { ...team, description: 'x' }).map((r) => r.description)).toEqual(['x', 'Chat'])
    expect(withoutRow([team, other], 'team').map((r) => r.name)).toEqual(['oncall'])
  })

  it('takes the names the file takes', () => {
    expect(['team', 'on-call_2', ' team '].every(validName)).toBe(true)
    expect(['', 'my team', '-x', 'a/b'].some(validName)).toBe(false)
  })
})

describe('test result', () => {
  it('says it was sent, or why not', () => {
    expect(testText('team', { sent: true, problem: '' })).toBe('Sent a test message to team.')
    expect(testText('team', { sent: false, problem: 'the receiver answered 403' })).toBe('team did not accept the test: the receiver answered 403')
    expect(testText('team', { sent: false, problem: '' })).toContain('no reason was given')
  })
})
