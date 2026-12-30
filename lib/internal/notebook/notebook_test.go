// SPDX-License-Identifier: Apache-2.0

package notebook

import (
	"strings"
	"testing"
)

const page = "# Orders runbook\n\nFirst make an order:\n\n```flowi\nname: create\nrequest: orders/create\nwith:\n  email: ada@example.com\n  qty: 2\n```\n\nThen read it back:\n\n```flowi\nrequest: orders/get\nwith:\n  orderId: \"{{blocks.create.orderId}}\"\n```\n\n```sh\ncurl example.com   # not a block\n```\n\nThe end.\n"

func TestParse_Given_a_page_Then_it_finds_the_blocks_in_order_with_their_lines(t *testing.T) {
	nb := Parse(page)

	blocks := nb.Blocks()

	if len(blocks) != 2 {
		t.Fatalf("want 2 blocks, got %+v", blocks)
	}
	first, second := blocks[0], blocks[1]
	if first.Name != "create" || first.Request != "orders/create" || first.Line != 5 || first.Index != 0 || first.With["email"] != "ada@example.com" || first.With["qty"] != "2" || first.Problem != "" {
		t.Errorf("first = %+v", first)
	}
	if second.Request != "orders/get" || second.Line != 15 || second.Index != 1 || second.With["orderId"] != "{{blocks.create.orderId}}" {
		t.Errorf("second = %+v", second)
	}
}

func TestSource_Given_a_parsed_page_Then_it_is_written_back_exactly(t *testing.T) {
	// Before: n/a. A notebook is a page a person writes; reading it must never change it.
	for _, src := range []string{page, "", "no blocks", "```flowi\nrequest: a\n```", "text\r\n```flowi\r\nrequest: a\r\n```\r\nmore\r\n", "~~~flowi\nrequest: a\n~~~\n", "```flowi\nrequest: a\n"} {
		if got := Parse(src).Source(); got != src {
			t.Errorf("Parse(%q).Source() = %q", src, got)
		}
		if got := Parse(src).Render(nil); got != src && !strings.HasSuffix(src, "```") && !strings.Contains(src, "request: a\n") {
			t.Errorf("Render(nil) of %q = %q", src, got)
		}
	}
}

func TestRender_Given_no_results_Then_a_page_with_closed_blocks_is_unchanged(t *testing.T) {
	if got := Parse(page).Render(nil); got != page {
		t.Errorf("got %q", got)
	}
}

func TestRender_Given_a_result_Then_it_goes_under_its_block_and_a_second_run_replaces_it(t *testing.T) {
	nb := Parse(page)

	first := nb.Render(map[int]Result{0: {Status: "passed", Summary: "201 in 120 ms", Code: "{\"id\": 7}", Lang: "json"}})
	second := Parse(first).Render(map[int]Result{0: {Status: "failed", Summary: "500 in 30 ms"}})

	if !strings.Contains(first, "```\n"+resultOpen+"\n> ✓ 201 in 120 ms") || !strings.Contains(first, "```json\n{\"id\": 7}\n```") {
		t.Errorf("first:\n%s", first)
	}
	if strings.Count(second, resultOpen) != 1 || strings.Contains(second, "201 in 120 ms") || !strings.Contains(second, "> ✗ 500 in 30 ms") {
		t.Errorf("a second run must replace the first result, got:\n%s", second)
	}
	// the page around it is as the person wrote it
	if !strings.HasPrefix(second, "# Orders runbook\n\nFirst make an order:\n\n```flowi\nname: create") || !strings.HasSuffix(second, "The end.\n") {
		t.Errorf("the text around the block changed:\n%s", second)
	}
}

func TestRender_Given_a_result_for_one_block_Then_the_result_of_another_is_kept(t *testing.T) {
	nb := Parse(page)
	both := nb.Render(map[int]Result{0: {Status: "passed", Summary: "first"}, 1: {Status: "passed", Summary: "second"}})

	again := Parse(both).Render(map[int]Result{1: {Status: "failed", Summary: "second again"}})

	if !strings.Contains(again, "> ✓ first") || !strings.Contains(again, "> ✗ second again") || strings.Contains(again, "> ✓ second\n") {
		t.Errorf("got:\n%s", again)
	}
}

func TestRender_Given_a_body_with_backticks_Then_it_cannot_close_its_block_early(t *testing.T) {
	nb := Parse("```flowi\nrequest: a\n```\n")

	out := nb.Render(map[int]Result{0: {Status: "passed", Summary: "ok", Code: "```\n<script>alert(1)</script>\n```", Lang: "text"}})

	if !strings.Contains(out, "````text\n```\n<script>alert(1)</script>\n```\n````") {
		t.Errorf("got:\n%s", out)
	}
	if got := len(Parse(out).Blocks()); got != 1 {
		t.Errorf("the result made %d blocks", got)
	}
}

