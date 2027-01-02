// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"runtime"
	"slices"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// chained is an app with a Login that takes token from its response and a Config that sends it.
func chained(t *testing.T, status engine.Status) (*bridge.RequestService, string, string, *vmtest.Backend, *published) {
	t.Helper()
	c := model.Collection{Manifest: model.Manifest{Meta: model.Meta{ID: "C1", Name: "Shop"}}, Requests: []model.Request{
		{Meta: model.Meta{ID: "R1", Name: "Login"}, Path: "login", Default: "1", Versions: []model.RequestVersion{{Label: "1", Method: "POST", URL: "http://x/login",
			Extract: []model.Extraction{{Name: "token", From: "body", Path: "$.token"}}}}},
		{Meta: model.Meta{ID: "R2", Name: "Config"}, Path: "config", Default: "1", Versions: []model.RequestVersion{{Label: "1", Method: "GET", URL: "http://x/config",
			Headers: []model.KeyValue{{Key: "Authorization", Value: "Bearer {{token}}"}}}}},
	}}
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: status, Record: &engine.Record{Status: 200, Version: "1", RequestPath: "login"}}}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())
	reqs := app.Requests()
	if _, err := reqs.Open("r:C1:R2"); err != nil {
		t.Fatal(err)
	}
	return reqs, "r:C1:R1", "r:C1:R2", b, pub
}

func sends(b *vmtest.Backend) int {
	n := 0
	for _, call := range b.CallLog() {
		if call == "Send" {
			n++
		}
	}
	return n
}

// Before: a missing value an earlier request returns said only that it had no value.
func TestRequestService_Given_a_value_another_request_takes_When_it_is_missing_Then_that_request_is_named(t *testing.T) {
	reqs, login, config, _, _ := chained(t, engine.StatusPassed)

	got := reqs.Missing(config)

	if len(got.Vars) != 1 || got.Vars[0].From == nil || *got.Vars[0].From != (bridge.MissingFrom{Node: login, Name: "Login", Keep: model.KeepCollection}) {
		t.Fatalf("missing %+v", got.Vars)
	}
}

// Before: keeping a value meant finding the other request, its Extract tab and a list of four scopes.
func TestRequestService_Given_a_request_that_takes_a_value_When_it_is_told_to_keep_it_Then_it_is_saved_so_and_can_be_put_back(t *testing.T) {
	reqs, login, config, b, _ := chained(t, engine.StatusPassed)

	before, err := reqs.SetProducerKeep(login, "token", model.KeepCollection)

	if err != nil || before != "" || len(b.Saved) != 1 || b.Saved[0].Versions[0].Extract[0].Keep != model.KeepCollection {
		t.Fatalf("before %q err %v saved %+v", before, err, b.Saved)
	}
	if got := reqs.Missing(config); len(got.Vars) != 1 || !got.Vars[0].From.Shared {
		t.Errorf("missing %+v, want it to say Login keeps it now", got.Vars)
	}
	if after, err := reqs.SetProducerKeep(login, "token", before); err != nil || after != model.KeepCollection || b.Saved[1].Versions[0].Extract[0].Keep != "" {
		t.Errorf("undo: %q %v %+v", after, err, b.Saved)
	}
}

// Before: the workspace lists a name as kept as soon as a request says to keep it, so the bar dropped it before that
// request was ever sent and "send it first" never showed.
func TestRequestService_Given_a_value_that_is_to_be_kept_When_nothing_holds_it_yet_Then_it_is_still_missing(t *testing.T) {
	reqs, login, config, b, _ := chained(t, engine.StatusPassed)
	if _, err := reqs.SetProducerKeep(login, "token", model.KeepCollection); err != nil {
		t.Fatal(err)
	}
	b.KeptList = []flowi.KeptName{{Name: "token", Scope: model.KeepCollection, Source: "login"}}

	waiting := reqs.Missing(config)
	b.SavedList = []flowi.SavedValue{{Name: "token", Scope: model.KeepCollection}}
	taken := reqs.Missing(config)

	if len(waiting.Vars) != 1 || !waiting.Vars[0].From.Shared || len(taken.Vars) != 0 {
		t.Fatalf("before the send %+v, after it %+v", waiting.Vars, taken.Vars)
	}
}

