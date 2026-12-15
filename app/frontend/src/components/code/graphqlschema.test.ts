import { describe, expect, it } from 'vitest'
import body from '../request/GraphQLBody.svelte?raw'
import editor from './CodeEditor.svelte?raw'
import area from './CodeArea.svelte?raw'
import { typeCount } from '$lib/code/graphqlschema.svelte'

describe('introspecting a GraphQL schema', () => {
  // Before: nothing in the query box knew the server's types.
  it('Given the wiring Then the button asks the bridge, and the query box completes from the answer', () => {
    expect(body).toContain('Introspect schema')
    expect(body).toContain('introspect(node)')
    expect(body).toContain('completeGraphQL(text, caret, known.schema)')
    expect(body).toContain('{completer}')
    expect(area).toContain('{completer}')
    expect(editor).toContain('completer?.(text, ctx.pos)')
  })

  it('Given a schema Then its type count leaves out the introspection types', () => {
    const t = { kind: 'OBJECT', description: '', fields: [], values: [] }

    expect(typeCount({ query: 'Q', mutation: '', subscription: '', directives: [], types: { Q: t, User: t, __Type: t } })).toBe(2)
  })
})
