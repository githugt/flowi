// SPDX-License-Identifier: Apache-2.0

package mdhtml

import (
	"strings"
	"testing"
)

func TestRender_Given_markdown_Then_the_html_for_each_block(t *testing.T) {
	tests := []struct{ name, md, want string }{
		{"heading", "## Orders", "<h2>Orders</h2>"},
		{"paragraph joins lines", "one\ntwo", "<p>one\ntwo</p>"},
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
