// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"fmt"
	"strings"
	"testing"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// Before: n/a. There was no HAR viewer.

const oneCallHAR = `{"log":{"entries":[{"startedDateTime":"2027-01-02T10:00:00Z","time":12,
"request":{"method":"GET","url":"https://api.example.com/me","headers":[{"name":"Authorization","value":"Bearer kept-apart"}]},
"response":{"status":200,"headers":[],"content":{"mimeType":"application/json","text":"{}"}}}]}}`

func TestHARService_Given_a_dropped_file_Then_it_is_listed_with_its_credential_masked(t *testing.T) {
	// Arrange
	app := bridge.NewApp(&vmtest.Backend{}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	s := app.HAR()

	// Act
	_, before := s.Detail(0)
	noImport := s.Import()
	view, err := s.OpenText("session.har", oneCallHAR)
	detail, detailErr := s.Detail(0)
	_, bad := s.OpenText("notes.txt", "not a HAR")

	// Assert
	if before == nil || noImport == nil || bad == nil || err != nil || detailErr != nil || len(view.Rows) != 1 {
		t.Fatalf("before %v, import %v, bad %v, open %v, detail %v, view %+v", before, noImport, bad, err, detailErr, view)
	}
	if shown := fmt.Sprintf("%+v %+v", view, detail); strings.Contains(shown, "kept-apart") {
		t.Errorf("the credential shows: %s", shown)
	}
	// A file that did not read leaves the one that was open.
	if got := s.Rows("all", ""); len(got.Rows) != 1 {
		t.Errorf("rows %+v", got)
	}
}
