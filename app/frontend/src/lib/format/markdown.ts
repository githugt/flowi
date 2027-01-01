// A small, safe Markdown renderer for text we ship, fetch from a signed feed, read from a notebook or from a
// request's notes (which an import can fill from a spec): headings, nested and task lists, tables, rules, quotes and
// callouts, bold, italics, struck out and highlighted text, inline code, coloured code blocks and links.
// Everything is escaped before anything is added, so the result holds no markup of the source's. lib/internal/mdhtml
// reads the same Markdown for the exported pages.

import { linkHost } from '$lib/app/openurl'
import { highlight, type CodeLang } from '$lib/code/highlight'

const escapeHTML = (s: string) => s.replace(/&/g, '&amp;').replace(/</g, '&lt;').replace(/>/g, '&gt;').replace(/"/g, '&quot;')

/** How deep quotes, callouts and lists nest; past it the text is shown as it is written. */
const MAX_DEPTH = 8
/** A longer line keeps its emphasis marks as typed, so that no text can make the window stall. */
const MAX_INLINE = 20_000

function inline(text: string): string {
  // What must not be read again (code, links, escaped characters) is set aside and put back at the end.
  const held: string[] = []
  const hold = (html: string) => `\u0000${held.push(html) - 1}\u0000`
  let s = text.replace(/\u0000/g, '')
  s = s.replace(/``([^]+?)``|`([^`]+)`/g, (_m, two: string | undefined, one: string | undefined) => hold(`<code>${escapeHTML(two?.trim() ?? one!)}</code>`))
  s = s.replace(/\\([\\`*_~=[\]()#>!|+.-])/g, (_m, c: string) => hold(escapeHTML(c)))
  s = escapeHTML(s)
  // Links: https only, opened by the shell (data-href), never navigated to by the page.
  // The title says where the link goes, so the text cannot hide it (see claimedOtherHost).
  s = s.replace(/\[([^[\]]+)\]\((https:\/\/[^)\s\u0000]+)\)/g, (_m, label: string, url: string) => {
    const host = linkHost(url.replace(/&amp;/g, '&'))
    const title = host ? ` title="${escapeHTML('Opens ' + host + ' in your browser')}"` : ''
    return `${hold(`<a href="#" data-href="${url}"${title}>`)}${label}${hold('</a>')}`
  })
  if (s.length <= MAX_INLINE) s = emphasis(s)
  // Held pieces can hold others (code inside a link), so put back until none are left.
  while (s.includes('\u0000')) s = s.replace(/\u0000(\d+)\u0000/g, (_m, i: string) => held[Number(i)])
  return s
}

function emphasis(s: string): string {
  return s
    .replace(/\*\*\*(?=[^\s*])([^*]+?)(?<=\S)\*\*\*/g, '<strong><em>$1</em></strong>')
    .replace(/\*\*(?=\S)((?:[^*]|\*(?!\*))+?)(?<=\S)\*\*/g, '<strong>$1</strong>')
    .replace(/(?<![\p{L}\p{N}_])__(?=\S)((?:[^_]|_(?!_))+?)(?<=\S)__(?![\p{L}\p{N}_])/gu, '<strong>$1</strong>')
    .replace(/~~(?=\S)((?:[^~]|~(?!~))+?)(?<=\S)~~/g, '<del>$1</del>')
    // Not between letters or other = signs: "a==1 and b==2" is a comparison, not a highlight.
    .replace(/(?<![\p{L}\p{N}=])==(?=[^\s=])([^=]+?)(?<=\S)==(?![\p{L}\p{N}=])/gu, '<mark>$1</mark>')
    .replace(/(?<![\p{L}\p{N}*])\*(?=[^\s*])([^*]+?)(?<=\S)\*(?!\*)/gu, '<em>$1</em>')
    .replace(/(?<![\p{L}\p{N}_])_(?=[^\s_])([^_]+?)(?<=\S)_(?![\p{L}\p{N}_])/gu, '<em>$1</em>')
}

const LANGS: Record<string, CodeLang> = {
  json: 'json', yaml: 'yaml', yml: 'yaml', flowi: 'yaml', xml: 'xml', html: 'xml', sql: 'sql', graphql: 'graphql', gql: 'graphql',
  js: 'javascript', javascript: 'javascript', ts: 'javascript', typescript: 'javascript', py: 'python', python: 'python',
  sh: 'shell', bash: 'shell', zsh: 'shell', shell: 'shell', curl: 'curl', powershell: 'powershell', ps1: 'powershell', http: 'http',
}

function codeBlock(lang: string, body: string[]): string {
  // A language or a callout type is the person's word: only the table's own entries count.
  const known = Object.hasOwn(LANGS, lang.toLowerCase()) ? LANGS[lang.toLowerCase()] : undefined
  const source = body.join('\n')
  const code = known
    ? highlight(source, known).map((s) => (s.cls ? `<span class="${escapeHTML(s.cls)}">${escapeHTML(s.text)}</span>` : escapeHTML(s.text))).join('')
    : escapeHTML(source)
  const word = lang.replace(/[^A-Za-z0-9_+-]/g, '')
  return `<pre${word ? ` data-lang="${word}"` : ''}><code>${code}</code></pre>`
}

