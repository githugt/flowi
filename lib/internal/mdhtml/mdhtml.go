// SPDX-License-Identifier: Apache-2.0

// Package mdhtml turns the Markdown that people write in notebooks and request notes into HTML for a page that is read
// outside Flowi. It reads a small, safe subset: headings, paragraphs, nested and task lists, quotes and callouts, fenced
// code, tables, rules, and inline code, bold, italic, struck out and highlighted text and links, the same as the app's
// renderer (app/frontend/src/lib/format/markdown.ts). Everything is escaped before anything is added, so HTML written in the text
// is shown as text and never runs, and a link is kept only when it goes to http, https or mailto.
package mdhtml

import (
	"html"
	"regexp"
	"strconv"
	"strings"
	"unicode"
	"unicode/utf8"
)

// How deep quotes, callouts and lists nest (past it the text is shown as written), and the longest paragraph whose
// emphasis marks are read, so that no text makes rendering stall.
const (
	maxDepth  = 8
	maxInline = 20_000
)

// Render returns the HTML for md.
func Render(md string) string {
	return blocks(strings.Split(strings.ReplaceAll(strings.ReplaceAll(md, "\r\n", "\n"), "\r", "\n"), "\n"), 0)
}

func blocks(lines []string, depth int) string {
	if depth > maxDepth {
		return html.EscapeString(strings.Join(lines, "\n")) + "\n"
	}
	var out strings.Builder
	for i := 0; i < len(lines); {
		line := lines[i]
		switch {
		case strings.TrimSpace(line) == "":
			i++
		case fenceOf(line) != "":
			i = codeBlock(&out, lines, i)
		case heading.MatchString(line):
			m := heading.FindStringSubmatch(line)
			n := itoa(len(m[1]))
			out.WriteString("<h" + n + ">" + inline(strings.TrimSpace(m[2])) + "</h" + n + ">\n")
			i++
		case isRule(line):
			out.WriteString("<hr>\n")
			i++
		case isQuote(line):
			i = quote(&out, lines, i, depth)
		case listItem.MatchString(line):
			i = list(&out, lines, i, depth)
		case isTable(lines, i):
			i = table(&out, lines, i)
		default:
			i = paragraph(&out, lines, i)
		}
	}
	return out.String()
}

var (
	heading  = regexp.MustCompile(`^ {0,3}(#{1,6})\s+(.*?)(?:\s+#+)?\s*$`)
	listItem = regexp.MustCompile(`^(\s*)([-*+]|\d{1,9}[.)])(\s+)(.*)$`)
	taskItem = regexp.MustCompile(`^\[([ xX])\]\s+(.*)$`)
	callout  = regexp.MustCompile(`^\[!([A-Za-z]+)\]([-+]?)\s*(.*)$`)
	tableSep = regexp.MustCompile(`^\s*\|?\s*:?-+:?\s*(\|\s*:?-+:?\s*)*\|?\s*$`)
)

// isRule says the line is three or more of one of - * _ (spaces allowed between).
func isRule(line string) bool {
	t := strings.ReplaceAll(strings.TrimSpace(line), " ", "")
	if len(t) < 3 || strings.Trim(t, t[:1]) != "" {
		return false
	}
	return t[0] == '-' || t[0] == '*' || t[0] == '_'
}

func isQuote(line string) bool { return strings.HasPrefix(strings.TrimSpace(line), ">") }

func itoa(n int) string { return strconv.Itoa(n) }

// fenceOf is the fence (``` or ~~~, three or more) a line opens a code block with, or "".
func fenceOf(line string) string {
	t := strings.TrimLeft(line, " ")
	if len(line)-len(t) > 3 {
		return ""
	}
	for _, c := range []string{"`", "~"} {
		n := 0
		for n < len(t) && t[n:n+1] == c {
			n++
		}
		if n >= 3 {
			return strings.Repeat(c, n)
		}
	}
	return ""
}

func codeBlock(out *strings.Builder, lines []string, i int) int {
	fence := fenceOf(lines[i])
	info := strings.TrimSpace(strings.TrimLeft(strings.TrimSpace(lines[i]), fence[:1]))
	lang := ""
	if f := strings.Fields(info); len(f) > 0 {
		lang = f[0]
	}
	i++
	var body []string
	for ; i < len(lines); i++ {
		if t := strings.TrimSpace(lines[i]); strings.HasPrefix(t, fence) && strings.Trim(t, fence[:1]) == "" {
			i++
			break
		}
		body = append(body, lines[i])
	}
	class := ""
	if lang != "" {
		class = ` class="language-` + html.EscapeString(safeWord(lang)) + `"`
	}
	out.WriteString("<pre><code" + class + ">" + html.EscapeString(strings.Join(body, "\n")) + "</code></pre>\n")
	return i
}

