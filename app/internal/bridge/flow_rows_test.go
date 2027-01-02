// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// signupRows is an open flow that asks for an email and a password.
func signupRows(t *testing.T) (*bridge.FlowService, string, *vmtest.Backend) {
	t.Helper()
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.arazzo.yaml",
		Inputs: []model.Input{{Name: "email"}, {Name: "password"}}, Nodes: []model.Node{{ID: "a", Type: "log", Params: []model.Field{{Key: "value", Value: "hi"}}}}}}
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	node, _ := findNode(app.Workspace().Tree().Roots, "flow")
	v, err := app.Flows().Open(node.ID)
	if err != nil {
		t.Fatal(err)
	}
	return app.Flows(), v.Node, b
}

// Before: a matrix varied one input at a time, so rows that fill several inputs together could not be run.
func TestFlowService_RunRows_Given_rows_of_two_inputs_Then_each_row_is_one_run_and_no_password_is_shown(t *testing.T) {
	flows, node, b := signupRows(t)

	got, err := flows.RunRows(node, nil, "email,password\nada@example.com,row-one-pass\nbo@example.com,\n", nil, nil)

	if err != nil || len(got.Cells) != 2 || got.Total != 2 {
		t.Fatalf("%+v %v", got, err)
	}
	if !slices.Equal(got.Rows.Columns, []string{"email"}) || got.Rows.Values[1][0] != "bo@example.com" || strings.Contains(got.Rows.Report, "row-one-pass") {
		t.Errorf("rows %+v", got.Rows)
	}
	if first, second := b.RunOptionsLog[0].Inputs, b.RunOptionsLog[1].Inputs; first["password"] != "row-one-pass" || second["email"] != "bo@example.com" || second["password"] != "" {
		t.Errorf("inputs %v and %v", first, second)
	}
}

func TestFlowService_RunRows_Given_only_some_rows_Then_those_run_and_keep_their_numbers(t *testing.T) {
	flows, node, _ := signupRows(t)

	got, err := flows.RunRows(node, nil, "email\na@example.com\nb@example.com\nc@example.com", []int{2}, nil)

	if err != nil || len(got.Cells) != 1 || !slices.Equal(got.Cells[0].Labels, []string{"2"}) || got.Total != 1 {
		t.Fatalf("%+v %v", got, err)
	}
}

func TestFlowService_RunRows_Given_a_column_the_flow_does_not_ask_for_Then_it_says_so_and_runs_nothing(t *testing.T) {
	flows, node, b := signupRows(t)

	_, err := flows.RunRows(node, nil, "emial\na@example.com", nil, nil)

	if err == nil || !strings.Contains(err.Error(), "emial") || len(b.RunOptionsLog) != 0 {
		t.Fatalf("err %v runs %d", err, len(b.RunOptionsLog))
	}
}

// Before: a CSV file had to be opened elsewhere and its text pasted into the box.
func TestFlowService_OpenData_Given_a_chosen_file_Then_its_text_is_returned_and_a_cancel_is_empty(t *testing.T) {
	path := filepath.Join(t.TempDir(), "rows.csv")
	if err := os.WriteFile(path, []byte("\ufeffemail\nada@example.com\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	app := bridge.NewApp(&vmtest.Backend{}, bridge.NewInlineActor(), (&published{}).emit)
	chosen := path
	app.SetPickers(bridge.Pickers{File: func(string) (string, error) { return chosen, nil }})

	got, err := app.Flows().OpenData()
	chosen = ""
	none, errNone := app.Flows().OpenData()

	if got != "email\nada@example.com\n" || err != nil || none != "" || errNone != nil {
		t.Fatalf("%q %v, cancelled %q %v", got, err, none, errNone)
	}
}
