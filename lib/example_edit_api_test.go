// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/examplefile"
)

func newExample(title string, status int, body string) examplefile.File {
	return examplefile.File{Title: title, Scenario: "Success", Status: status, Body: examplefile.BodyRaw(body)}
}

func TestSaveExample_Given_new_examples_When_saved_Then_each_gets_a_free_name_from_its_title(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := w.Requests().Find("auth/login", "")

	first, err1 := w.Examples().Save(target, "", newExample("Name missing", 400, `{"code": 400}`))
	second, err2 := w.Examples().Save(target, "", newExample("Name missing", 400, `{"code": 401}`))

	if err1 != nil || err2 != nil || first != "name-missing" || second != "name-missing-2" {
		t.Fatalf("names %q %q, errors %v %v", first, second, err1, err2)
	}
}

func TestSaveExample_Given_a_second_default_When_saved_Then_the_first_loses_its_mark(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := w.Requests().Find("auth/login", "")
	a := newExample("Created", 201, `{"id": 1}`)
	a.Default = true
	b := newExample("Conflict", 409, `{"code": 409}`)
	b.Default = true
	if _, err := w.Examples().Save(target, "created", a); err != nil {
		t.Fatal(err)
	}

	// Before: nothing marked an example as the default, so the replayer guessed from the statuses.
	_, err := w.Examples().Save(target, "conflict", b)
	list, _ := w.Examples().List(target)

	if err != nil || len(list) < 2 || list[0].Name != "conflict" || !list[0].Default {
		t.Fatalf("list %+v, %v", list, err)
	}
	for _, e := range list[1:] {
		if e.Default {
			t.Errorf("%s is still the default", e.Name)
		}
	}
}

func TestSetDefaultExample_Given_an_empty_name_When_called_Then_no_example_is_the_default(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := w.Requests().Find("auth/login", "")
	a := newExample("Created", 201, `{"id": 1}`)
	a.Default = true
	_, _ = w.Examples().Save(target, "created", a)

	err := w.Examples().SetDefault(target, "")
	list, _ := w.Examples().List(target)

	if err != nil || list[0].Default {
		t.Fatalf("list %+v, %v", list, err)
	}
}

func TestSetDefaultExample_Given_a_name_When_called_Then_that_example_is_the_only_default(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	target, _ := w.Requests().Find("auth/login", "")
	a := newExample("Created", 201, `{"id": 1}`)
	a.Default = true
	_, _ = w.Examples().Save(target, "created", a)
	_, _ = w.Examples().Save(target, "conflict", newExample("Conflict", 409, `{"code": 409}`))

	// Act
	err := w.Examples().SetDefault(target, "conflict")
	list, _ := w.Examples().List(target)

	// Assert
	defaults := map[string]bool{}
	for _, e := range list {
		defaults[e.Name] = e.Default
	}
	if err != nil || !defaults["conflict"] || defaults["created"] || defaults["200"] || defaults["v2-200"] {
		t.Fatalf("defaults %v, %v", defaults, err)
	}
}

func TestSetDefaultExample_Given_a_name_that_is_not_there_or_reaches_outside_Then_it_is_refused_and_the_default_stays(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	target, _ := w.Requests().Find("auth/login", "")
	a := newExample("Created", 201, `{"id": 1}`)
	a.Default = true
	_, _ = w.Examples().Save(target, "created", a)

	// Act
	errGone := w.Examples().SetDefault(target, "nothing-here")
	errOut := w.Examples().SetDefault(target, "../../flowi")
	list, _ := w.Examples().List(target)

	// Assert
	if errGone == nil || errOut == nil || len(list) == 0 || list[0].Name != "created" || !list[0].Default {
		t.Fatalf("errors %v %v, list %+v", errGone, errOut, list)
	}
}

func listOf(t *testing.T, w *Workspace, target RequestTarget) []ExampleInfo {
	t.Helper()
	list, err := w.Examples().List(target)
	if err != nil {
		t.Fatal(err)
	}
	return list
}