var wordChars = regexp.MustCompile(`[^A-Za-z0-9_+-]`)

func safeWord(s string) string { return wordChars.ReplaceAllString(s, "") }

// bulb is a lit light bulb, the mark of an idea.
const bulb = `<svg class="callout-bulb" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.8" stroke-linecap="round" stroke-linejoin="round"><path fill="currentColor" fill-opacity=".3" d="M12 4a5.5 5.5 0 0 0-3.2 10c.8.7 1.4 1.5 1.4 2.4v.6h3.6v-.6c0-.9.6-1.7 1.4-2.4A5.5 5.5 0 0 0 12 4z"/><path d="M10 20h4M11 22.5h2M2 9.5h2M20 9.5h2M4.5 3l1.4 1.4M19.5 3l-1.4 1.4M12 .8v1"/></svg>`

// calloutLooks are the callout types as Obsidian and GitHub write them, each with the tone it takes and its mark; and
// two of Flowi's own, formula and idea.
var calloutLooks = map[string][2]string{ //nolint:gochecknoglobals // a fixed table, never changed
	"note": {"info", "ⓘ"}, "info": {"info", "ⓘ"}, "abstract": {"info", "≡"}, "summary": {"info", "≡"}, "tldr": {"info", "≡"}, "todo": {"info", "☐"},
	"tip": {"tip", "✦"}, "hint": {"tip", "✦"}, "important": {"tip", "✦"},
	"success": {"ok", "✓"}, "check": {"ok", "✓"}, "done": {"ok", "✓"},
	"question": {"warn", "?"}, "help": {"warn", "?"}, "faq": {"warn", "?"}, "warning": {"warn", "⚠"}, "caution": {"warn", "⚠"}, "attention": {"warn", "⚠"},
	"failure": {"bad", "✗"}, "fail": {"bad", "✗"}, "missing": {"bad", "✗"}, "danger": {"bad", "✗"}, "error": {"bad", "✗"}, "bug": {"bad", "✗"},
	"example": {"example", "≡"}, "quote": {"quote", "❝"}, "cite": {"quote", "❝"},
	"formula": {"example", "ƒ"}, "idea": {"idea", bulb},
}

func quote(out *strings.Builder, lines []string, i, depth int) int {
	var inner []string
	for ; i < len(lines) && isQuote(lines[i]); i++ {
		t := strings.TrimPrefix(strings.TrimSpace(lines[i]), ">")
		inner = append(inner, strings.TrimPrefix(t, " "))
	}
	head := callout.FindStringSubmatch(inner[0])
	if head == nil {
		out.WriteString("<blockquote>\n" + blocks(inner, depth+1) + "</blockquote>\n")
		return i
	}
	kind, fold, title := strings.ToLower(head[1]), head[2], head[3]
	look, ok := calloutLooks[kind]
	if !ok {
		look = calloutLooks["note"]
	}
	if title == "" {
		title = strings.ToUpper(kind[:1]) + kind[1:]
	}
	name := `<span aria-hidden="true">` + look[1] + "</span> " + inline(title)
	body := blocks(inner[1:], depth+1)
	if fold == "" {
		out.WriteString(`<div class="callout c-` + look[0] + `">` + "\n" + `<p class="callout-title">` + name + "</p>\n" + body + "</div>\n")
		return i
	}
	open := ""
	if fold == "+" {
		open = " open"
	}
	out.WriteString(`<details class="callout c-` + look[0] + `"` + open + ">\n" + `<summary class="callout-title">` + name + "</summary>\n" + body + "</details>\n")
	return i
}

func indentOf(line string) int { return len(line) - len(strings.TrimLeft(line, " \t")) }

func ordered(marker string) bool { return marker[0] >= '0' && marker[0] <= '9' }

