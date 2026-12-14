// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"os"
	"testing"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// touchedScratchRequest is a request in Scratch that someone has worked on: it has a URL, so it is worth keeping.
func touchedScratchRequest(t *testing.T, w *Workspace) RequestTarget {
	t.Helper()
	target, err := w.Drafts().NewScratchRequest()
	if err != nil {
		t.Fatal(err)
	}
	r := requestOf(t, w, target)
	r.Versions[0].URL = "https://example.test/ping"
	if err := w.Requests().Save(target, r, SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	return target
}

// Before: every deleted request went to the trash, including the blank ones made by a stray click on New.
func TestDeleteRequestToTrash_Given_a_fresh_request_When_deleted_Then_it_is_gone_for_good_and_not_in_the_trash(t *testing.T) {
	w := demoWorkspace(t)
	target, err := w.Drafts().NewScratchRequest()
	if err != nil {
		t.Fatal(err)
	}
	file := requestOf(t, w, target).File

	item, err := w.Trash().DeleteRequest(target)

	trash, _ := w.Trash().List()
	_, _, gone := w.requestFor(target)
	_, statErr := os.Stat(file)
	if err != nil || item.ID != "" || len(trash) != 0 || gone == nil || !os.IsNotExist(statErr) {
		t.Fatalf("err %v item %+v trash %+v still found %v stat %v", err, item, trash, gone == nil, statErr)
	}
}

func TestDeleteRequestToTrash_Given_a_request_made_from_each_starter_When_deleted_untouched_Then_none_is_kept(t *testing.T) {
	w := demoWorkspace(t)
	m, err := w.Drafts().Scratch()
	if err != nil {
		t.Fatal(err)
	}
	starters := map[string]func() (RequestTarget, error){
		"get":     func() (RequestTarget, error) { return w.Requests().New(m.ID, "a-get") },
		"async":   func() (RequestTarget, error) { return w.Requests().NewAsync(m.ID, "a-ws", model.ProtocolWS) },
		"grpc":    func() (RequestTarget, error) { return w.Requests().NewGRPC(m.ID, "a-grpc") },
		"graphql": func() (RequestTarget, error) { return w.Requests().NewGraphQL(m.ID, "a-gql") },
		"dataset": func() (RequestTarget, error) { return w.Requests().NewDataset(m.ID, "a-db", model.DriverSQLite) },
	}
	for name, create := range starters {
		target, err := create()
		if err != nil {
			t.Fatalf("%s: %v", name, err)
		}

		item, err := w.Trash().DeleteRequest(target)

		if err != nil || item.ID != "" {
			t.Fatalf("%s: err %v item %+v", name, err, item)
		}
	}
	if trash, _ := w.Trash().List(); len(trash) != 0 {
		t.Fatalf("trash %+v", trash)
	}
}

func TestDeleteRequestToTrash_Given_a_request_that_was_edited_When_deleted_Then_it_goes_to_the_trash(t *testing.T) {
	w := demoWorkspace(t)
	target := touchedScratchRequest(t, w)

	item, err := w.Trash().DeleteRequest(target)

	trash, _ := w.Trash().List()
	if err != nil || item.ID == "" || len(trash) != 1 {
		t.Fatalf("err %v item %+v trash %+v", err, item, trash)
	}
}

func TestDeleteRequestToTrash_Given_a_fresh_request_with_an_unsaved_working_copy_Then_it_goes_to_the_trash(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := w.Drafts().NewScratchRequest()
	v := requestOf(t, w, target).Versions[0]
	v.URL = "https://example.test/typed-not-saved"
	if err := w.storeEdit(target, "1", v, SaveOptions{}); err != nil {
		t.Fatal(err)
	}

	item, err := w.Trash().DeleteRequest(target)

	if err != nil || item.ID == "" {
		t.Fatalf("a request with typed text was thrown away: err %v item %+v", err, item)
	}
}

func TestDeleteRequestToTrash_Given_a_fresh_request_that_was_sent_or_has_files_beside_it_Then_it_goes_to_the_trash(t *testing.T) {
	w := demoWorkspace(t)
	sent, _ := w.Drafts().NewScratchRequest()
	w.noteRun(sent.Collection, activityRequest, sent.Request, engine.StatusPassed, requestOf(t, w, sent).File)
	withExamples, _ := w.Drafts().NewScratchRequest()
	r := requestOf(t, w, withExamples)
	if err := os.MkdirAll(r.File[:len(r.File)-len(".req.yaml")]+".examples", 0o750); err != nil {
		t.Fatal(err)
	}

	for name, target := range map[string]RequestTarget{"sent": sent, "examples": withExamples} {
		item, err := w.Trash().DeleteRequest(target)

		if err != nil || item.ID == "" {
			t.Fatalf("%s: err %v item %+v", name, err, item)
		}
	}
}

func TestDeleteRequestToTrash_Given_a_request_without_the_pristine_mark_Then_it_goes_to_the_trash(t *testing.T) {
	// Before the mark existed, or for a copy or an import, the file alone cannot say nothing was done to it.
	w := demoWorkspace(t)
	target := loginTarget(t, w)
	dup, err := w.Requests().Duplicate(target, "copy-of-login")
	if err != nil {
		t.Fatal(err)
	}

	item, err := w.Trash().DeleteRequest(dup)

	if err != nil || item.ID == "" {
		t.Fatalf("err %v item %+v", err, item)
	}
}

func TestDeleteRequestToTrash_Given_the_blueprint_seeded_hooks_into_a_new_request_Then_it_is_still_fresh(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := w.Drafts().NewScratchRequest()
	before := requestOf(t, w, target)
	if err := w.Requests().SeedHooks(target); err != nil {
		t.Fatal(err)
	}
	seeded := len(requestOf(t, w, target).Hooks.Post) > len(before.Hooks.Post)
	if !seeded {
		t.Fatal("the default blueprint seeded no hook, so this test checks nothing")
	}

	item, err := w.Trash().DeleteRequest(target)

	if err != nil || item.ID != "" {
		t.Fatalf("seeded %v: err %v item %+v", seeded, err, item)
	}
}

func TestDeleteRequestToTrash_Given_a_fresh_request_is_renamed_Then_it_goes_to_the_trash(t *testing.T) {
	w := demoWorkspace(t)
	target, _ := w.Drafts().NewScratchRequest()
	r := requestOf(t, w, target)
	r.Name = "Check the health endpoint"
	if err := w.Requests().Save(target, r, SaveOptions{}); err != nil {
		t.Fatal(err)
	}

	item, err := w.Trash().DeleteRequest(target)

	if err != nil || item.ID == "" {
		t.Fatalf("err %v item %+v", err, item)
	}
}
