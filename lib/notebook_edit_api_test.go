// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"errors"
	"os"
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/internal/notebook"
)

func TestNotebooksNeeds_Given_a_request_Then_it_lists_the_values_the_block_must_give(t *testing.T) {
	// Before: a person had to open the request, read its address and body, and know that {{email}} was a name a block
	// gives with "with:"; a missing one was found when the run said so.
	w, c, _ := notebookWorkspace(t, signInNotebook)

	needs, err := w.Notebooks().Needs(c, "", "request", "auth/login", notebook.End)

	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(needs, func(n NotebookNeed) bool { return n.Name == "email" })
	if i < 0 || needs[i].Where == "" || needs[i].FromEnv {
		t.Errorf("needs = %+v", needs)
	}
}

func TestNotebooksNeeds_Given_an_earlier_block_that_extracts_a_name_Then_it_is_offered(t *testing.T) {
	// Before: a later block's value had to be typed as {{blocks.login.token}} by someone who knew the login extracts a token.
	w, c, _ := notebookWorkspace(t, signInNotebook)

	needs, err := w.Notebooks().Needs(c, "sign-in", "request", "auth/verify", notebook.End)

	if err != nil {
		t.Fatal(err)
	}
	got := map[string][]string{}
	for _, n := range needs {
		got[n.Name] = n.Suggest
	}
	if !slices.Equal(got["token"], []string{"{{blocks.login.token}}"}) || !slices.Equal(got["subject"], []string{"{{blocks.login.subject}}"}) || len(got["code"]) != 0 {
		t.Errorf("suggestions = %+v", got)
	}
}

func TestNotebooksNeeds_Given_a_block_that_is_not_above_Then_it_is_not_offered(t *testing.T) {
	// Before: n/a. A block can only use what a block above it left.
	w, c, _ := notebookWorkspace(t, signInNotebook)

	needs, err := w.Notebooks().Needs(c, "sign-in", "request", "auth/verify", 0)

	if err != nil {
		t.Fatal(err)
	}
	for _, n := range needs {
		if len(n.Suggest) > 0 {
			t.Errorf("%s offered %v for a block above the login", n.Name, n.Suggest)
		}
	}
}

func TestNotebooksSetBlock_Given_a_form_Then_the_block_is_rewritten_and_the_rest_of_the_page_is_not(t *testing.T) {
	// Before: changing what a block sends meant editing YAML by hand inside a Markdown page.
	w, c, file := notebookWorkspace(t, signInNotebook)

	err := w.Notebooks().SetBlock(c, "sign-in", 0, NotebookBlockEdit{Name: "login", Kind: "request", Target: "auth/login", Version: "2",
		Values: map[string]string{"email": "grace@example.com"}, Expect: "200", Assert: []string{"status == 200"}})

	if err != nil {
		t.Fatal(err)
	}
	got, _ := os.ReadFile(file)
	want := strings.Replace(signInNotebook, "  email: a@example.com\n", "  email: grace@example.com\nexpect: \"200\"\nassert:\n  - status == 200\n", 1)
	if string(got) != want {
		t.Errorf("got:\n%s\nwant:\n%s", got, want)
	}
}

func TestNotebooksSetBlock_Given_a_check_that_cannot_be_read_Then_nothing_is_written(t *testing.T) {
	// Before: n/a. A wrong check is refused when it is written, with the reason, and the page is left as it was.
	w, c, file := notebookWorkspace(t, signInNotebook)

	err := w.Notebooks().SetBlock(c, "sign-in", 0, NotebookBlockEdit{Kind: "request", Target: "auth/login", Assert: []string{"status =="}})

	if !errors.Is(err, ErrNotebookBlock) {
		t.Fatalf("err = %v", err)
	}
	if got, _ := os.ReadFile(file); string(got) != signInNotebook {
		t.Error("the page was changed")
	}
}

