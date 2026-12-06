// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// loginKeeping is the fixture's login whose extracted token is kept in the given place ("" keeps it for the send).
func loginKeeping(keep string) model.RequestVersion {
	v := extractingLogin(model.Hooks{})
	v.Extract = []model.Extraction{{Name: "token", From: "body", Path: "$.data.token", Keep: keep}}
	return v
}

// readerOf is a request that passes only when {{token}} is readable in its post-hook, by name and as saved.token.
func readerOf(check string) model.RequestVersion {
	v := get("/echo/x")
	v.Hooks = model.Hooks{Post: []model.HookStep{inlineHook(assertNode("read", check))}}
	return v
}

func sendKeeping(t *testing.T, f *fixture, login model.Request) {
	t.Helper()
	in := f.input(login)
	in.With = map[string]string{"email": "a@example.com"}
	if res, _ := f.send(in); res.Status != StatusPassed {
		t.Fatalf("login: status %s, diags %v", res.Status, res.Diags)
	}
}

// Before: an extracted value lived only in the send that took it, so a second request had no way to read the id the
// first one created: {{example_id}} was "not set".
func TestSend_Given_an_extract_kept_for_the_collection_When_another_request_is_sent_Then_it_reads_the_value(t *testing.T) {
	f := newFixture(t)
	f.saved = NewSaved()
	login := f.addRequest("auth/login", loginKeeping(model.KeepCollection))
	reader := f.addRequest("echo/reader", readerOf(`token == "t-1" and saved.token == "t-1" and vars.token == "t-1"`))
	sendKeeping(t, f, login)

	res, _ := f.send(f.input(reader))

	if res.Status != StatusPassed {
		t.Fatalf("status %s, diags %v", res.Status, res.Diags)
	}
}

func TestSend_Given_an_extract_kept_globally_When_another_request_is_sent_Then_it_reads_the_value(t *testing.T) {
	f := newFixture(t)
	f.saved = NewSaved()
	login := f.addRequest("auth/login", loginKeeping(model.KeepGlobal))
	reader := f.addRequest("echo/reader", readerOf(`token == "t-1"`))
	sendKeeping(t, f, login)

	res, _ := f.send(f.input(reader))

	if res.Status != StatusPassed {
		t.Fatalf("status %s, diags %v", res.Status, res.Diags)
	}
}

func TestSend_Given_an_extract_kept_for_the_request_Then_only_that_request_reads_it_on_its_next_send(t *testing.T) {
	f := newFixture(t)
	f.saved = NewSaved()
	login := f.addRequest("auth/login", loginKeeping(model.KeepRequest))
	other := f.addRequest("echo/reader", readerOf(`token == "t-1"`))
	sendKeeping(t, f, login)

	otherRes, _ := f.send(f.input(other))
	kept := f.saved.View(f.coll().Manifest.ID, login.ID)["token"]

	if otherRes.Status != StatusFailed || !hasCode(otherRes.Diags, diag.CodeTemplateUndefined) {
		t.Fatalf("another request: status %s, diags %v", otherRes.Status, otherRes.Diags)
	}
	if kept != "t-1" {
		t.Fatalf("the request's own view holds %v", kept)
	}
}

func TestSend_Given_an_extract_without_keep_Then_no_other_request_reads_it(t *testing.T) {
	f := newFixture(t)
	f.saved = NewSaved()
	login := f.addRequest("auth/login", loginKeeping(""))
	reader := f.addRequest("echo/reader", readerOf(`token == "t-1"`))
	sendKeeping(t, f, login)

	res, _ := f.send(f.input(reader))

	if res.Status != StatusFailed || !hasCode(res.Diags, diag.CodeTemplateUndefined) {
		t.Fatalf("status %s, diags %v", res.Status, res.Diags)
	}
}

func TestSend_Given_a_kept_value_and_a_step_variable_of_the_same_name_Then_the_step_wins(t *testing.T) {
	f := newFixture(t)
	f.saved = NewSaved()
	f.saved.Keep(model.KeepGlobal, "", "", "token", "old")
	v := get("/echo/x")
	v.Hooks = model.Hooks{Post: []model.HookStep{inlineHook(setNode("shadow", "vars.token", "fresh"), assertNode("read", `token == "fresh" and saved.token == "old"`))}}
	r := f.addRequest("echo/reader", v)

	res, _ := f.send(f.input(r))

	if res.Status != StatusPassed {
		t.Fatalf("status %s, diags %v", res.Status, res.Diags)
	}
}

