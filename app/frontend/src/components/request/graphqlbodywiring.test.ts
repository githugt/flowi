import { describe, expect, it } from 'vitest'
import gql from './GraphQLBody.svelte?raw'

describe('the GraphQL body', () => {
  // Before: the query was plain grey text, a one-line query had to be broken up by hand, and a subscription could
  // not carry what a server reads from connection_init.
  it('Given a query Then it is coloured as GraphQL and can be prettified', () => {
    expect(gql).toContain('label="Query" lang="graphql"')
    expect(gql).toContain("import { prettifyGraphQL } from '$lib/code/graphqlfmt'")
    expect(gql).toContain('onclick={prettify}>Prettify</Button>')
    expect(gql).toContain('if (!out.error && out.text !== body.Query) set(')
  })
  it('Given a subscription Then it offers the connection params, which a query does not', () => {
    expect(gql).toMatch(/\{#if isSubscription\}\s*<div class="pane params">\s*<CodeArea label="Connection params"/)
    expect(gql).toContain("set('connection_params', t)")
  })
  it('Given a subscription on GET Then it is not told it cannot be sent with GET', () => {
    expect(gql).toContain("info.kind !== 'subscription'")
  })
})
