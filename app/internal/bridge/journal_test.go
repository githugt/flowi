// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func journalApp(t *testing.T, b *vmtest.Backend) (*bridge.App, *published) {
	t.Helper()
	events := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), events.emit)
	app.Start(t.Context())
	return app, events
}

func TestWelcomeService_Journal_Given_nothing_sent_Then_the_list_is_empty_not_null(t *testing.T) {
	app, _ := journalApp(t, &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}})

	v := app.Welcome().Journal()

	if v.Entries == nil || len(v.Entries) != 0 {
		t.Fatalf("entries %#v", v.Entries)
	}
}

func TestWelcomeService_Journal_Given_a_run_today_Then_it_stands_under_today_with_its_time(t *testing.T) {
	// Before: Home listed nothing of what had been run unless a schedule had started it and it failed.
	started := time.Now()
	app, _ := journalApp(t, &vmtest.Backend{
		Cols:    []model.Collection{vmtest.SampleCollection()},
		RunList: []flowi.RunSummary{{ID: "r1", Status: "passed", Started: started}},
	})

	v := app.Welcome().Journal()

	if len(v.Entries) == 0 {
		t.Fatal("no entries")
	}
	e := v.Entries[0]
	if e.Kind != "flow" || e.Day != "Today" || e.Time != started.Format("15:04") || e.Status != "passed" || e.Level != "ok" || e.Run != "r1" {
		t.Fatalf("entry %+v", e)
	}
}

func TestWorkspaceService_NewScratchFrom_Given_text_that_is_no_curl_command_Then_nothing_is_made(t *testing.T) {
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	app, events := journalApp(t, b)

	_, err := app.Workspace().NewScratchFrom("curl", "curl")

	if err == nil {
		t.Fatal("no error")
	}
	b.Mu.Lock()
	defer b.Mu.Unlock() // the first load of the tree is still reading the backend
	for _, call := range b.Calls {
		if strings.HasPrefix(call, "NewScratchRequest") {
			t.Errorf("a draft was made: %v", events)
		}
	}
}

func TestWorkspaceService_NewScratchFrom_Given_a_curl_command_Then_the_draft_opens_with_its_method_and_address(t *testing.T) {
	// Before: starting from a curl command on Home meant making a request first and pasting into its address.
	scratch := model.Collection{Manifest: model.Manifest{Meta: model.Meta{ID: vmtest.ScratchID, Name: "Scratch"}},
		Requests: []model.Request{{Meta: model.Meta{ID: "new", Name: "untitled"}, Path: "untitled", Versions: []model.RequestVersion{{Label: "1", Method: "GET"}}}}}
	app, events := journalApp(t, &vmtest.Backend{Cols: []model.Collection{scratch}, DraftIDs: map[model.ID]bool{vmtest.ScratchID: true}})

	secrets, err := app.Workspace().NewScratchFrom("curl", "curl -X POST https://api.test/orders \\\n  -H 'Authorization: Bearer not-a-real-token' -d '{}'")

	if err != nil {
		t.Fatal(err)
	}
	node, _ := events.last["open"].(string)
	if node == "" {
		t.Fatalf("nothing opened: %v", events.last["notice"])
	}
	v, err := app.Requests().Open(node)
	if err != nil || v.Current.Method != "POST" || v.Current.URL != "https://api.test/orders" {
		t.Fatalf("opened %v %+v", err, v.Current)
	}
	if len(secrets) != 1 || strings.Contains(secrets[0], "not-a-real-token") {
		t.Errorf("secrets %v", secrets)
	}
}
