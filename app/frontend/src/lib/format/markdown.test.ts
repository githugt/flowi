import { describe, expect, it } from 'vitest'
import { renderMarkdown } from './markdown'

describe('renderMarkdown', () => {
  it('escapes markup in the source', () => {
    expect(renderMarkdown('<script>alert(1)</script>')).not.toContain('<script>')
    expect(renderMarkdown('a & b')).toContain('a &amp; b')
  })

  it('renders headings, lists, bold and code', () => {
    const html = renderMarkdown('# Title\n\n- one\n- **two** and `code`\n')
    expect(html).toContain('<h2>Title</h2>')
    expect(html).toContain('<ul>')
    expect(html).toContain('<strong>two</strong>')
    expect(html).toContain('<code>code</code>')
  })

  it('keeps only https links and never as a real href', () => {
    const html = renderMarkdown('[ok](https://example.test/x) [bad](javascript:alert(1))')
    expect(html).toContain('data-href="https://example.test/x"')
    expect(html).not.toContain('javascript:alert(1)"')
    expect(html).toContain('href="#"')
  })

  it('renders numbered lists and quotes, and keeps their text escaped', () => {
    const html = renderMarkdown('1. first <b>\n2) second\n\n> quoted & **bold**')
    expect(html).toContain('<ol>')
    expect(html).toContain('<li>first &lt;b&gt;</li>')
    expect(html).toContain('<li>second</li>')
    expect(html).toContain('<blockquote>quoted &amp; <strong>bold</strong></blockquote>')
    expect(html.match(/<ol>/g)).toHaveLength(1)
  })

  it('closes a list before another kind of list starts', () => {
    const html = renderMarkdown('- a\n1. b')
    expect(html).toBe('<ul>\n<li>a</li>\n</ul>\n<ol>\n<li>b</li>\n</ol>')
  })
})

describe('renderMarkdown link titles', () => {
  it('says in the title which host a link goes to', () => {
    const html = renderMarkdown('[docs.example.com](https://evil.test/a?x=1&y=2)')
    expect(html).toContain('title="Opens evil.test in your browser"')
    expect(html).toContain('data-href="https://evil.test/a?x=1&amp;y=2"')
  })
})

describe('renderMarkdown emphasis', () => {
  // Before: only **bold** and *italic* were read; the rest showed as typed.
  it('marks struck out, highlighted and underscore emphasis', () => {
    const html = renderMarkdown('~~old~~ ==new== __strong__ _lean_ ***no***')

    expect(html).toContain('<del>old</del>')
    expect(html).toContain('<mark>new</mark>')
    expect(html).toContain('<strong>strong</strong>')
    expect(html).toContain('<em>lean</em>')
    expect(html).toContain('<strong><em>no</em></strong>')
  })

  it('leaves comparisons, snake_case and code alone', () => {
    const html = renderMarkdown('a==1 and b==2, user_id_field, `**not bold** _x_` and \\*not italic\\*')

    expect(html).not.toMatch(/<(mark|em|strong)>/)
    expect(html).toContain('<code>**not bold** _x_</code>')
    expect(html).toContain('*not italic*')
  })

  it('does not put emphasis inside a link address', () => {
    // Before: an underscore in an address could put a tag inside the attribute.
    const html = renderMarkdown('[see _this_](https://example.test/a_b_c)')

    expect(html).toContain('data-href="https://example.test/a_b_c"')
    expect(html).toContain('<em>this</em></a>')
  })
})

