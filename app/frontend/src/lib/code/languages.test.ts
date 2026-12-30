import { StringStream, type StreamLanguage } from '@codemirror/language'
import { highlightTree, tagHighlighter, tags } from '@lezer/highlight'
import { describe, expect, it } from 'vitest'
import { graphqlLanguage } from './graphqllang'
import { javascriptLanguage, pythonLanguage } from './scriptlang'
import { sqlLanguage } from './sqllang'
import { xmlLanguage } from './xmllang'

const colours = tagHighlighter([
  { tag: tags.keyword, class: 'keyword' },
  { tag: tags.string, class: 'string' },
  { tag: tags.comment, class: 'comment' },
  { tag: tags.number, class: 'number' },
  { tag: tags.propertyName, class: 'name' },
  { tag: tags.tagName, class: 'tag' },
])

/** The words of text that were given the colour kind. */
function coloured(language: StreamLanguage<unknown>, text: string, kind: string): string[] {
  const out: string[] = []
  highlightTree(language.parser.parse(text), colours, (from, to, cls) => {
    if (cls.split(' ').includes(kind)) out.push(text.slice(from, to))
  })
  return out
}

// Before: no test ran these highlighters, so a broken one only showed as a plain or garbled editor.
describe('the editor languages', () => {
  it('colours SQL keywords, a string with a doubled quote, and a comment over two lines', () => {
    const sql = "select name from t where a = 'it''s' /* one\ntwo */ and n = 1.5"

    expect(coloured(sqlLanguage as never, sql, 'keyword')).toEqual(['select', 'from', 'where', 'and'])
    expect(coloured(sqlLanguage as never, sql, 'string').join('')).toBe("'it''s'")
    expect(coloured(sqlLanguage as never, sql, 'comment').join('')).toContain('two */')
    expect(coloured(sqlLanguage as never, sql, 'number')).toContain('1.5')
  })

  it('colours JavaScript and Python keywords and strings, and not the words inside a string', () => {
    const js = 'const x = "return" // if'
    const py = "def f():\n  return 'for'  # while"

    expect(coloured(javascriptLanguage as never, js, 'keyword')).toEqual(['const'])
    expect(coloured(javascriptLanguage as never, js, 'comment').join('')).toContain('// if')
    expect(coloured(pythonLanguage as never, py, 'keyword')).toEqual(['def', 'return'])
    expect(coloured(pythonLanguage as never, py, 'comment').join('')).toContain('# while')
  })

  it('colours a GraphQL operation and its comment', () => {
    const q = 'query { order(id: "1") { id } } # why'

    expect(coloured(graphqlLanguage as never, q, 'keyword')).toContain('query')
    expect(coloured(graphqlLanguage as never, q, 'string').join('')).toBe('"1"')
    expect(coloured(graphqlLanguage as never, q, 'comment').join('')).toContain('# why')
  })

  it('colours XML tags, attribute values and comments', () => {
    const xml = '<order id="7"><!-- note --></order>'

    expect(coloured(xmlLanguage as never, xml, 'keyword').join(' ')).toContain('order')
    expect(coloured(xmlLanguage as never, xml, 'name')).toEqual(['id'])
    expect(coloured(xmlLanguage as never, xml, 'string').join('')).toBe('"7"')
    expect(coloured(xmlLanguage as never, xml, 'comment').join('')).toContain('note')
  })

  it('never stops on a half-typed text', () => {
    for (const language of [sqlLanguage, javascriptLanguage, pythonLanguage, graphqlLanguage, xmlLanguage]) {
      for (const text of ['"open', "'open", '/* open', '<a b="', '<!-- open', '`${', '"""doc']) {
        expect(() => language.parser.parse(text)).not.toThrow()
      }
    }
    expect(new StringStream('x', 2, 2).eat('x')).toBe('x')
  })
})
