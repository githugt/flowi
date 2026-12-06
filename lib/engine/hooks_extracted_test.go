// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// extractingLogin is the fixture's login with an extract: block and the given hooks.
func extractingLogin(hooks model.Hooks) model.RequestVersion {
	return model.RequestVersion{
		Method: "POST", URL: "{{env.base_url}}/login",
		Body:      model.Body{JSON: `{"email":"{{email}}","password":"{{secret.password}}"}`},
		Variables: []model.KeyValue{{Key: "greeting", Value: "hi"}},
		Extract:   []model.Extraction{{Name: "token", From: "body", Path: "$.data.token"}},
		Hooks:     hooks,
	}
}

func sendLogin(t *testing.T, hooks model.Hooks) SendResult {
	t.Helper()
	f := newFixture(t)
	r := f.addRequest("auth/login", extractingLogin(hooks))
	in := f.input(r)
	in.With = map[string]string{"email": "a@example.com"}

	res, _ := f.send(in)
	return res
}

// Before: the extracted values were in the response pane but no hook could read them: a post-hook that wrote
// {{token}} failed with FLW-TPL-001 "token has no value".
func TestSend_Given_an_extract_When_a_post_hook_reads_the_value_Then_it_is_there_by_name_and_as_extracted(t *testing.T) {
	for _, check := range []string{`token == "t-1"`, `extracted.token == "t-1"`} {
		res := sendLogin(t, model.Hooks{Post: []model.HookStep{inlineHook(assertNode("read", check))}})

		if res.Status != StatusPassed {
			t.Errorf("%s: status %s, diags %v", check, res.Status, res.Diags)
		}
	}
}

func TestSend_Given_an_extract_When_a_pre_hook_reads_the_value_Then_it_is_still_undefined(t *testing.T) {
	// The extract runs after the response, so a pre-hook has nothing to read yet.
	res := sendLogin(t, model.Hooks{Pre: []model.HookStep{inlineHook(assertNode("early", `token == "t-1"`))}})

	if res.Status != StatusFailed || !hasCode(res.Diags, diag.CodeTemplateUndefined) {
		t.Fatalf("status %s, diags %v", res.Status, res.Diags)
	}
}

func TestSend_Given_an_extract_Then_hooks_of_both_phases_still_read_the_requests_variables(t *testing.T) {
	// What the request carries (its variables and the with: values) was readable before and must stay so.
	hooks := model.Hooks{
		Pre:  []model.HookStep{inlineHook(assertNode("pre", `var.greeting == "hi" and with.email == "a@example.com"`))},
		Post: []model.HookStep{inlineHook(assertNode("post", `greeting == "hi" and email == "a@example.com" and status == 200`))},
	}

	res := sendLogin(t, hooks)

	if res.Status != StatusPassed {
		t.Fatalf("status %s, diags %v", res.Status, res.Diags)
	}
}

func TestSend_Given_an_extract_When_a_post_hook_sets_a_variable_of_the_same_name_Then_the_record_keeps_the_value(t *testing.T) {
	// The hook reads a copy: setting vars.token must not touch what the record reports as extracted.
	hooks := model.Hooks{Post: []model.HookStep{inlineHook(setNode("shadow", "vars.token", "other"), assertNode("read", `extracted.token == "t-1"`))}}

	res := sendLogin(t, hooks)

	if res.Status != StatusPassed || res.Record == nil || res.Record.Outputs["token"] != "t-1" {
		t.Fatalf("status %s, outputs %v, diags %v", res.Status, res.Record, res.Diags)
	}
}

// Before: var. held only the request's declared defaults and vars. only what steps had set, so {{vars.greeting}}
// and {{var.email}} (a with: value) failed with FLW-TPL-001 although a bare {{greeting}} and {{email}} worked.
func TestSend_Given_the_catch_all_view_Then_vars_and_var_read_defaults_set_variables_and_with_values(t *testing.T) {
	hooks := model.Hooks{
		Pre: []model.HookStep{inlineHook(
			setNode("mine", "vars.nickname", "ada"),
			assertNode("pre", `vars.greeting == "hi" and var.greeting == "hi" and vars.email == "a@example.com" and var.email == "a@example.com"`),
			assertNode("set", `vars.nickname == "ada" and var.nickname == "ada" and nickname == "ada"`),
		)},
	}

	res := sendLogin(t, hooks)

	if res.Status != StatusPassed {
		t.Fatalf("status %s, diags %v", res.Status, res.Diags)
	}
}

func TestSend_Given_an_extract_Then_vars_and_var_see_it_in_post_hooks_but_not_in_pre_hooks(t *testing.T) {
	post := sendLogin(t, model.Hooks{Post: []model.HookStep{inlineHook(assertNode("read", `vars.token == "t-1" and var.token == "t-1"`))}})
	pre := sendLogin(t, model.Hooks{Pre: []model.HookStep{inlineHook(assertNode("early", `vars.token == "t-1"`))}})

	if post.Status != StatusPassed {
		t.Errorf("post-hook: status %s, diags %v", post.Status, post.Diags)
	}
	if pre.Status != StatusFailed || !hasCode(pre.Diags, diag.CodeTemplateUndefined) {
		t.Errorf("pre-hook: status %s, diags %v", pre.Status, pre.Diags)
	}
}

func TestSend_Given_a_with_value_and_a_default_of_the_same_name_Then_the_with_value_wins_in_the_catch_all(t *testing.T) {
	f := newFixture(t)
	v := extractingLogin(model.Hooks{Pre: []model.HookStep{inlineHook(assertNode("which", `vars.greeting == "hello" and greeting == "hello"`))}})
	r := f.addRequest("auth/login", v)
	in := f.input(r)
	in.With = map[string]string{"email": "a@example.com", "greeting": "hello"}

	res, _ := f.send(in)

	if res.Status != StatusPassed {
		t.Fatalf("status %s, diags %v", res.Status, res.Diags)
	}
}