func TestNotebooksRun_Given_expect_and_assert_that_hold_Then_the_block_passes_and_the_page_lists_them(t *testing.T) {
	// Before: a block could not check its answer without changing the request, for everyone who sends it.
	w, c, _ := notebookWorkspace(t, signInNotebook)
	if err := w.Notebooks().SetBlock(c, "sign-in", 0, NotebookBlockEdit{Name: "login", Kind: "request", Target: "auth/login", Version: "2",
		Values: map[string]string{"email": "a@example.com"}, Expect: "200", Assert: []string{"status == 200", "response.body.user.id != empty"}}); err != nil {
		t.Fatal(err)
	}

	run, err := w.Notebooks().Run(context.Background(), c, "sign-in", NotebookRunOptions{Env: "local", Only: []int{0}})

	if err != nil {
		t.Fatal(err)
	}
	if run.Passed != 1 || run.Failed != 0 {
		t.Fatalf("results %+v\n%s", run.Results, run.Page)
	}
	// Before: a screen had to read the page back to show a block's body and checks.
	if r := run.Results[0]; r.Body == "" || r.Lang != "json" || !slices.ContainsFunc(r.Checks, func(c NotebookCheck) bool { return c.Name == "status == 200" && c.Status == "passed" }) {
		t.Errorf("result %+v", r)
	}
	for _, line := range []string{"expect: 200", "status == 200", "response.body.user.id != empty"} {
		if !strings.Contains(run.Page, line) {
			t.Errorf("the page does not show the check %q:\n%s", line, run.Page)
		}
	}
}

func TestNotebooksRun_Given_an_expect_the_answer_does_not_meet_Then_the_block_fails_and_says_what_it_got(t *testing.T) {
	w, c, _ := notebookWorkspace(t, signInNotebook)
	if err := w.Notebooks().SetBlock(c, "sign-in", 0, NotebookBlockEdit{Name: "login", Kind: "request", Target: "auth/login", Version: "2",
		Values: map[string]string{"email": "a@example.com"}, Expect: "404"}); err != nil {
		t.Fatal(err)
	}

	run, err := w.Notebooks().Run(context.Background(), c, "sign-in", NotebookRunOptions{Env: "local", Only: []int{0}})

	if err != nil {
		t.Fatal(err)
	}
	if run.Failed != 1 || !strings.Contains(run.Page, "got 200") {
		t.Errorf("results %+v\n%s", run.Results, run.Page)
	}
}

func TestNotebooksRun_Given_an_assert_that_is_false_Then_the_block_fails_and_the_request_is_unchanged(t *testing.T) {
	w, c, _ := notebookWorkspace(t, signInNotebook)
	if err := w.Notebooks().SetBlock(c, "sign-in", 0, NotebookBlockEdit{Name: "login", Kind: "request", Target: "auth/login", Version: "2",
		Values: map[string]string{"email": "a@example.com"}, Assert: []string{"status == 500"}}); err != nil {
		t.Fatal(err)
	}
	target, _ := w.Requests().Find("auth/login", string(c))
	_, before, _ := w.requestFor(target)

	run, err := w.Notebooks().Run(context.Background(), c, "sign-in", NotebookRunOptions{Env: "local", Only: []int{0}})

	if err != nil {
		t.Fatal(err)
	}
	if run.Failed != 1 || !strings.Contains(run.Page, "status == 500") {
		t.Errorf("results %+v\n%s", run.Results, run.Page)
	}
	if _, after, _ := w.requestFor(target); len(after.Versions[1].Assert) != len(before.Versions[1].Assert) || after.Versions[1].Expect != before.Versions[1].Expect {
		t.Error("the block's checks were added to the request")
	}
}

func TestNotebooksAddBlock_Given_a_position_Then_the_block_goes_there_and_its_index_is_returned(t *testing.T) {
	w, c, _ := notebookWorkspace(t, signInNotebook)

	index, err := w.Notebooks().AddBlock(c, "sign-in", 0, NotebookBlockEdit{Name: "again", Kind: "request", Target: "auth/login", Values: map[string]string{"email": "x@example.com"}}, "Once more:")

	if err != nil {
		t.Fatal(err)
	}
	page, _ := w.Notebooks().Read(c, "sign-in")
	if index != 1 || len(page.Blocks) != 3 || page.Blocks[1].Name != "again" || page.Blocks[1].Values["email"] != "x@example.com" || !strings.Contains(page.Text, "Once more:") {
		t.Errorf("index %d, blocks %+v\n%s", index, page.Blocks, page.Text)
	}
}