func TestRequestService_Given_the_request_that_gives_a_value_When_sent_first_Then_this_one_follows_only_if_it_passed(t *testing.T) {
	for _, tt := range []struct {
		name   string
		status engine.Status
		sends  int
	}{{"passed", engine.StatusPassed, 2}, {"failed", engine.StatusFailed, 1}} {
		t.Run(tt.name, func(t *testing.T) {
			reqs, login, config, b, pub := chained(t, tt.status)

			if err := reqs.SendAfter(login, config); err != nil {
				t.Fatal(err)
			}
			// The second send, or the word that there is none, comes when the first is over.
			done := func() bool { return sends(b) >= tt.sends && (tt.status == engine.StatusPassed || pub.has("notice")) }
			for deadline := time.After(5 * time.Second); !done(); runtime.Gosched() {
				select {
				case <-deadline:
					t.Fatalf("sent %d times, want %d", sends(b), tt.sends)
				default:
				}
			}

			if got := sends(b); got != tt.sends {
				t.Errorf("sent %d times, want %d", got, tt.sends)
			}
		})
	}
}

func (p *published) has(name string) bool {
	p.mu.Lock()
	defer p.mu.Unlock()
	return slices.Contains(p.names, name)
}

// Before: a new request in Drafts reading {{token}} was only told it had no value, never which request gives one.
func TestRequestService_Missing_Given_a_draft_When_another_collection_takes_the_value_Then_it_is_offered_for_every_collection(t *testing.T) {
	takes := []model.RequestVersion{{Label: "1", Method: "POST", URL: "http://x/login", Extract: []model.Extraction{{Name: "token", From: "body", Path: "$.token"}}}}
	reads := []model.RequestVersion{{Label: "1", Method: "GET", URL: "http://x/me", Headers: []model.KeyValue{{Key: "Authorization", Value: "Bearer {{token}}"}}}}
	b := &vmtest.Backend{DraftIDs: map[model.ID]bool{vmtest.ScratchID: true}, Cols: []model.Collection{
		{Manifest: model.Manifest{Meta: model.Meta{ID: "C1", Name: "Shop"}}, Requests: []model.Request{{Meta: model.Meta{ID: "R1", Name: "Login"}, Path: "login", Default: "1", Versions: takes}}},
		{Manifest: model.Manifest{Meta: model.Meta{ID: "C2", Name: "Other"}}, Requests: []model.Request{{Meta: model.Meta{ID: "R2", Name: "Sign in"}, Path: "sign-in", Default: "1", Versions: takes}}},
		{Manifest: model.Manifest{Meta: model.Meta{ID: vmtest.ScratchID, Name: "Scratch"}}, Requests: []model.Request{{Meta: model.Meta{ID: "D1", Name: "untitled"}, Path: "untitled", Default: "1", Versions: reads}}},
	}}
	b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusPassed, Record: &engine.Record{Status: 200, Version: "1", RequestPath: "sign-in"}}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	reqs, draft := app.Requests(), "r:"+string(vmtest.ScratchID)+":D1"
	for _, node := range []string{"r:C2:R2", draft} {
		if _, err := reqs.Open(node); err != nil {
			t.Fatal(err)
		}
	}
	reqs.Send("r:C2:R2", "") // the one sent last is the one offered

	got := reqs.Missing(draft)

	want := bridge.MissingFrom{Node: "r:C2:R2", Name: "Sign in", Keep: model.KeepGlobal}
	if len(got.Vars) != 1 || got.Vars[0].From == nil || *got.Vars[0].From != want {
		t.Fatalf("missing %+v", got.Vars)
	}
}
