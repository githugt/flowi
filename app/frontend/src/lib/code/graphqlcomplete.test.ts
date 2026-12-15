import { describe, expect, it } from 'vitest'
import { completeGraphQL } from './graphqlcomplete'
import type { GraphQLSchemaView } from '$lib/app/types'

const f = (name: string, type: string, args: { name: string; type: string }[] = []) => ({ name, type, description: '', of: type.replace(/[[\]!]/g, ''), args: args.map((a) => ({ ...a, description: '' })) })
const schema: GraphQLSchemaView = {
  query: 'Query',
  mutation: 'Mutation',
  subscription: '',
  directives: [
    { name: 'include', description: 'Include it.', args: [{ name: 'if', type: 'Boolean!', description: '' }] },
    { name: 'skip', description: '', args: [{ name: 'if', type: 'Boolean!', description: '' }] },
  ],
  types: {
    Query: { kind: 'OBJECT', description: '', fields: [f('orders', '[Order!]!', [{ name: 'first', type: 'Int' }, { name: 'status', type: 'Status' }, { name: 'filter', type: 'OrderFilter' }]), f('viewer', 'User')], values: [] },
    Mutation: { kind: 'OBJECT', description: '', fields: [f('cancel', 'Order')], values: [] },
    Order: { kind: 'OBJECT', description: '', fields: [f('id', 'ID!'), f('total', 'Float'), f('buyer', 'User')], values: [] },
    User: { kind: 'OBJECT', description: '', fields: [f('name', 'String'), f('email', 'String')], values: [] },
    OrderFilter: { kind: 'INPUT_OBJECT', description: '', fields: [f('status', 'Status'), f('minTotal', 'Float'), f('statuses', '[Status!]'), f('buyer', 'BuyerFilter')], values: [] },
    BuyerFilter: { kind: 'INPUT_OBJECT', description: '', fields: [f('email', 'String')], values: [] },
    Status: { kind: 'ENUM', description: '', fields: [], values: [{ name: 'OPEN', description: '' }, { name: 'SHIPPED', description: '' }] },
    __Type: { kind: 'OBJECT', description: '', fields: [f('name', 'String')], values: [] },
  },
}

/** Completes at the `|` in `doc`. */
function at(doc: string) {
  const caret = doc.indexOf('|')
  const text = doc.replace('|', '')
  const got = completeGraphQL(text, caret, schema)
  return got && { from: got.from, names: got.items.map((i) => i.insert) }
}

describe('completeGraphQL', () => {
  // Before: the query box completed nothing from the server's schema.
  it('Given the caret in the root selection Then the root type fields complete, and the typed letters narrow them', () => {
    expect(at('{ | }')?.names).toEqual(['orders', 'viewer', '__typename'])
    expect(at('{ vi| }')).toEqual({ from: 2, names: ['viewer'] })
  })

  it('Given a nested selection Then the fields are those of the type the field gives, through lists and non-nulls', () => {
    expect(at('query Q { orders { | } }')?.names).toEqual(['id', 'total', 'buyer', '__typename'])
    expect(at('query Q { orders(first: 3) { buyer { na| } } }')?.names).toEqual(['name'])
  })

  it('Given a mutation or a fragment Then the root and the type come from the operation', () => {
    expect(at('mutation { ca| }')?.names).toEqual(['cancel'])
    expect(at('fragment F on User { | }')?.names).toEqual(['name', 'email', '__typename'])
    expect(at('{ viewer { ... on User { em| } } }')?.names).toEqual(['email'])
  })

  it('Given the caret in the arguments of a field Then the argument names complete, and an enum argument its values', () => {
    expect(at('{ orders(|) }')?.names).toEqual(['first: ', 'status: ', 'filter: '])
    expect(at('{ orders(first: 1, st|) }')?.names).toEqual(['status: '])
    expect(at('{ orders(status: |) }')?.names).toEqual(['OPEN', 'SHIPPED'])
    expect(at('{ orders(first: |) }')).toBeNull()
  })

  it('Given the type positions Then type names complete, without the introspection types', () => {
    expect(at('query Q($s: |) { orders }')?.names).toEqual(['BuyerFilter', 'Mutation', 'Order', 'OrderFilter', 'Query', 'Status', 'User'])
    expect(at('{ viewer { ... on | } }')?.names).toContain('User')
    expect(at('fragment F on Us|')?.names).toEqual(['User'])
  })

  it('Given nothing is open Then the operation words complete, and nothing completes after the operation name', () => {
    expect(at('mut|')?.names).toEqual(['mutation'])
    expect(at('query Q | ')).toBeNull()
  })

  it('Given a string, a comment, a variable or a directive Then nothing completes', () => {
    expect(at('{ orders(status: "OP|") }')).toBeNull()
    expect(at('{ # vie|\n }')).toBeNull()
    expect(at('query Q($id: ID) { viewer(id: $i|) }')).toBeNull()
    expect(at('{ viewer @|  }')?.names).toEqual(['include', 'skip'])
  })

  it('Given a directive Then its name completes, and so do its arguments', () => {
    expect(at('{ viewer @inc| }')).toEqual({ from: 10, names: ['include'] })
    expect(at('{ viewer @include(|) }')?.names).toEqual(['if: '])
    expect(at('{ orders { id @skip(if: |) } }')).toBeNull()
    expect(at('query Q @|')?.names).toEqual(['include', 'skip'])
  })

  it('Given an input object argument Then its fields complete, nested ones and enum values and lists of them too', () => {
    expect(at('{ orders(filter: { | }) }')?.names).toEqual(['status: ', 'minTotal: ', 'statuses: ', 'buyer: '])
    expect(at('{ orders(filter: { minTotal: 3, st| }) }')?.names).toEqual(['status: ', 'statuses: '])
    expect(at('{ orders(filter: { status: | }) }')?.names).toEqual(['OPEN', 'SHIPPED'])
    expect(at('{ orders(filter: { statuses: [OPEN, |] }) }')?.names).toEqual(['OPEN', 'SHIPPED'])
    expect(at('{ orders(filter: { buyer: { | } }) }')?.names).toEqual(['email: '])
    expect(at('{ orders(filter: { minTotal: | }) }')).toBeNull()
  })

  it('Given braces inside a string or a comment Then they do not count', () => {
    expect(at('{ orders(status: "}}") { # }\n id | } }')?.names).toContain('total')
  })

  it('Given the schema is not loaded or the type is unknown Then nothing completes', () => {
    expect(completeGraphQL('{ a', 3, null)).toBeNull()
    expect(at('{ missing { | } }')).toBeNull()
  })
})
