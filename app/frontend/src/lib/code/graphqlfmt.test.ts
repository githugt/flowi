import { describe, expect, it } from 'vitest'
import { highlight } from './highlight'
import { prettifyGraphQL } from './graphqlfmt'

describe('prettifyGraphQL', () => {
  it.each([
    {
      name: 'a one-line query is broken into lines by its braces',
      src: '{ user(id: 1) { name, email } }',
      want: '{\n  user(id: 1) {\n    name\n    email\n  }\n}\n',
    },
    {
      name: 'variable definitions and default values stay on the operation line',
      src: 'query Q($id: ID!, $n: Int = 3) @cached { a }',
      want: 'query Q($id: ID!, $n: Int = 3) @cached {\n  a\n}\n',
    },
    {
      name: 'an input object in an argument stays inline',
      src: 'mutation { add(input: {name: "x", tags: ["a", "b"]}) { id } }',
      want: 'mutation {\n  add(input: { name: "x", tags: ["a", "b"] }) {\n    id\n  }\n}\n',
    },
    {
      name: 'an alias, a spread and an inline fragment keep what they belong to',
      src: '{ me: user { ...F ... on Admin @include(if: $a) { rights } } }',
      want: '{\n  me: user {\n    ...F\n    ... on Admin @include(if: $a) {\n      rights\n    }\n  }\n}\n',
    },
    {
      name: 'two operations are set apart by a blank line',
      src: 'query A { a } query B { b }',
      want: 'query A {\n  a\n}\n\nquery B {\n  b\n}\n',
    },
    {
      name: 'comments stay, a trailing one on its line',
      src: '# all\n{ a # one\n b }',
      want: '# all\n{\n  a # one\n  b\n}\n',
    },
    {
      name: 'a messy layout is the same as a tidy one',
      src: '  query   Q  {\n\n   a\n\n\n     b(x:1)   {c}\n}  ',
      want: 'query Q {\n  a\n  b(x: 1) {\n    c\n  }\n}\n',
    },
  ])('should lay out $name', ({ src, want }) => {
    const got = prettifyGraphQL(src)

    expect(got.error).toBe('')
    expect(got.text).toBe(want)
  })

  it('should give the same text when run twice', () => {
    const once = prettifyGraphQL('query Q($a: [Int!]!) { f(a: $a, o: {x: 1}) { ...G, h } }').text

    const twice = prettifyGraphQL(once).text

    expect(twice).toBe(once)
  })

  it('should keep a block string as written', () => {
    const src = 'query { a(d: """\n  two\n  lines\n""") }'

    const got = prettifyGraphQL(src).text

    expect(got).toContain('"""\n  two\n  lines\n"""')
  })

  it.each([
    { name: 'an unclosed brace', src: '{ a { b }', want: 'is not closed' },
    { name: 'a stray closing brace', src: '{ a } }', want: 'has no opening' },
    { name: 'an open string', src: '{ a(x: "oops) }', want: 'string is not closed' },
  ])('should leave $name as it was and say why', ({ src, want }) => {
    // Before: there was no formatter; one that guessed at broken text would have changed what the query says.
    const got = prettifyGraphQL(src)

    expect(got.text).toBe(src)
    expect(got.error).toContain(want)
  })
})

describe('highlight of GraphQL', () => {
  const q = '# who\nquery Q($id: ID!) { user(id: $id, name: "x") @skip(if: false) { n: name } }'
  const classOf = (part: string) => highlight(q, 'graphql').find((s) => s.text.includes(part))?.cls ?? ''

  it.each([
    { name: 'a keyword', part: 'query', want: 'tok-keyword' },
    { name: 'a comment', part: '# who', want: 'tok-comment' },
    { name: 'a variable', part: '$id', want: 'tok-number' },
    { name: 'a string', part: '"x"', want: 'tok-string' },
    { name: 'a directive', part: '@skip', want: 'tok-keyword' },
    { name: 'an argument name', part: 'name', want: 'tok-propertyName' },
  ])('should colour $name', ({ part, want }) => {
    const got = classOf(part)

    expect(got).toContain(want)
  })

  it('should keep every character, in order', () => {
    const got = highlight(q, 'graphql').map((s) => s.text).join('')

    expect(got).toBe(q)
  })
})
