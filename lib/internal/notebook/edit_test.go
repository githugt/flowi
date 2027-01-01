// SPDX-License-Identifier: Apache-2.0

package notebook

import (
	"reflect"
	"strings"
	"testing"
)

func TestParse_Given_expect_and_assert_Then_the_block_carries_them(t *testing.T) {
	// Before: a block could only name what to run and what to give it; a check of the answer had to be written into the
	// request, which changes it for everyone who uses it.
	src := "```flowi\nrequest: orders/get\nexpect: 404\nassert:\n  - status == 404\n  - response.body.error != empty\n```\n"

	b := Parse(src).Blocks()[0]

	if b.Problem != "" || b.Expect != "404" || !reflect.DeepEqual(b.Assert, []string{"status == 404", "response.body.error != empty"}) {
		t.Errorf("block = %+v", b)
	}
}

func TestParse_Given_a_bad_expect_or_assert_or_one_on_a_flow_Then_the_block_says_why(t *testing.T) {
	// Before: n/a. A wrong check must be told when the page is read, not after the request has been sent.
	for name, src := range map[string]string{
		"status":   "```flowi\nrequest: a\nexpect: teapot\n```\n",
		"assert":   "```flowi\nrequest: a\nassert:\n  - status ==\n```\n",
		"for flow": "```flowi\nflow: f\nexpect: 200\n```\n",
	} {
		if p := Parse(src).Blocks()[0].Problem; p == "" {
			t.Errorf("%s: no problem for %q", name, src)
		}
	}
}

func TestBlockYAML_Given_a_block_Then_it_reads_back_as_the_same_block(t *testing.T) {
	// Before: n/a. A form writes the block, so what it writes must mean what the form showed.
	in := Block{Name: "create", Request: "orders/create", Version: "2", Env: "staging",
		With:   map[string]string{"email": "ada@example.com", "qty": "2", "id": "{{blocks.login.id}}", "note": "a: b # c"},
		Expect: "2xx", Assert: []string{`response.body.total > 0`, `status != 500`}}

	out := Parse("```flowi\n" + in.YAML() + "```\n").Blocks()[0]

	in.Index, in.Line = 0, 1
	if !reflect.DeepEqual(in, out) {
		t.Errorf("wrote:\n%s\nread %+v\nwant %+v", in.YAML(), out, in)
	}
}

func TestReplaceBlock_Given_a_block_edited_Then_only_that_block_changes(t *testing.T) {
	nb := Parse(page)

	edited := nb.Blocks()[1]
	edited.With = map[string]string{"orderId": "7"}
	got, err := nb.ReplaceBlock(1, edited)

	if err != nil {
		t.Fatal(err)
	}
	want := strings.Replace(page, "  orderId: \"{{blocks.create.orderId}}\"\n", "  orderId: \"7\"\n", 1)
	if got.Source() != want {
		t.Errorf("got:\n%s\nwant:\n%s", got.Source(), want)
	}
}

func TestReplaceBlock_Given_a_block_that_is_not_there_Then_it_is_an_error(t *testing.T) {
	if _, err := Parse(page).ReplaceBlock(9, Block{Request: "a"}); err == nil {
		t.Error("no error")
	}
}

func TestInsertBlock_Given_a_position_Then_the_block_goes_there_with_blank_lines_around_it(t *testing.T) {
	// Before: n/a. Adding a block by hand meant knowing where the fence went and leaving a blank line.
	nb := Parse(page)

	got, err := nb.InsertBlock(0, Block{Name: "pay", Request: "orders/pay"}, "Then pay it:")

	if err != nil {
		t.Fatal(err)
	}
	blocks := got.Blocks()
	if len(blocks) != 3 || blocks[1].Name != "pay" || blocks[2].Request != "orders/get" {
		t.Fatalf("blocks %+v\n%s", blocks, got.Source())
	}
	if !strings.Contains(got.Source(), "```\n\nThen pay it:\n\n```flowi\nname: pay\n") {
		t.Errorf("the text around it is wrong:\n%s", got.Source())
	}
}

func TestInsertBlock_Given_End_Then_the_block_goes_last_whatever_the_page_ends_with(t *testing.T) {
	for name, src := range map[string]string{"empty": "", "no newline": "# T", "newline": "# T\n", "blank": "# T\n\n"} {
		got, err := Parse(src).InsertBlock(End, Block{Request: "a/b"}, "")

		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		blocks := got.Blocks()
		if len(blocks) != 1 || blocks[0].Request != "a/b" || strings.Contains(got.Source(), "\n\n\n") {
			t.Errorf("%s: %+v\n%q", name, blocks, got.Source())
		}
	}
}

func TestInsertBlock_Given_a_block_with_a_result_Then_the_new_block_goes_under_the_result(t *testing.T) {
	src := "```flowi\nrequest: a\n```\n<!-- flowi:result -->\n> ✓ 200\n<!-- /flowi:result -->\n\nend\n"

	got, err := Parse(src).InsertBlock(0, Block{Request: "b"}, "")

	if err != nil {
		t.Fatal(err)
	}
	if i, j := strings.Index(got.Source(), "<!-- /flowi:result -->"), strings.Index(got.Source(), "request: b"); i < 0 || j < i {
		t.Errorf("the new block split the result from its block:\n%s", got.Source())
	}
}

func TestRemoveBlock_Given_a_block_with_a_result_Then_both_go_and_the_text_stays(t *testing.T) {
	src := "intro\n\n```flowi\nrequest: a\n```\n<!-- flowi:result -->\n> ✓ 200\n<!-- /flowi:result -->\n\nend\n"

	got, err := Parse(src).RemoveBlock(0)

	if err != nil {
		t.Fatal(err)
	}
	if len(got.Blocks()) != 0 || strings.Contains(got.Source(), "flowi:result") || !strings.Contains(got.Source(), "intro") || !strings.Contains(got.Source(), "end") {
		t.Errorf("source:\n%s", got.Source())
	}
}

func TestNotebookSegments_Given_blocks_and_results_Then_text_and_blocks_come_in_order_with_their_saved_result(t *testing.T) {
	// Before: a screen had to find the blocks in the text itself, and the saved results with them.
	src := "# Title\n\n```flowi\nrequest: a/b\n```\n<!-- flowi:result -->\n> ✓ 200\n<!-- /flowi:result -->\n\nAfter.\n"

	got := Parse(src).Segments()

	if len(got) != 3 || got[0].Block != -1 || got[1].Block != 0 || got[1].Saved != "> ✓ 200" || got[2].Text != "\nAfter.\n" {
		t.Errorf("segments = %+v", got)
	}
}