func TestListExamples_Given_a_file_that_is_not_an_example_Then_it_is_listed_with_a_problem_and_the_others_still_are(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	target, _ := w.Requests().Find("auth/login", "")
	_, _ = w.Examples().Save(target, "ok", newExample("Fine", 200, `{"id": 1}`))
	_, r, _ := w.requestFor(target)
	if err := os.WriteFile(engine.ExampleFile(r.File, "broken"), []byte("{ not json"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(engine.ExampleFile(r.File, "notes")+".txt", []byte("not an example file"), 0o600); err != nil {
		t.Fatal(err)
	}
	before := len(listOf(t, w, target))

	// Act
	list, err := w.Examples().List(target)

	// Assert
	if len(list) != before {
		t.Errorf("listed %d, want %d: a .txt file is not an example", len(list), before)
	}
	byName := map[string]ExampleInfo{}
	for _, e := range list {
		byName[e.Name] = e
	}
	if err != nil || byName["ok"].Status != 200 || byName["ok"].Problem != "" || byName["broken"].Problem == "" || byName["200"].Problem != "" {
		t.Fatalf("list %+v, %v", list, err)
	}
}

func TestSaveExample_Given_a_name_that_reaches_outside_or_a_request_that_is_gone_Then_it_is_refused_and_nothing_is_written(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	target, _ := w.Requests().Find("auth/login", "")
	_, r, _ := w.requestFor(target)
	outside := filepath.Join(filepath.Dir(r.File), "escaped.json")

	// Act
	_, errTraversal := w.Examples().Save(target, "../escaped", newExample("x", 200, `{}`))
	_, errSlash := w.Examples().Save(target, "a/b", newExample("x", 200, `{}`))
	_, errGone := w.Examples().Save(RequestTarget{Collection: target.Collection, Request: "01JZ00000000000000000GONE0"}, "x", newExample("x", 200, `{}`))

	// Assert
	if errTraversal == nil || errSlash == nil || errGone == nil {
		t.Fatalf("errors %v / %v / %v", errTraversal, errSlash, errGone)
	}
	if _, err := os.Stat(outside); err == nil {
		t.Errorf("%s was written", outside)
	}
}

func TestReadExample_Given_a_name_that_reaches_outside_When_read_Then_it_is_refused(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := w.Requests().Find("auth/login", "")

	_, errOut := w.Examples().Read(target, "../../flowi")
	_, errGone := w.Examples().Read(target, "nothing-here")

	if errOut == nil || errGone == nil {
		t.Fatalf("errors %v %v", errOut, errGone)
	}
}

func TestExampleSamples_Given_an_example_and_a_saved_response_When_read_Then_both_bodies_of_that_status_come_back(t *testing.T) {
	w := demoWorkspace(t)
	target := sendAndPin(t, w)
	_, _ = w.Examples().Save(target, "bad", newExample("Bad", 401, `{"error": "x"}`))

	got, err := w.Examples().Samples(target, 200, "")

	if err != nil || len(got) < 2 {
		t.Fatalf("got %+v, %v", got, err)
	}
	var saved, pinned bool
	for _, s := range got {
		saved = saved || s.Saved
		pinned = pinned || (!s.Saved && s.Name == "ok")
		if s.Name == "bad" {
			t.Errorf("a 401 example came back for 200")
		}
	}
	if !saved || !pinned {
		t.Errorf("saved %v pinned %v in %+v", saved, pinned, got)
	}
}

func TestExampleFromSaved_Given_a_saved_response_When_made_an_example_Then_it_keeps_the_answer_and_takes_the_title(t *testing.T) {
	w := demoWorkspace(t)
	target := sendAndPin(t, w)
	stored, _ := w.Responses().Stored(target)
	var saved StoredResponse
	for _, s := range stored {
		if s.Kind == StoredSaved && s.Name == "last" {
			saved = s
		}
	}

	name, err := w.Examples().FromSaved(target, saved.Version, "last", examplefile.File{Title: "Signed in", Scenario: "Success"})
	got, err2 := w.Examples().Read(target, name)

	if err != nil || err2 != nil || name != "signed-in" || got.Title != "Signed in" || got.Status != 200 || len(got.Body) == 0 {
		t.Fatalf("name %q, %+v, %v %v", name, got, err, err2)
	}
}

func TestTryExampleCall_Given_a_condition_When_the_call_matches_Then_the_explanation_names_that_example(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := w.Requests().Find("auth/login", "")
	_, _ = w.Examples().Save(target, "ok", newExample("Signed in", 200, `{"ok": true}`))
	nameless := newExample("Name missing", 400, `{"code": 400}`)
	nameless.When = []examplefile.When{{Path: "body.name", Test: examplefile.TestMissing}}
	_, _ = w.Examples().Save(target, "nameless", nameless)

	got, err := w.Examples().TryCall(target, "", ExampleCall{Body: `{"host": "a"}`})

	if err != nil || !got.Found || got.Name != "nameless" || got.Status != 400 {
		t.Fatalf("got %+v, %v", got, err)
	}
}

func TestGenerateExample_Given_a_request_with_a_learned_schema_When_generated_Then_an_example_fits_it(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := w.Requests().Find("auth/login", "")
	s, _ := w.Sending().Send(t.Context(), target, SendOptions{Env: "local", With: map[string]string{"email": "a@example.com"}})
	_ = drain(s)

	name, err := w.Examples().Generate(target)
	got, err2 := w.Examples().Read(target, name)

	if err != nil || err2 != nil || name == "" || got.Status != 200 || got.Default {
		t.Fatalf("name %q, %+v, %v %v", name, got, err, err2)
	}
}

func TestExamplesOverview_Given_requests_When_listed_Then_each_has_its_examples_and_what_it_can_be_generated_from(t *testing.T) {
	w := demoWorkspace(t)
	target := sendAndPin(t, w)

	rows := w.Examples().Overview()

	var found bool
	for _, r := range rows {
		if r.Target == target {
			found = true
			if len(r.Examples) == 0 || r.Saved == 0 {
				t.Errorf("row %+v", r)
			}
		}
	}
	if !found {
		t.Fatalf("the request is not in %d rows", len(rows))
	}
}
