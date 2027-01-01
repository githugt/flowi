// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"bytes"
	"errors"
	"log/slog"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func TestSystemService_PickFolder_Given_no_dialogs_Then_the_error_says_to_type_the_path(t *testing.T) {
	app := bridge.NewApp(&vmtest.Backend{}, bridge.NewInlineActor(), (&published{}).emit)

	folder, errFolder := app.System().PickFolder("Choose")
	file, errFile := app.System().PickFile("Choose")

	if folder != "" || file != "" {
		t.Fatalf("picked %q %q without a dialog", folder, file)
	}
	for _, err := range []error{errFolder, errFile} {
		if err == nil || !strings.Contains(err.Error(), "type the path") {
			t.Fatalf("error %v", err)
		}
	}
}

func TestSystemService_PickFolder_Given_a_dialog_Then_the_title_goes_to_it_and_a_cancel_is_an_empty_answer(t *testing.T) {
	app := bridge.NewApp(&vmtest.Backend{}, bridge.NewInlineActor(), (&published{}).emit)
	var titles []string
	app.SetPickers(bridge.Pickers{
		Folder: func(title string) (string, error) { titles = append(titles, title); return "/chosen/folder", nil },
		File:   func(title string) (string, error) { titles = append(titles, title); return "", nil }, // cancelled
	})

	folder, errFolder := app.System().PickFolder("Open a folder")
	file, errFile := app.System().PickFile("Open a file")

	if folder != "/chosen/folder" || errFolder != nil {
		t.Fatalf("folder %q err %v", folder, errFolder)
	}
	if file != "" || errFile != nil {
		t.Fatalf("a cancelled dialog gave %q, err %v: want no path and no error", file, errFile)
	}
	if strings.Join(titles, "|") != "Open a folder|Open a file" {
		t.Fatalf("titles %v", titles)
	}
}

func TestSystemService_PickFile_Given_the_dialog_fails_Then_its_error_reaches_the_window(t *testing.T) {
	app := bridge.NewApp(&vmtest.Backend{}, bridge.NewInlineActor(), (&published{}).emit)
	app.SetPickers(bridge.Pickers{File: func(string) (string, error) { return "", errors.New("the portal is not running") }})

	_, err := app.System().PickFile("Open")

	if err == nil || !strings.Contains(err.Error(), "portal") {
		t.Fatalf("error %v", err)
	}
}

func TestSystemService_Quit_Then_the_shell_is_asked_to_end_the_application_once(t *testing.T) {
	app := bridge.NewApp(&vmtest.Backend{}, bridge.NewInlineActor(), (&published{}).emit)
	quits := 0
	app.SetQuit(func() { quits++ })

	app.System().Quit()

	if quits != 1 {
		t.Fatalf("quit called %d times", quits)
	}
}

func TestSystemService_Quit_Given_no_shell_Then_nothing_happens(_ *testing.T) {
	app := bridge.NewApp(&vmtest.Backend{}, bridge.NewInlineActor(), (&published{}).emit)

	app.System().Quit() // a headless build has no shell to end; it must not panic
}

func TestSystemService_QuitKeeping_Given_an_edited_flow_Then_the_edit_is_kept_before_the_quit(t *testing.T) {
	// Arrange
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.arazzo.yaml", Nodes: []model.Node{{ID: "a", Type: "log"}}}}
	b := &vmtest.Backend{Cols: []model.Collection{c}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	v, _ := app.Flows().Open(flow.ID)
	app.Flows().AddStep(v.Node, "log", 0, 0, 0, false)
	var keptBeforeQuit bool
	app.SetQuit(func() { keptBeforeQuit = b.Called("KeepFlowEdits F1") })

	// Act
	err := app.System().QuitKeeping()

	// Assert
	if err != nil || !keptBeforeQuit {
		t.Fatalf("err %v, edit kept before the quit: %v, calls %v", err, keptBeforeQuit, b.CallLog())
	}
}

func TestSystemService_QuitKeeping_Given_nothing_to_keep_Then_it_quits(t *testing.T) {
	app := bridge.NewApp(&vmtest.Backend{}, bridge.NewInlineActor(), (&published{}).emit)
	quits := 0
	app.SetQuit(func() { quits++ })

	err := app.System().QuitKeeping()

	if err != nil || quits != 1 {
		t.Fatalf("err %v, quits %d", err, quits)
	}
}

// failingKeep is a backend whose store for unsaved flow edits is full.
type failingKeep struct{ *vmtest.Backend }

func (failingKeep) KeepFlowEdits(flowi.FlowTarget, model.Flow) error {
	return errors.New("no space left on device")
}

// Before: a failed keep still quit, and the edits were lost with no word.
func TestSystemService_QuitKeeping_Given_the_edits_cannot_be_kept_Then_the_app_stays_open_and_the_error_says_why(t *testing.T) {
	// Arrange
	c := vmtest.SampleCollection()
	c.Flows = []model.Flow{{Meta: model.Meta{ID: "F1", Name: "Signup"}, Path: "signup", File: "/c/flows/signup.arazzo.yaml", Nodes: []model.Node{{ID: "a", Type: "log"}}}}
	app := bridge.NewApp(failingKeep{&vmtest.Backend{Cols: []model.Collection{c}}}, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	flow, _ := findNode(app.Workspace().Tree().Roots, "flow")
	v, _ := app.Flows().Open(flow.ID)
	app.Flows().AddStep(v.Node, "log", 0, 0, 0, false)
	quits := 0
	app.SetQuit(func() { quits++ })

	// Act
	err := app.System().QuitKeeping()

	// Assert
	if err == nil || !strings.Contains(err.Error(), "keeping the unsaved changes") || !strings.Contains(err.Error(), "no space left") {
		t.Fatalf("error %v", err)
	}
	if quits != 0 {
		t.Fatal("the app quit with the edits lost")
	}
}

func TestSystemService_ReportFrontendError_Then_the_log_has_one_warning_with_a_bounded_message(t *testing.T) {
	var buf bytes.Buffer
	logger := slog.New(slog.NewTextHandler(&buf, &slog.HandlerOptions{Level: slog.LevelWarn}))
	app := bridge.NewApp(&vmtest.Backend{}, bridge.NewInlineActor(), (&published{}).emit, bridge.WithLogger(logger))

	app.System().ReportFrontendError("rejection", "boom\nsecond line", "at render\nat mount")
	app.System().ReportFrontendError("whatever", strings.Repeat("x", 5000), "")

	lines := strings.Split(strings.TrimSpace(buf.String()), "\n")
	if len(lines) != 2 {
		t.Fatalf("want one log line per report, got %d:\n%s", len(lines), buf.String())
	}
	if !strings.Contains(lines[0], "Kind=rejection") || !strings.Contains(lines[0], "boom | second line") {
		t.Fatalf("first report: %s", lines[0])
	}
	if !strings.Contains(lines[1], "Kind=error") || len(lines[1]) > 2400 {
		t.Fatalf("second report (%d bytes) is not bounded or has the wrong kind: %.200s", len(lines[1]), lines[1])
	}
}