// A lit light bulb, for an idea.
const BULB = '<svg class="callout-bulb" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path fill="currentColor" fill-opacity=".3" d="M12 4a5.5 5.5 0 0 0-3.2 10c.8.7 1.4 1.5 1.4 2.4v.6h3.6v-.6c0-.9.6-1.7 1.4-2.4A5.5 5.5 0 0 0 12 4z"/><path d="M10 20h4M11 22.5h2M2 9.5h2M20 9.5h2M4.5 3l1.4 1.4M19.5 3l-1.4 1.4M12 .8v1"/></svg>'

// Callout types as Obsidian and GitHub write them, each with the look it takes and its mark; and two of Flowi's own,
// formula and idea.
const CALLOUTS: Record<string, [tone: string, mark: string]> = {
  note: ['info', 'ⓘ'], info: ['info', 'ⓘ'], abstract: ['info', '≡'], summary: ['info', '≡'], tldr: ['info', '≡'], todo: ['info', '☐'],
  tip: ['tip', '✦'], hint: ['tip', '✦'], important: ['tip', '✦'],
  success: ['ok', '✓'], check: ['ok', '✓'], done: ['ok', '✓'],
  question: ['warn', '?'], help: ['warn', '?'], faq: ['warn', '?'], warning: ['warn', '⚠'], caution: ['warn', '⚠'], attention: ['warn', '⚠'],
  failure: ['bad', '✗'], fail: ['bad', '✗'], missing: ['bad', '✗'], danger: ['bad', '✗'], error: ['bad', '✗'], bug: ['bad', '✗'],
  example: ['example', '≡'], quote: ['quote', '❝'], cite: ['quote', '❝'],
  formula: ['example', 'ƒ'], idea: ['idea', BULB],
}

// No two parts of these can take the same space: Before, a long line took time with the square of its length.
const FENCE = /^ {0,3}(`{3,}|~{3,})([^`]*)$/
const HEADING = /^ {0,3}(#{1,6})\s(.*)$/
const RULE = /^ {0,3}([-*_])(?:\s*\1){2,}\s*$/
const QUOTE = /^ {0,3}>\s?(.*)$/
const ITEM = /^(\s*)([-*+]|\d{1,9}[.)])(\s+)(.*)$/
const TABLE_RULE = /^\s*(\|\s*)?:?-+:?\s*(\|\s*:?-+:?\s*)*(\|\s*)?$/

// The heading's text without the space around it or the closing marks it may be written with.
function headingText(rest: string): string {
  const text = rest.trim()
  let end = text.length
  while (text[end - 1] === '#') end--
  return end < text.length && /\s/.test(text[end - 1] ?? '') ? text.slice(0, end).trimEnd() : text
}

const indentOf = (line: string) => line.length - line.trimStart().length
const startsTable = (lines: string[], i: number) => lines[i].includes('|') && i + 1 < lines.length && lines[i + 1].includes('|') && TABLE_RULE.test(lines[i + 1])
const startsBlock = (lines: string[], i: number) =>
  FENCE.test(lines[i]) || HEADING.test(lines[i]) || RULE.test(lines[i]) || QUOTE.test(lines[i]) || ITEM.test(lines[i]) || startsTable(lines, i)

// A line break in the text is a line break on screen, as Obsidian shows it. A backslash before one is dropped.
const runOn = (lines: string[]) => lines.map((l, k) => inline((k < lines.length - 1 ? l.replace(/\\$/, '') : l).trim())).join('<br>\n')

function cellsOf(line: string): string[] {
  const inner = line.trim().replace(/^\|/, '').replace(/(?<!\\)\|$/, '')
  return inner.split(/(?<!\\)\|/).map((c) => c.trim().replace(/\\\|/g, '|'))
}

function table(out: string[], lines: string[], i: number): number {
  const align = cellsOf(lines[i + 1]).map((c) => (c.endsWith(':') ? (c.startsWith(':') ? ' class="mid"' : ' class="end"') : ''))
  const row = (cells: string[], tag: 'th' | 'td') => `<tr>${cells.map((c, k) => `<${tag}${align[k] ?? ''}>${inline(c)}</${tag}>`).join('')}</tr>`
  out.push('<table>', `<thead>${row(cellsOf(lines[i]), 'th')}</thead>`, '<tbody>')
  for (i += 2; i < lines.length && lines[i].includes('|') && lines[i].trim() !== ''; i++) out.push(row(cellsOf(lines[i]), 'td'))
  out.push('</tbody>', '</table>')
  return i
}

