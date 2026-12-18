import { describe, expect, it } from 'vitest'
import editor from './RequestEditor.svelte?raw'
import kv from './KVRows.svelte?raw'
import empty from '../display/EmptyState.svelte?raw'
import graphql from './GraphQLBody.svelte?raw'
import dataset from './DatasetSections.svelte?raw'
import messages from './MessageSections.svelte?raw'
import parts from './PartsEditor.svelte?raw'
import asserts from './AssertCards.svelte?raw'
import { STARTER_HEADERS } from '$lib/request/headernames'

describe('the empty request panels', () => {
  it('colour the icon of an empty state only when they are given a tone', () => {
    expect(empty).toContain('class:tinted={!!tone}')
    expect(empty).toMatch(/\.tinted \.disc \{[^}]*var\(--tone\)/)
    expect(empty).toMatch(/\.disc \{[^}]*var\(--muted\)/)
  })

  it('give each section its own colour in the editor, and the open tab takes it for its line and its icon', () => {
    for (const s of ['Params', 'Headers', 'Body', 'Auth', 'Extract']) expect(editor).toContain(`sectionTone('${s}')`)
    expect(editor).toContain('style:--tone={sectionTone(sec)}')
    expect(editor).toMatch(/\.tab\.on, \.tab\.on:hover:not\(:disabled\) \{[^}]*border-bottom-color: var\(--tone, var\(--accent\)\)/)
  })

  it('offer a body type as one click, the same four as Simple’s picker', () => {
    expect(editor).toContain('onclick={() => pickSimpleBody(b.id)}')
    expect(editor).toContain("{ id: 'json', label: 'JSON'")
    expect(editor).toContain("{ id: 'raw', label: 'Text'")
  })

  it('offer header names as one click for an HTTP request, and none where the names mean something else', () => {
    expect(editor).toContain("starters: view.kind === 'http' && !view.async ? STARTER_HEADERS : []")
    expect(kv).toContain('onclick={() => addStarter(name)}')
    // Auth writes Authorization; offering it here would make a second way to set it.
    expect(STARTER_HEADERS).not.toContain('Authorization')
    expect(STARTER_HEADERS.length).toBeGreaterThanOrEqual(4)
  })

  it('carry the colour into the other kinds of request', () => {
    expect(graphql).toContain("sectionTone('Body')")
    expect(dataset).toContain("sectionTone('Query')")
    expect(dataset).toContain("sectionTone('Values')")
    expect(messages).toContain("sectionTone('Message')")
    expect(messages).toContain("sectionTone('Credentials')")
    expect(parts).toContain("sectionTone('Body')")
    expect(asserts).toContain("sectionTone('Assert')")
  })
})