func TestSend_Given_a_set_value_kept_for_the_collection_When_another_request_is_sent_Then_it_reads_the_value(t *testing.T) {
	f := newFixture(t)
	f.saved = NewSaved()
	setter := get("/echo/x")
	setter.Hooks = model.Hooks{Post: []model.HookStep{inlineHook(model.Node{ID: "remember", Type: "set",
		Values: []model.SetValue{{Name: "token", From: "literal", Value: "from-set", Keep: model.KeepCollection}}})}}
	a := f.addRequest("echo/setter", setter)
	b := f.addRequest("echo/reader", readerOf(`token == "from-set"`))
	if res, _ := f.send(f.input(a)); res.Status != StatusPassed {
		t.Fatalf("setter: status %s, diags %v", res.Status, res.Diags)
	}

	res, _ := f.send(f.input(b))

	if res.Status != StatusPassed {
		t.Fatalf("status %s, diags %v", res.Status, res.Diags)
	}
}

func TestSaved_View_Given_values_in_every_place_Then_the_nearer_one_wins_and_List_says_where_each_is(t *testing.T) {
	s := NewSaved()
	s.Keep(model.KeepGlobal, "", "", "id", "g")
	s.Keep(model.KeepCollection, "c1", "", "id", "c")
	s.Keep(model.KeepRequest, "c1", "r1", "id", "r")
	s.Keep(model.KeepGlobal, "", "", "only_global", 1)

	own, other, elsewhere := s.View("c1", "r1"), s.View("c1", "r2"), s.View("c2", "")
	listed := s.List("c1", "r1")

	if own["id"] != "r" || other["id"] != "c" || elsewhere["id"] != "g" {
		t.Fatalf("own %v, other %v, elsewhere %v", own, other, elsewhere)
	}
	var scopes []string
	for _, v := range listed {
		scopes = append(scopes, v.Scope+":"+v.Name)
	}
	want := []string{"request:id", "collection:id", "global:id", "global:only_global"}
	if !slices.Equal(scopes, want) {
		t.Fatalf("listed %v, want %v", scopes, want)
	}
}

func TestSaved_Forget_and_Clear_Then_values_are_gone(t *testing.T) {
	s := NewSaved()
	s.Keep(model.KeepGlobal, "", "", "a", 1)
	s.Keep(model.KeepCollection, "c1", "", "b", 2)
	s.Keep(model.KeepRequest, "c1", "r1", "c", 3)
	s.Keep(model.KeepCollection, "c2", "", "d", 4)

	forgot := s.Forget(model.KeepGlobal, "", "", "a")
	cleared := s.Clear("c1")

	if !forgot || cleared != 2 || len(s.View("c1", "r1")) != 0 || s.View("c2", "")["d"] != 4 {
		t.Fatalf("forgot %v, cleared %d, c1 %v, c2 %v", forgot, cleared, s.View("c1", "r1"), s.View("c2", ""))
	}
}

func TestSaved_Given_a_nil_store_Then_nothing_is_kept_and_nothing_breaks(t *testing.T) {
	var s *Saved

	kept := s.Keep(model.KeepGlobal, "", "", "a", 1)

	if kept || len(s.View("c", "r")) != 0 || len(s.List("c", "r")) != 0 || s.Clear("") != 0 {
		t.Fatal("a nil store holds nothing")
	}
}

// A flow reads what a send kept: the flow scope has the same saved.<name> and bare fallback as a request.
func TestRun_Given_a_value_kept_by_an_earlier_send_Then_a_flow_step_reads_it_bare_and_as_saved(t *testing.T) {
	f := newFixture(t)
	f.saved = NewSaved()
	login := f.addRequest("auth/login", loginKeeping(model.KeepCollection))
	sendKeeping(t, f, login)
	fl := f.addFlow("uses-kept", flowNode("check", "assert", "check", `token == "t-1" and saved.token == "t-1" and vars.token == "t-1"`))

	_, res := runFlow(testCtx(t), t, f.deps(), f.runInput(fl))

	if res.Status != StatusPassed {
		t.Fatalf("status %s, diags %v", res.Status, res.Diags)
	}
}

// A set step in a flow keeps a value for the collection: a later flow run (a fresh run) reads it.
func TestRun_Given_a_set_value_kept_by_one_run_Then_the_next_run_reads_it(t *testing.T) {
	f := newFixture(t)
	f.saved = NewSaved()
	first := f.addFlow("remembers", setValues("remember", model.SetValue{Name: "token", From: "literal", Value: "kept", Keep: model.KeepCollection}))
	second := f.addFlow("recalls", flowNode("check", "assert", "check", `token == "kept"`))
	if _, res := runFlow(testCtx(t), t, f.deps(), f.runInput(first)); res.Status != StatusPassed {
		t.Fatalf("first: status %s, diags %v", res.Status, res.Diags)
	}

	_, res := runFlow(testCtx(t), t, f.deps(), f.runInput(second))

	if res.Status != StatusPassed {
		t.Fatalf("status %s, diags %v", res.Status, res.Diags)
	}
}