// list writes one list: the items at the first item's indent, each with the deeper lines under it read as their own blocks.
func list(out *strings.Builder, lines []string, i, depth int) int {
	first := listItem.FindStringSubmatch(lines[i])
	base, numbered := len(first[1]), ordered(first[2])
	tag, start := "ul", ""
	if numbered {
		tag = "ol"
		if n, err := strconv.Atoi(strings.TrimRight(first[2], ".)")); err == nil && n != 1 {
			start = ` start="` + itoa(n) + `"`
		}
	}
	sameList := func(line string) bool {
		m := listItem.FindStringSubmatch(line)
		return m != nil && len(m[1]) == base && ordered(m[2]) == numbered && !isRule(line)
	}
	out.WriteString("<" + tag + start + ">\n")
	for i < len(lines) && sameList(lines[i]) {
		item := listItem.FindStringSubmatch(lines[i])
		content := base + len(item[2]) + len(item[3])
		var under []string
		for i++; i < len(lines); i++ {
			if strings.TrimSpace(lines[i]) == "" {
				// A blank line stays in the item when deeper text follows it.
				if next := nextText(lines, i); next == len(lines) || indentOf(lines[next]) <= base {
					break
				}
				under = append(under, "")
				continue
			}
			if indentOf(lines[i]) <= base {
				break
			}
			under = append(under, lines[i][min(indentOf(lines[i]), content):])
		}
		// The plain lines right under an item are more of its text; what follows them is read as blocks of its own.
		more := 0
		for more < len(under) && strings.TrimSpace(under[more]) != "" && !startsBlock(under, more) {
			more++
		}
		class, box, first := "", "", item[4]
		if task := taskItem.FindStringSubmatch(first); task != nil {
			class, box, first = ` class="task"`, `<input type="checkbox" disabled> `, task[2]
			if task[1] != " " {
				class, box = ` class="task done"`, `<input type="checkbox" disabled checked> `
			}
		}
		text := box + runOn(append([]string{first}, under[:more]...))
		nested := ""
		if more < len(under) {
			nested = "\n" + blocks(under[more:], depth+1)
		}
		out.WriteString("<li" + class + ">" + text + nested + "</li>\n")
		// A blank line between two items of the same list does not end it.
		if next := nextText(lines, i); next < len(lines) && sameList(lines[next]) {
			i = next
		}
	}
	out.WriteString("</" + tag + ">\n")
	return i
}

// nextText is the index of the first line from i that is not blank, or len(lines).
func nextText(lines []string, i int) int {
	for i < len(lines) && strings.TrimSpace(lines[i]) == "" {
		i++
	}
	return i
}

func isTable(lines []string, i int) bool {
	return i+1 < len(lines) && strings.Contains(lines[i], "|") && strings.Contains(lines[i+1], "|") && tableSep.MatchString(lines[i+1])
}

func cells(line string) []string {
	line = strings.ReplaceAll(strings.TrimSpace(line), `\|`, "\x01")
	line = strings.TrimPrefix(line, "|")
	line = strings.TrimSuffix(line, "|")
	parts := strings.Split(line, "|")
	for j := range parts {
		parts[j] = strings.ReplaceAll(strings.TrimSpace(parts[j]), "\x01", "|")
	}
	return parts
}

func table(out *strings.Builder, lines []string, i int) int {
	var align []string
	for _, c := range cells(lines[i+1]) {
		class := ""
		if strings.HasSuffix(c, ":") {
			class = ` class="end"`
			if strings.HasPrefix(c, ":") {
				class = ` class="mid"`
			}
		}
		align = append(align, class)
	}
	row := func(line, tag string) {
		out.WriteString("<tr>")
		for k, c := range cells(line) {
			class := ""
			if k < len(align) {
				class = align[k]
			}
			out.WriteString("<" + tag + class + ">" + inline(c) + "</" + tag + ">")
		}
		out.WriteString("</tr>")
	}
	out.WriteString("<table>\n<thead>")
	row(lines[i], "th")
	out.WriteString("</thead>\n<tbody>\n")
	for i += 2; i < len(lines) && strings.Contains(lines[i], "|") && strings.TrimSpace(lines[i]) != ""; i++ {
		row(lines[i], "td")
		out.WriteString("\n")
	}
	out.WriteString("</tbody>\n</table>\n")
	return i
}

// startsBlock says line i begins something other than the text of a paragraph.
func startsBlock(lines []string, i int) bool {
	l := lines[i]
	return fenceOf(l) != "" || heading.MatchString(l) || isRule(l) || listItem.MatchString(l) || isQuote(l) || isTable(lines, i)
}

func paragraph(out *strings.Builder, lines []string, i int) int {
	var parts []string
	for ; i < len(lines); i++ {
		l := lines[i]
		if (strings.TrimSpace(l) == "" || startsBlock(lines, i)) && len(parts) > 0 {
			break
		}
		parts = append(parts, l)
	}
	out.WriteString("<p>" + runOn(parts) + "</p>\n")
	return i
}