func TestRender_Given_a_result_with_pipes_and_line_breaks_Then_a_table_cell_stays_one_cell(t *testing.T) {
	out := Parse("```flowi\nrequest: a\n```\n").Render(map[int]Result{0: {Status: "passed", Summary: "ok", Values: map[string]string{"k": "a|b\nc"}}})

	if !strings.Contains(out, "| `k` | a\\|b c |") {
		t.Errorf("got:\n%s", out)
	}
}

func TestParse_Given_blocks_that_cannot_run_Then_each_says_why_and_the_others_are_still_read(t *testing.T) {
	tests := []struct{ name, src, problem string }{
		{"names nothing", "```flowi\nwith: {a: 1}\n```", "names no request or flow"},
		{"names both", "```flowi\nrequest: a\nflow: b\n```", "both a request and a flow"},
		{"bad yaml", "```flowi\nrequest: [a\n```", "not valid YAML"},
		{"unknown key", "```flowi\nrequest: a\nwhen: now\n```", "does not know when"},
		{"bad name", "```flowi\nname: 1x\nrequest: a\n```", "is not a word"},
		{"flow with with", "```flowi\nflow: f\nwith: {a: 1}\n```", "takes inputs"},
		{"request with inputs", "```flowi\nrequest: r\ninputs: {a: 1}\n```", "takes with"},
		{"not closed", "```flowi\nrequest: a\n", "not closed"},
	}
	for _, c := range tests {
		t.Run(c.name, func(t *testing.T) {
			src := c.src + "\n\n```flowi\nrequest: fine\n```\n"
			if c.name == "not closed" {
				src = c.src // a fence that is not closed runs to the end of the page, as in any Markdown reader
			}
			blocks := Parse(src).Blocks()

			if len(blocks) < 1 || !strings.Contains(blocks[0].Problem, c.problem) {
				t.Fatalf("blocks = %+v, want a problem containing %q", blocks, c.problem)
			}
			if c.name != "not closed" && (len(blocks) != 2 || blocks[1].Problem != "" || blocks[1].Request != "fine") {
				t.Errorf("the block after it must still be read: %+v", blocks)
			}
		})
	}
}

func TestParse_Given_two_blocks_with_the_same_name_Then_the_second_has_a_problem(t *testing.T) {
	blocks := Parse("```flowi\nname: a\nrequest: x\n```\n```flowi\nname: a\nrequest: y\n```\n").Blocks()

	if blocks[0].Problem != "" || !strings.Contains(blocks[1].Problem, `"a" is already the name of the block at line 1`) {
		t.Errorf("blocks = %+v", blocks)
	}
}

func TestParse_Given_a_code_block_in_another_language_or_inline_backticks_Then_it_is_not_a_block(t *testing.T) {
	src := "```yaml\nrequest: a\n```\n\nUse ```flowi``` inside a sentence.\n\n    ```flowi\n    request: b\n    ```\n"

	if got := Parse(src).Blocks(); len(got) != 0 {
		t.Errorf("blocks = %+v", got)
	}
}

func TestResolve_Given_references_to_blocks_that_ran_Then_their_values_are_put_in(t *testing.T) {
	done := map[string]Lookup{"create": {Status: 201, Outputs: map[string]any{"orderId": "o-7"}, Body: map[string]any{"items": []any{map[string]any{"id": float64(3)}}, "customer": map[string]any{"email": "a@b.c"}}}}

	got, err := Resolve("{{blocks.create.orderId}}/{{ blocks.create.status }}/{{blocks.create.body.items[0].id}}/{{blocks.create.body.customer.email}}", done)

	if err != nil || got != "o-7/201/3/a@b.c" {
		t.Errorf("got %q, %v", got, err)
	}
}

func TestResolve_Given_a_reference_that_cannot_be_filled_Then_it_is_an_error_naming_it(t *testing.T) {
	done := map[string]Lookup{"create": {Outputs: map[string]any{"orderId": "o-7"}, Body: map[string]any{"a": map[string]any{}}}}
	for _, c := range []struct{ text, want string }{
		{"{{blocks.other.x}}", `the block "other" has not run`},
		{"{{blocks.create.missing}}", `has no value "missing"`},
		{"{{blocks.create.body.a}}", `has no value "body.a"`},
		{"{{blocks.create.body.nope.deeper}}", `has no value`},
		{"{{blocks.create.body.items[9]}}", `has no value`},
	} {
		got, err := Resolve(c.text, done)

		if err == nil || !strings.Contains(err.Error(), c.want) || got != c.text {
			t.Errorf("Resolve(%q) = %q, %v; want the text unchanged and an error containing %q", c.text, got, err, c.want)
		}
	}
}

func TestResolve_Given_text_without_references_Then_it_is_unchanged(t *testing.T) {
	for _, s := range []string{"", "plain", "{{email}}", "{{vars.x}}", "{{ nodes.a.b }}"} {
		if got, err := Resolve(s, nil); got != s || err != nil {
			t.Errorf("Resolve(%q) = %q, %v", s, got, err)
		}
	}
}