func TestNotebooksRemoveBlock_Given_a_block_Then_it_is_gone_and_the_others_keep_their_text(t *testing.T) {
	w, c, _ := notebookWorkspace(t, signInNotebook)

	if err := w.Notebooks().RemoveBlock(c, "sign-in", 1); err != nil {
		t.Fatal(err)
	}

	page, _ := w.Notebooks().Read(c, "sign-in")
	if len(page.Blocks) != 1 || page.Blocks[0].Name != "login" || !strings.Contains(page.Text, "That is all.") {
		t.Errorf("blocks %+v\n%s", page.Blocks, page.Text)
	}
}

func TestNotebooksNew_Given_steps_Then_each_gets_a_block_whose_inputs_are_filled_from_the_ones_above(t *testing.T) {
	// Before: a new notebook was an empty file; every block, its name and its values were typed by hand.
	w := demoWorkspace(t)
	c := w.Collections().List()[0].Manifest.ID

	page, err := w.Notebooks().New(c, "login-steps", "First login", NotebookSteps, []NotebookStep{
		{Kind: "request", Target: "auth/login"}, {Kind: "request", Target: "auth/verify"}})

	if err != nil {
		t.Fatal(err)
	}
	if len(page.Blocks) != 2 || page.Blocks[0].Name != "login" || page.Blocks[1].Name != "verify" {
		t.Fatalf("blocks %+v\n%s", page.Blocks, page.Text)
	}
	if v := page.Blocks[1].Values; v["token"] != "{{blocks.login.token}}" || v["subject"] != "{{blocks.login.subject}}" {
		t.Errorf("verify takes %+v", v)
	}
	if _, ok := page.Blocks[0].Values["email"]; !ok || page.Blocks[0].Problem != "" || page.Blocks[1].Problem != "" || !strings.HasPrefix(page.Text, "# First login\n") {
		t.Errorf("login %+v\n%s", page.Blocks[0], page.Text)
	}
}

func TestNotebooksNew_Given_a_name_that_is_taken_Then_it_is_refused(t *testing.T) {
	w, c, _ := notebookWorkspace(t, signInNotebook)

	_, err := w.Notebooks().New(c, "sign-in", "Again", NotebookBlank, nil)

	if !errors.Is(err, ErrNotebookExists) {
		t.Errorf("err = %v", err)
	}
}

func TestNotebooksNew_Given_the_blank_style_Then_it_has_a_title_and_no_block(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0].Manifest.ID

	page, err := w.Notebooks().New(c, "empty", "Empty", NotebookBlank, []NotebookStep{{Kind: "request", Target: "auth/login"}})

	if err != nil {
		t.Fatal(err)
	}
	if len(page.Blocks) != 0 || !strings.HasPrefix(page.Text, "# Empty\n") {
		t.Errorf("%+v\n%s", page.Blocks, page.Text)
	}
}

func TestNotebooksNew_Given_the_how_to_style_Then_it_says_what_the_request_needs(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0].Manifest.ID

	page, err := w.Notebooks().New(c, "call-login", "Call login", NotebookHowTo, []NotebookStep{{Kind: "request", Target: "auth/login"}, {Kind: "request", Target: "auth/verify"}})

	if err != nil {
		t.Fatal(err)
	}
	if len(page.Blocks) != 1 || !strings.Contains(page.Text, "It needs:") || !strings.Contains(page.Text, "- `email`") {
		t.Errorf("%+v\n%s", page.Blocks, page.Text)
	}
}

func TestNotebooksTargets_Given_a_collection_Then_its_requests_and_flows_are_listed_by_path_with_the_method(t *testing.T) {
	// Before: a screen that offered the requests and flows to put in a block had to read the collection itself.
	w, c, _ := notebookWorkspace(t, signInNotebook)

	got, err := w.Notebooks().Targets(c)

	if err != nil {
		t.Fatal(err)
	}
	i := slices.IndexFunc(got, func(x NotebookTarget) bool { return x.Path == "auth/login" })
	if i < 0 || got[i].Kind != "request" || got[i].Method != "POST" || !slices.IsSortedFunc(got, func(a, b NotebookTarget) int { return strings.Compare(a.Path, b.Path) }) {
		t.Errorf("targets = %+v", got)
	}
	// Before: what a request leaves for the blocks below was known only after it had been sent.
	if i >= 0 && !slices.Contains(got[i].Gives, "token") {
		t.Errorf("login gives %v, want token among them", got[i].Gives)
	}
}