function quote(out: string[], lines: string[], i: number, depth: number): number {
  const inner: string[] = []
  for (; i < lines.length && QUOTE.test(lines[i]); i++) inner.push(QUOTE.exec(lines[i])![1])
  const head = /^\[!([A-Za-z]+)\]([-+]?)\s*(.*)$/.exec(inner[0] ?? '')
  if (!head) {
    out.push(`<blockquote>${blocks(inner, depth + 1, true)}</blockquote>`)
    return i
  }
  const [, type, fold, title] = head
  const [tone, mark] = Object.hasOwn(CALLOUTS, type.toLowerCase()) ? CALLOUTS[type.toLowerCase()] : CALLOUTS.note
  const name = title || type[0].toUpperCase() + type.slice(1).toLowerCase()
  const heading = `<span class="callout-mark" aria-hidden="true">${mark}</span> ${inline(name)}`
  const body = blocks(inner.slice(1), depth + 1, false)
  if (fold) out.push(`<details class="callout c-${tone}"${fold === '+' ? ' open' : ''}><summary class="callout-title">${heading}</summary>${body}</details>`)
  else out.push(`<div class="callout c-${tone}"><p class="callout-title">${heading}</p>${body}</div>`)
  return i
}

// One list: the items at the first item's indent, each with the deeper lines under it read as their own blocks.
function list(out: string[], lines: string[], i: number, depth: number): number {
  const first = ITEM.exec(lines[i])!
  const base = first[1].length
  const ordered = /\d/.test(first[2])
  const start = ordered ? parseInt(first[2], 10) : 1
  out.push(ordered ? (start === 1 ? '<ol>' : `<ol start="${start}">`) : '<ul>')
  while (i < lines.length) {
    const item = ITEM.exec(lines[i])
    if (!item || item[1].length !== base || /\d/.test(item[2]) !== ordered || RULE.test(lines[i])) break
    const content = base + item[2].length + item[3].length
    const under: string[] = []
    for (i++; i < lines.length; i++) {
      if (lines[i].trim() === '') {
        // A blank line stays in the item when deeper text follows it.
        const next = lines.slice(i + 1).find((l) => l.trim() !== '')
        if (next === undefined || indentOf(next) <= base) break
        under.push('')
      } else if (indentOf(lines[i]) > base) under.push(lines[i].slice(Math.min(indentOf(lines[i]), content)))
      else break
    }
    // The plain lines right under an item are more of its text; what follows them is read as blocks of its own.
    let more = 0
    while (more < under.length && under[more].trim() !== '' && !startsBlock(under, more)) more++
    const task = /^\[([ xX])\]\s+(.*)$/.exec(item[4])
    const text = runOn([task ? task[2] : item[4], ...under.slice(0, more)])
    const box = task ? `<input type="checkbox" disabled${task[1] === ' ' ? '' : ' checked'}> ` : ''
    const rest = under.slice(more)
    out.push(`<li${task ? ` class="task${task[1] === ' ' ? '' : ' done'}"` : ''}>${box}${text}${rest.length ? blocks(rest, depth + 1, false) : ''}</li>`)
    // A blank line between two items of the same list does not end it.
    let j = i
    while (j < lines.length && lines[j].trim() === '') j++
    const next = j < lines.length ? ITEM.exec(lines[j]) : null
    if (next && next[1].length === base && /\d/.test(next[2]) === ordered) i = j
  }
  out.push(ordered ? '</ol>' : '</ul>')
  return i
}

// bare leaves a single paragraph without its <p>, as a one-line quote is written.
function blocks(lines: string[], depth: number, bare: boolean): string {
  if (depth > MAX_DEPTH) return escapeHTML(lines.join('\n'))
  const out: string[] = []
  for (let i = 0; i < lines.length; ) {
    const line = lines[i]
    const fence = FENCE.exec(line)
    const heading = HEADING.exec(line)
    if (line.trim() === '') {
      i++
    } else if (fence) {
      const close = new RegExp(`^ {0,3}${fence[1][0]}{${fence[1].length},}\\s*$`)
      const body: string[] = []
      for (i++; i < lines.length && !close.test(lines[i]); i++) body.push(lines[i])
      i++
      out.push(codeBlock(fence[2].trim().split(/\s+/)[0] ?? '', body))
    } else if (heading) {
      // A page has its own h1, so # is an h2 and so on; the sixth level shares the last tag and is told apart by class.
      const level = heading[1].length
      const tag = `h${Math.min(level + 1, 6)}`
      out.push(`<${tag}${level === 6 ? ' class="h6"' : ''}>${inline(headingText(heading[2]))}</${tag}>`)
      i++
    } else if (RULE.test(line)) {
      out.push('<hr>')
      i++
    } else if (QUOTE.test(line)) {
      i = quote(out, lines, i, depth)
    } else if (ITEM.test(line)) {
      i = list(out, lines, i, depth)
    } else if (startsTable(lines, i)) {
      i = table(out, lines, i)
    } else {
      const from = i
      do i++
      while (i < lines.length && lines[i].trim() !== '' && !startsBlock(lines, i))
      out.push(`<p>${runOn(lines.slice(from, i))}</p>`)
    }
  }
  if (bare && out.length === 1 && out[0].startsWith('<p>')) return out[0].slice(3, -4)
  return out.join('\n')
}

export function renderMarkdown(source: string): string {
  return blocks(source.replace(/\r\n?/g, '\n').split('\n'), 0, false)
}