// runOn is the lines of one paragraph or item. A line break in the text is a line break on the page, as Obsidian shows
// it; a backslash before one is dropped.
func runOn(lines []string) string {
	out := make([]string, len(lines))
	for k, l := range lines {
		if k < len(lines)-1 {
			l = strings.TrimSuffix(l, `\`)
		}
		out[k] = inline(strings.TrimSpace(l))
	}
	return strings.Join(out, "<br>\n")
}

var (
	codeSpan = regexp.MustCompile("(?s)``(.+?)``|`([^`]+)`")
	escaped  = regexp.MustCompile("\\\\([\\\\`*_~=\\[\\]()#>!|+.-])")
	link     = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s\x00]+)\)`)
	held     = regexp.MustCompile(`\x00(\d+)\x00`)
)

// inline escapes text and then marks up code, links and emphasis in the escaped text.
func inline(s string) string {
	// What must not be read again (code, links, escaped characters) is set aside and put back at the end.
	var aside []string
	hold := func(h string) string {
		aside = append(aside, h)
		return "\x00" + itoa(len(aside)-1) + "\x00"
	}
	s = strings.ReplaceAll(s, "\x00", "")
	s = codeSpan.ReplaceAllStringFunc(s, func(m string) string {
		p := codeSpan.FindStringSubmatch(m)
		return hold("<code>" + html.EscapeString(strings.TrimSpace(p[1])+p[2]) + "</code>")
	})
	s = escaped.ReplaceAllStringFunc(s, func(m string) string { return hold(html.EscapeString(m[1:])) })
	s = html.EscapeString(s)
	s = link.ReplaceAllStringFunc(s, func(m string) string {
		parts := link.FindStringSubmatch(m)
		url := html.UnescapeString(parts[2])
		if !safeURL(url) {
			return parts[1]
		}
		return hold(`<a href="`+html.EscapeString(url)+`" rel="noopener noreferrer">`) + parts[1] + hold("</a>")
	})
	if len(s) <= maxInline {
		s = emphasis(s)
	}
	// Held pieces can hold others (code inside a link), so put back until none are left.
	for strings.Contains(s, "\x00") {
		s = held.ReplaceAllStringFunc(s, func(m string) string {
			n, _ := strconv.Atoi(strings.Trim(m, "\x00"))
			return aside[n]
		})
	}
	return s
}

// apart says a mark may sit next to r: not a letter or digit, and not one of also. 0 is the start or end of the text.
func apart(also string) func(rune) bool {
	return func(r rune) bool {
		return r == 0 || !unicode.IsLetter(r) && !unicode.IsNumber(r) && !strings.ContainsRune(also, r)
	}
}

func anyRune(rune) bool { return true }

func emphasis(s string) string {
	s = span(s, "***", "<strong><em>", "</em></strong>", anyRune, anyRune)
	s = span(s, "**", "<strong>", "</strong>", anyRune, anyRune)
	s = span(s, "__", "<strong>", "</strong>", apart("_"), apart("_"))
	s = span(s, "~~", "<del>", "</del>", anyRune, anyRune)
	// Not between letters or other = signs: "a==1 and b==2" is a comparison, not a highlight.
	s = span(s, "==", "<mark>", "</mark>", apart("="), apart("="))
	s = span(s, "*", "<em>", "</em>", apart("*"), func(r rune) bool { return r != '*' })
	return span(s, "_", "<em>", "</em>", apart("_"), apart("_"))
}

// span wraps the text between two of mark in open and end. A mark opens before a character that is not a space and closes
// after one; before and after say what may stand outside the two marks.
func span(s, mark, open, end string, before, after func(rune) bool) string {
	var out strings.Builder
	var last rune // the character before s
	for {
		i := strings.Index(s, mark)
		if i < 0 {
			break
		}
		if i > 0 {
			last, _ = utf8.DecodeLastRuneInString(s[:i])
		}
		rest := s[i+len(mark):]
		if j := strings.Index(rest, mark); j > 0 && before(last) {
			inner, tail := rest[:j], rest[j+len(mark):]
			first, _ := utf8.DecodeRuneInString(inner)
			final, _ := utf8.DecodeLastRuneInString(inner)
			next, size := utf8.DecodeRuneInString(tail)
			if size == 0 {
				next = 0
			}
			if !unicode.IsSpace(first) && !unicode.IsSpace(final) && first != rune(mark[0]) && (mark != "==" || !strings.Contains(inner, "=")) && after(next) {
				out.WriteString(s[:i] + open + inner + end)
				s, last = tail, '>'
				continue
			}
		}
		out.WriteString(s[:i+1])
		last, s = rune(s[i]), s[i+1:]
	}
	out.WriteString(s)
	return out.String()
}

func safeURL(u string) bool {
	l := strings.ToLower(u)
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "mailto:") || strings.HasPrefix(u, "#")
}