describe('renderMarkdown blocks', () => {
  it('nests lists by their indent and draws task lists', () => {
    const html = renderMarkdown('- a\n  - b\n    1. c\n- [x] done\n- [ ] open')

    expect(html).toMatch(/<li>a<ul>\n<li>b<ol>\n<li>c<\/li>\n<\/ol><\/li>\n<\/ul><\/li>/)
    expect(html).toContain('<li class="task done"><input type="checkbox" disabled checked> done</li>')
    expect(html).toContain('<li class="task"><input type="checkbox" disabled> open</li>')
  })

  it('keeps counting when a numbered list starts later than 1', () => {
    expect(renderMarkdown('4. four\n5. five')).toContain('<ol start="4">')
  })

  // Before: [!formula] was not known and drew as a note, and there was no callout for an idea.
  it('gives formula and idea their own marks', () => {
    const formula = renderMarkdown('> [!formula] Area\n> w × h')
    const idea = renderMarkdown('> [!idea]\n> Cache it')

    expect(formula).toContain('<div class="callout c-example">')
    expect(formula).toContain('>ƒ</span> Area')
    expect(idea).toContain('<div class="callout c-idea">')
    expect(idea).toContain('<svg class="callout-bulb"')
    expect(idea).toContain(' Idea</p>')
  })

  it('draws callouts, folding ones and nested ones', () => {
    const html = renderMarkdown('> [!warning] Careful\n> Text\n> > [!TIP]- More\n> > hidden\n\n> [!nonsense]\n> body')

    expect(html).toContain('<div class="callout c-warn">')
    expect(html).toContain('Careful</p>')
    expect(html).toContain('<details class="callout c-tip"><summary class="callout-title">')
    expect(html).toContain('<p>hidden</p>')
    expect(html).toContain('Nonsense</p>')
    expect(html).toContain('<div class="callout c-info">')
  })

  it('nests quotes and stops nesting at a depth', () => {
    expect(renderMarkdown('> a\n>\n> > b')).toContain('<blockquote><p>a</p>\n<blockquote>b</blockquote></blockquote>')
    expect(renderMarkdown('>'.repeat(40) + ' deep').match(/<blockquote>/g)!.length).toBeLessThan(12)
  })

  it('draws tables with their alignment, and rules', () => {
    const html = renderMarkdown('| name | ms |\n|:---|---:|\n| a \\| b | **5** |\n\n---')

    expect(html).toContain('<th>name</th><th class="end">ms</th>')
    expect(html).toContain('<td>a | b</td><td class="end"><strong>5</strong></td>')
    expect(html).toContain('<hr>')
  })

  it('colours a code block in a language it knows and escapes it either way', () => {
    const json = renderMarkdown('```json\n{"a": "<b>"}\n```')
    const other = renderMarkdown('~~~brainfuck\n<b>**x**\n~~~')

    expect(json).toContain('<pre data-lang="json">')
    expect(json).toContain('class="tok-')
    expect(json).not.toContain('<b>')
    expect(other).toContain('&lt;b&gt;**x**')
  })

  // Before: a line break ran the lines together, unless two spaces or a backslash came before it.
  it('breaks a line where the text breaks it, in paragraphs, items and quotes', () => {
    expect(renderMarkdown('one\ntwo')).toBe('<p>one<br>\ntwo</p>')
    expect(renderMarkdown('one  \ntwo\\\nthree')).toBe('<p>one<br>\ntwo<br>\nthree</p>')
    expect(renderMarkdown('- a\n  more\n- b')).toContain('<li>a<br>\nmore</li>')
    expect(renderMarkdown('> a\n> b')).toBe('<blockquote>a<br>\nb</blockquote>')
  })

  it('never passes markup of the source through, wherever it is', () => {
    const bad = '<img src=x onerror=alert(1)>'
    const html = renderMarkdown([`# ${bad}`, `> [!note] ${bad}`, `- [ ] ${bad}`, `| ${bad} |`, '|---|', '```"><img', bad, '```'].join('\n'))

    expect(html).not.toContain('<img')
  })
})

describe('renderMarkdown with text that names what every object has', () => {
  // Before: the word was looked up as a callout or a language, found on the object itself, and the view threw.
  it.each(['> [!constructor] t\n> x', '```constructor\nx\n```', '```__proto__\nx\n```'])('shows %j', (source) => {
    expect(renderMarkdown(source)).toContain('x')
  })
})

describe('renderMarkdown with a very long line', () => {
  // Before: these took time with the square of the length, so a description could freeze the window.
  const n = 200_000
  it.each([
    ['a heading of spaces', '# a' + ' '.repeat(n) + 'b'],
    ['a line under a table of spaces', 'a|b\n' + ' '.repeat(n) + 'x|'],
    ['open brackets', '['.repeat(n)],
    ['a fence of spaces', '```' + ' '.repeat(n) + '`'],
  ])('reads %s at once', (_name, source) => {
    const from = performance.now()
    renderMarkdown(source)
    expect(performance.now() - from).toBeLessThan(2000)
  }, 60_000)

  it('still drops the closing marks of a heading', () => {
    expect(renderMarkdown('## Title ##')).toBe('<h3>Title</h3>')
    expect(renderMarkdown('## C#')).toBe('<h3>C#</h3>')
  })
})