func TestNotebooksAddStep_Given_a_request_Then_a_block_is_added_named_after_it_with_what_the_one_above_left(t *testing.T) {
	// Before: adding a block meant writing its YAML, its name and each value by hand.
	w, c, _ := notebookWorkspace(t, signInNotebook)

	index, err := w.Notebooks().AddStep(c, "sign-in", 1, NotebookStep{Kind: "request", Target: "auth/verify"})

	if err != nil {
		t.Fatal(err)
	}
	page, _ := w.Notebooks().Read(c, "sign-in")
	b := page.Blocks[index]
	if index != 2 || b.Name != "verify" || b.Values["token"] != "{{blocks.login.token}}" || b.Problem != "" {
		t.Errorf("index %d block %+v", index, b)
	}
}

func TestNotebooksAddStep_Given_the_end_of_the_page_Then_the_block_goes_last(t *testing.T) {
	w, c, _ := notebookWorkspace(t, signInNotebook)

	index, err := w.Notebooks().AddStep(c, "sign-in", -1, NotebookStep{Kind: "request", Target: "auth/verify"})

	if err != nil || index != 2 {
		t.Fatalf("index %d err %v", index, err)
	}
}

func TestNotebooksEditIn_Given_a_draft_Then_each_edit_returns_text_and_the_saved_file_is_untouched(t *testing.T) {
	// Before: every edit wrote the file, so a block added on the page could not be looked at, undone or left unsaved.
	w, c, file := notebookWorkspace(t, signInNotebook)
	nb := w.Notebooks()

	added, index, errAdd := nb.AddStepIn(c, signInNotebook, notebook.End, NotebookStep{Kind: "request", Target: "auth/login"})
	set, errSet := nb.SetBlockIn(added, index, NotebookBlockEdit{Kind: "request", Target: "auth/login", Name: "again", Values: map[string]string{"email": "z@example.com"}, Expect: "200"})
	removed, errRemove := nb.RemoveBlockIn(set, 0)

	onDisk, _ := os.ReadFile(file)
	if errAdd != nil || errSet != nil || errRemove != nil || index != 2 {
		t.Fatalf("add %v set %v remove %v index %d", errAdd, errSet, errRemove, index)
	}
	if got := nb.Preview("sign-in", set); len(got.Blocks) != 3 || got.Blocks[2].Name != "again" || got.Blocks[2].Expect != "200" || got.Blocks[2].Values["email"] != "z@example.com" {
		t.Errorf("after the set: %+v", got.Blocks)
	}
	if got := nb.Preview("sign-in", removed); len(got.Blocks) != 2 || got.Blocks[0].Name != "verify" && got.Blocks[0].Target != "auth/verify" {
		t.Errorf("after the remove: %+v", got.Blocks)
	}
	if string(onDisk) != signInNotebook {
		t.Errorf("the saved page changed:\n%s", onDisk)
	}
}

func TestNotebooksNeedsIn_Given_a_draft_with_an_earlier_block_Then_its_values_are_offered(t *testing.T) {
	// Before: Needs read the saved page, so a block added and not yet saved was not offered to the blocks below it.
	w, c, _ := notebookWorkspace(t, signInNotebook)
	draft := "```flowi\nname: first\nrequest: auth/login\nversion: \"2\"\nwith:\n  email: a@example.com\n```\n"

	needs, err := w.Notebooks().NeedsIn(c, draft, "request", "auth/verify", notebook.End)

	var token NotebookNeed
	for _, n := range needs {
		if n.Name == "token" {
			token = n
		}
	}
	if err != nil || !slices.Contains(token.Suggest, "{{blocks.first.token}}") {
		t.Fatalf("err %v token %+v", err, token)
	}
}
