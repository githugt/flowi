// SPDX-License-Identifier: Apache-2.0

package mdhtml

import (
	"strings"
	"testing"
)

func TestRender_Given_markdown_Then_the_html_for_each_block(t *testing.T) {
	tests := []struct{ name, md, want string }{
		{"heading", "## Orders", "<h2>Orders</h2>"},
		{"a line break stays one", "one\ntwo", "<p>one<br>\ntwo</p>"}, // Before: the lines ran together.
		{"bold italic code", "**a** *b* `c<d>`", "<p><strong>a</strong> <em>b</em> <code>c&lt;d&gt;</code></p>"},
		{"link", "[docs](https://example.com/a?b=1&c=2)", `<a href="https://example.com/a?b=1&amp;c=2" rel="noopener noreferrer">docs</a>`},
		{"list", "- a\n- b", "<ul>\n<li>a</li>\n<li>b</li>\n</ul>"},
		{"ordered list", "1. a\n2. b", "<ol>\n<li>a</li>\n<li>b</li>\n</ol>"},
		{"quote", "> note", "<blockquote>\n<p>note</p>\n</blockquote>"},
		{"code block", "```json\n{\"a\": \"<b>\"}\n```", `<pre><code class="language-json">{&#34;a&#34;: &#34;&lt;b&gt;&#34;}</code></pre>`},
		{"table", "| a | b |\n|---|---|\n| 1 | 2 |", "<th>a</th><th>b</th>"},
		{"rule", "---", "<hr>"},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			if got := Render(c.md); !strings.Contains(got, c.want) {
				t.Errorf("Render(%q) = %q, want it to contain %q", c.md, got, c.want)
			}
		})
	}
}

func TestRender_Given_html_in_the_text_Then_it_is_shown_as_text_and_never_runs(t *testing.T) {
	// Before: n/a. A notebook is a file anyone can commit, so what it says must never become markup of the page.
	for _, md := range []string{
		`<script>alert(1)</script>`,
		`text <img src=x onerror=alert(1)> more`,
		`[x](javascript:alert(1))`,
		`[x](data:text/html;base64,AAAA)`,
		"`<script>`",
		"```\n</code></pre><script>alert(1)</script>\n```",
		`| <b>a</b> | b |` + "\n|---|---|\n| <i>1</i> | 2 |",
		"> <script>x</script>",
		"- <script>x</script>",
		"# <script>x</script>",
	} {
		got := Render(md)
		if strings.Contains(got, "<script") || strings.Contains(got, "<img") || strings.Contains(got, "<b>") || strings.Contains(got, "<i>") || strings.Contains(got, "javascript:") || strings.Contains(got, "data:text") {
			t.Errorf("Render(%q) = %q has live markup", md, got)
		}
	}
}

func TestRender_Given_a_code_block_with_a_hostile_language_Then_the_class_is_plain_words(t *testing.T) {
	got := Render("```\"><script>x</script>\ncode\n```")

	if strings.Contains(got, "<script") || strings.Contains(got, `"><`) {
		t.Errorf("got %q", got)
	}
}

func TestRender_Given_more_than_nine_code_spans_in_a_paragraph_Then_each_comes_back_in_its_place(t *testing.T) {
	// Before: the span placeholders were one character, so the tenth was mistaken for the first.
	var md []string
	for _, w := range []string{"a", "b", "c", "d", "e", "f", "g", "h", "i", "j", "k", "l"} {
		md = append(md, "`"+w+"`")
	}

	got := Render(strings.Join(md, " "))

	for _, w := range []string{"a", "j", "k", "l"} {
		if strings.Count(got, "<code>"+w+"</code>") != 1 {
			t.Errorf("span %s: %s", w, got)
		}
	}
}

func TestRender_Given_the_wider_markdown_When_rendered_Then_each_piece_is_marked_up(t *testing.T) {
	// Before: struck out and highlighted text, callouts, nested and task lists showed as typed.
	cases := []struct{ name, md, want string }{
		{"struck and marked", "~~old~~ ==new==", "<del>old</del> <mark>new</mark>"},
		{"underscores and triple", "__a__ _b_ ***c***", "<strong>a</strong> <em>b</em> <strong><em>c</em></strong>"},
		{"comparisons and snake_case", "a==1 and b==2 user_id_field", "<p>a==1 and b==2 user_id_field</p>"},
		{"code and escapes keep their marks", "`**x**` \\*y\\*", "<code>**x**</code> *y*"},
		{"an address keeps its underscores", "[_go_](https://example.test/a_b_c)", `href="https://example.test/a_b_c" rel="noopener noreferrer"><em>go</em></a>`},
		{"nested list", "- a\n  - b\n    1. c", "<li>a\n<ul>\n<li>b\n<ol>\n<li>c</li>"},
		{"later start", "4. d", `<ol start="4">`},
		{"tasks", "- [x] y\n- [ ] n", `<li class="task done"><input type="checkbox" disabled checked> y</li>` + "\n" + `<li class="task"><input type="checkbox" disabled> n</li>`},
		{"callout", "> [!warning] Careful\n> Text", `<div class="callout c-warn">` + "\n" + `<p class="callout-title"><span aria-hidden="true">⚠</span> Careful</p>` + "\n<p>Text</p>"},
		// Before: [!formula] was not known and drew as a note, and there was no callout for an idea.
		{"formula callout", "> [!formula] Area\n> w x h", `<div class="callout c-example">` + "\n" + `<p class="callout-title"><span aria-hidden="true">ƒ</span> Area</p>`},
		{"idea callout", "> [!idea]\n> Cache it", `<div class="callout c-idea">` + "\n" + `<p class="callout-title"><span aria-hidden="true"><svg class="callout-bulb"`},
		{"folding nested callout", "> [!note]\n> > [!tip]- More\n> > hidden", `<details class="callout c-tip">` + "\n" + `<summary class="callout-title">`},
		{"aligned table", "| a | b |\n|:--|--:|\n| x \\| y | 5 |", `<td>x | y</td><td class="end">5</td>`},
		{"marked line breaks", "one  \ntwo\\\nthree", "<p>one<br>\ntwo<br>\nthree</p>"},
		{"item over two lines", "- a\n  more\n- b", "<li>a<br>\nmore</li>"},
		{"quote over two lines", "> a\n> b", "<p>a<br>\nb</p>"},
	}

	for _, c := range cases {
		if got := Render(c.md); !strings.Contains(got, c.want) {
			t.Errorf("%s: Render(%q) = %q, want it to contain %q", c.name, c.md, got, c.want)
		}
	}
}

func TestRender_Given_deep_nesting_Then_it_stops(t *testing.T) {
	got := Render(strings.Repeat(">", 40) + " deep")

	if n := strings.Count(got, "<blockquote>"); n > maxDepth+1 {
		t.Errorf("%d levels of quote", n)
	}
}
