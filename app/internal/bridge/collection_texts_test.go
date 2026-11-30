// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func textsApp(t *testing.T, specs *fakeSpecs) *bridge.App {
	t.Helper()
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit, bridge.WithSpecOverlays(specs))
	app.Start(t.Context())
	return app
}

func TestCollection_SpecTexts_Then_each_item_comes_with_its_fields_and_what_was_edited(t *testing.T) {
	// Arrange
	app := textsApp(t, &fakeSpecs{texts: []flowi.SpecText{
		{Item: "info", Label: "The API", Fields: []flowi.SpecTextField{{Name: "title", Value: "Pets", Original: "Pets"}, {Name: "description", Value: "Mine", Edited: true}}},
		{Item: "GET /pets", Label: "GET /pets", OperationID: "listPets", Fields: []flowi.SpecTextField{{Name: "summary", Value: "List"}}},
	}})

	// Act
	got, err := app.Collection().SpecTexts("C1", "pets")

	// Assert
	if err != nil || len(got) != 2 || got[0].Item != "info" || !got[0].Fields[1].Edited || got[1].OperationID != "listPets" {
		t.Fatalf("texts %+v err %v", got, err)
	}
}

func TestCollection_SetSpecText_Then_the_workspace_says_what_was_saved(t *testing.T) {
	// Arrange
	specs := &fakeSpecs{}
	app := textsApp(t, specs)

	// Act
	err := app.Collection().SetSpecText("C1", "pets", "info", "description", "Pets for sale.")

	// Assert
	if err != nil || len(specs.texted) != 1 || specs.texted[0] != [5]string{"", "pets", "info", "description", "Pets for sale."} {
		t.Fatalf("saved %v err %v", specs.texted, err)
	}
}

func TestCollection_SetSpecText_Given_the_library_refuses_Then_the_error_is_returned(t *testing.T) {
	// Arrange
	app := textsApp(t, &fakeSpecs{textsErr: flowi.ErrSpecText})

	// Act
	err := app.Collection().SetSpecText("C1", "pets", "GET /x", "summary", "x")

	// Assert
	if err == nil {
		t.Fatal("no error")
	}
}
