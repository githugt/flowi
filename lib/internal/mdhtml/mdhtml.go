// SPDX-License-Identifier: Apache-2.0

// Package mdhtml turns the Markdown that people write in notebooks and request notes into HTML for a page that is read
// outside Flowi. It reads a small, safe subset: headings, paragraphs, lists, block quotes, fenced code, tables, rules,
// and inline code, bold, italic and links. Everything is escaped before anything is added, so HTML written in the text
// is shown as text and never runs, and a link is kept only when it goes to http, https or mailto.
package mdhtml

import (
	"html"
	"regexp"
	"strconv"
	"strings"
)

// Render returns the HTML for md.
func Render(md string) string {
	var out strings.Builder
	lines := strings.Split(strings.ReplaceAll(strings.ReplaceAll(md, "\r\n", "\n"), "\r", "\n"), "\n")
	for i := 0; i < len(lines); {
		line := lines[i]
		switch {
		case strings.TrimSpace(line) == "":
			i++
		case fenceOf(line) != "":
			i = codeBlock(&out, lines, i)
		case heading.MatchString(line):
			m := heading.FindStringSubmatch(line)
			n := len(m[1])
			out.WriteString("<h" + itoa(n) + ">" + inline(strings.TrimSpace(m[2])) + "</h" + itoa(n) + ">\n")
			i++
		case isRule(line):
			out.WriteString("<hr>\n")
			i++
		case strings.HasPrefix(strings.TrimSpace(line), ">"):
			i = quote(&out, lines, i)
		case listItem.MatchString(line):
			i = list(&out, lines, i)
		case isTable(lines, i):
			i = table(&out, lines, i)
		default:
			i = paragraph(&out, lines, i)
		}
	}
	return out.String()
}

var (
	heading  = regexp.MustCompile(`^(#{1,6})\s+(.*?)\s*#*\s*$`)
	listItem = regexp.MustCompile(`^\s*([-*+]|\d+[.)])\s+(.*)$`)
	tableSep = regexp.MustCompile(`^\s*\|?\s*:?-{2,}:?\s*(\|\s*:?-{2,}:?\s*)*\|?\s*$`)
)

// isRule says the line is three or more of one of - * _ (spaces allowed between).
func isRule(line string) bool {
	t := strings.ReplaceAll(strings.TrimSpace(line), " ", "")
	if len(t) < 3 || strings.Trim(t, t[:1]) != "" {
		return false
	}
	return t[0] == '-' || t[0] == '*' || t[0] == '_'
}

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

func quote(out *strings.Builder, lines []string, i int) int {
	var inner []string
	for ; i < len(lines) && strings.HasPrefix(strings.TrimSpace(lines[i]), ">"); i++ {
		t := strings.TrimPrefix(strings.TrimSpace(lines[i]), ">")
		inner = append(inner, strings.TrimPrefix(t, " "))
	}
	out.WriteString("<blockquote>\n" + Render(strings.Join(inner, "\n")) + "</blockquote>\n")
	return i
}

func list(out *strings.Builder, lines []string, i int) int {
	ordered := regexp.MustCompile(`^\s*\d`).MatchString(lines[i])
	tag := "ul"
	if ordered {
		tag = "ol"
	}
	out.WriteString("<" + tag + ">\n")
	for i < len(lines) {
		m := listItem.FindStringSubmatch(lines[i])
		if m == nil {
			break
		}
		out.WriteString("<li>" + inline(m[2]) + "</li>\n")
		i++
	}
	out.WriteString("</" + tag + ">\n")
	return i
}

func isTable(lines []string, i int) bool {
	return i+1 < len(lines) && strings.Contains(lines[i], "|") && tableSep.MatchString(lines[i+1]) && strings.Contains(lines[i+1], "-")
}

func cells(line string) []string {
	line = strings.TrimSpace(line)
	line = strings.TrimPrefix(line, "|")
	line = strings.TrimSuffix(line, "|")
	parts := strings.Split(line, "|")
	for j := range parts {
		parts[j] = strings.TrimSpace(parts[j])
	}
	return parts
}

func table(out *strings.Builder, lines []string, i int) int {
	out.WriteString("<table>\n<thead><tr>")
	for _, c := range cells(lines[i]) {
		out.WriteString("<th>" + inline(c) + "</th>")
	}
	out.WriteString("</tr></thead>\n<tbody>\n")
	for i += 2; i < len(lines) && strings.Contains(lines[i], "|") && strings.TrimSpace(lines[i]) != ""; i++ {
		out.WriteString("<tr>")
		for _, c := range cells(lines[i]) {
			out.WriteString("<td>" + inline(c) + "</td>")
		}
		out.WriteString("</tr>\n")
	}
	out.WriteString("</tbody>\n</table>\n")
	return i
}

func paragraph(out *strings.Builder, lines []string, i int) int {
	var parts []string
	for ; i < len(lines); i++ {
		l := lines[i]
		if strings.TrimSpace(l) == "" || fenceOf(l) != "" || heading.MatchString(l) || isRule(l) || listItem.MatchString(l) || strings.HasPrefix(strings.TrimSpace(l), ">") || isTable(lines, i) {
			break
		}
		parts = append(parts, strings.TrimSpace(l))
	}
	if len(parts) == 0 { // a line that starts nothing else but is not a paragraph start either: take it whole
		parts = []string{strings.TrimSpace(lines[i])}
		i++
	}
	out.WriteString("<p>" + inline(strings.Join(parts, "\n")) + "</p>\n")
	return i
}

var (
	codeSpan = regexp.MustCompile("`([^`]+)`")
	bold     = regexp.MustCompile(`\*\*([^*]+)\*\*`)
	italic   = regexp.MustCompile(`(^|[^*\w])\*([^*\s][^*]*)\*`)
	link     = regexp.MustCompile(`\[([^\]]+)\]\(([^)\s]+)\)`)
)

// inline escapes text and then marks up code, bold, italic and links in the escaped text.
func inline(s string) string {
	var spans []string
	s = codeSpan.ReplaceAllStringFunc(s, func(m string) string {
		spans = append(spans, "<code>"+html.EscapeString(m[1:len(m)-1])+"</code>")
		return "\x00" + itoa(len(spans)-1) + "\x00"
	})
	s = html.EscapeString(s)
	s = link.ReplaceAllStringFunc(s, func(m string) string {
		parts := link.FindStringSubmatch(m)
		url := html.UnescapeString(parts[2])
		if !safeURL(url) {
			return parts[1]
		}
		return `<a href="` + html.EscapeString(url) + `" rel="noopener noreferrer">` + parts[1] + "</a>"
	})
	s = bold.ReplaceAllString(s, "<strong>$1</strong>")
	s = italic.ReplaceAllString(s, "$1<em>$2</em>")
	for j, span := range spans {
		s = strings.Replace(s, "\x00"+itoa(j)+"\x00", span, 1)
	}
	return s
}

func safeURL(u string) bool {
	l := strings.ToLower(u)
	return strings.HasPrefix(l, "http://") || strings.HasPrefix(l, "https://") || strings.HasPrefix(l, "mailto:") || strings.HasPrefix(u, "#")
}
