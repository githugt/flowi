// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func TestWorkspaceService_SearchHistory_Given_saved_responses_When_words_and_a_status_term_are_asked_Then_the_matching_response_comes_back_with_its_row(t *testing.T) {
	// Arrange
	now := time.Now()
	b := &vmtest.Backend{
		Cols: []model.Collection{vmtest.SampleCollection()},
		Records: []engine.Record{
			{ID: "a1", CollectionID: "C1", RequestID: "R1", RequestPath: "auth/login", At: now.Add(-time.Hour), Status: 503, Body: engine.Body{Text: `{"error":"upstream timeout while reading the ledger"}`}},
			{ID: "b1", CollectionID: "C1", RequestID: "R2", RequestPath: "auth/verify", At: now.Add(-2 * time.Hour), Status: 200, Body: engine.Body{Text: `{"ok":true,"token":"eyJhbGciOiJIUzI1NiJ9abcdefghij1234"}`}},
		},
	}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	// Act
	hits := app.Workspace().SearchHistory(bridge.HistoryQueryView{Words: []string{"ledger"}, Response: []string{"5xx"}})
	leaked := app.Workspace().SearchHistory(bridge.HistoryQueryView{Words: []string{"abcdefghij1234"}})
	shown := app.Workspace().SearchHistory(bridge.HistoryQueryView{Words: []string{"token"}, Response: []string{"200"}})

	// Assert
	if len(hits) != 1 || hits[0].Kind != "response" || hits[0].Status != "503" || !hits[0].Bad || hits[0].Node != "r:C1:R1" || hits[0].At == "" {
		t.Fatalf("hits %+v", hits)
	}
	if !strings.Contains(hits[0].Snippet, "ledger") {
		t.Fatalf("snippet %q", hits[0].Snippet)
	}
	if len(leaked) != 0 {
		t.Fatalf("a credential-looking run of characters was searchable: %+v", leaked)
	}
	if len(shown) != 1 || strings.Contains(shown[0].Snippet, "eyJ") {
		t.Fatalf("a credential was shown: %+v", shown)
	}
}

func TestWorkspaceService_SearchHistory_Given_nothing_matches_Then_the_answer_is_an_empty_list_not_null(t *testing.T) {
	app := bridge.NewApp(&vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	hits := app.Workspace().SearchHistory(bridge.HistoryQueryView{Words: []string{"nothing-has-this-word"}})

	if hits == nil || len(hits) != 0 {
		t.Fatalf("hits %#v", hits)
	}
}
