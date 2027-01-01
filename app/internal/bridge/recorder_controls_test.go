// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/githugt/flowi/app/internal/bridge"
)

// recordedShop starts a recorder in front of a fake API and makes one call to each of paths, with a credential in the
// Authorization header. It returns the app, the address the recorder listens on and how many calls reached the API.
func recordedShop(t *testing.T, paths ...string) (app *bridge.App, addr string, reached *atomic.Int32) {
	t.Helper()
	app, _, _ = runShop(t)
	reached = &atomic.Int32{}
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		reached.Add(1)
		w.Header().Set("Content-Type", "application/json")
		_, _ = io.WriteString(w, `{"id":1}`)
	}))
	t.Cleanup(up.Close)
	form := app.Recorder().State().Form
	form.Addr, form.Upstream = "127.0.0.1:0", up.URL
	app.Recorder().Start(form)
	addr = waitRecorder(t, app, "recording").Addr
	t.Cleanup(app.Recorder().Close)
	for _, p := range paths {
		callThrough(t, addr, p)
	}
	waitCalls(t, app, len(paths))
	return app, addr, reached
}

func callThrough(t *testing.T, addr, path string) {
	t.Helper()
	req, _ := http.NewRequestWithContext(context.Background(), http.MethodGet, "http://"+addr+path, nil)
	req.Header.Set("Authorization", "Bearer pw-1234567-token")
	res, err := http.DefaultClient.Do(req)
	if err != nil {
		t.Fatal(err)
	}
	_ = res.Body.Close()
}

func waitCalls(t *testing.T, app *bridge.App, n int) bridge.RecorderView {
	t.Helper()
	deadline := time.Now().Add(5 * time.Second)
	for {
		v := app.Recorder().State()
		if v.Counts.Calls >= n {
			return v
		}
		if time.Now().After(deadline) {
			t.Fatalf("%d calls held, want %d", v.Counts.Calls, n)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func TestRecorder_Pause_Given_a_pause_Then_calls_are_still_passed_on_but_not_held_until_it_is_lifted(t *testing.T) {
	app, addr, reached := recordedShop(t, "/pets/1")

	app.Recorder().Pause(true)
	callThrough(t, addr, "/pets/2")
	paused := app.Recorder().State()
	app.Recorder().Pause(false)
	callThrough(t, addr, "/pets/3")
	resumed := waitCalls(t, app, 2)

	if !paused.Paused || paused.Counts.Calls != 1 {
		t.Errorf("paused: %+v", paused.Counts)
	}
	if reached.Load() != 3 {
		t.Errorf("a paused recorder must still pass calls on: the API saw %d of 3", reached.Load())
	}
	if resumed.Paused || resumed.Counts.Calls != 2 {
		t.Errorf("resumed: paused %v counts %+v", resumed.Paused, resumed.Counts)
	}
}

func TestRecorder_Remove_and_Restore_Given_a_request_Then_it_leaves_the_review_and_comes_back(t *testing.T) {
	app, _, _ := recordedShop(t, "/pets/1", "/owners/7")
	keys := []string{}
	for _, r := range app.Recorder().State().Requests {
		keys = append(keys, r.Key)
	}
	if len(keys) != 2 {
		t.Fatalf("requests %v", keys)
	}

	app.Recorder().Remove(keys[:1])
	removed := app.Recorder().State()
	app.Recorder().Restore(keys[:1])
	restored := app.Recorder().State()

	if removed.Counts.Requests != 1 || removed.Counts.Ignored != 1 {
		t.Errorf("a removed request is listed as ignored, not lost: %+v", removed.Counts)
	}
	if restored.Counts.Requests != 2 || restored.Counts.Ignored != 0 {
		t.Errorf("restored: %+v", restored.Counts)
	}
}

func TestRecorder_Allow_and_Disallow_Given_an_ignored_call_Then_it_is_added_back_and_taken_out_again(t *testing.T) {
	app, _, _ := recordedShop(t, "/pets/1", "/health")
	if msg := app.Recorder().SetRules(append(app.Recorder().State().Rules, bridge.RecRule{Kind: "path", Op: "starts", Value: "/health"})); msg != "" {
		t.Fatal(msg)
	}
	ignored := app.Recorder().State().Ignored
	if len(ignored) != 1 || !ignored[0].CanAdd {
		t.Fatalf("ignored %+v", ignored)
	}

	app.Recorder().Allow(ignored[0].Calls)
	allowed := app.Recorder().State()
	app.Recorder().Disallow(ignored[0].Calls)
	again := app.Recorder().State()

	if allowed.Counts.Requests != 2 || allowed.Counts.Ignored != 0 {
		t.Errorf("allowed: %+v", allowed.Counts)
	}
	if again.Counts.Requests != 1 || again.Counts.Ignored != 1 {
		t.Errorf("disallowed: %+v", again.Counts)
	}
}

func TestRecorder_Preview_Given_a_rule_Then_it_says_how_many_calls_it_would_ignore_and_a_bad_rule_says_why_not(t *testing.T) {
	app, _, _ := recordedShop(t, "/pets/1", "/pets/2", "/health")

	some := app.Recorder().Preview(bridge.RecRule{Kind: "path", Op: "starts", Value: "/pets"})
	none := app.Recorder().Preview(bridge.RecRule{Kind: "path", Op: "starts", Value: "/nothing"})
	bad := app.Recorder().Preview(bridge.RecRule{Kind: "path", Op: "starts", Value: "pets"})

	if some.Matching != 2 || some.Total != 3 || some.Error != "" {
		t.Errorf("some: %+v", some)
	}
	if none.Matching != 0 || none.Total != 3 {
		t.Errorf("none: %+v", none)
	}
	if bad.Error == "" || bad.Total != 0 {
		t.Errorf("a rule that cannot be used must say why: %+v", bad)
	}
}

func TestRecorder_Discard_and_Resume_Given_a_stopped_recording_Then_resume_listens_again_and_discard_throws_it_away(t *testing.T) {
	app, _, _ := recordedShop(t, "/pets/1")
	app.Recorder().Stop()
	waitRecorder(t, app, "review")

	app.Recorder().Resume()
	again := waitRecorder(t, app, "recording")
	app.Recorder().Stop()
	waitRecorder(t, app, "review")
	app.Recorder().Discard()
	idle := waitRecorder(t, app, "idle")

	if again.Counts.Calls != 1 {
		t.Errorf("resuming kept what was held: %+v", again.Counts)
	}
	if idle.Counts.Calls != 0 || len(idle.Requests) != 0 {
		t.Errorf("a discarded recording must leave nothing: %+v", idle.Counts)
	}
}

func TestRecorder_SaveHAR_Given_a_recording_Then_the_file_has_every_call_and_no_credential(t *testing.T) {
	app, _, _ := recordedShop(t, "/pets/1", "/pets/2")
	target := filepath.Join(t.TempDir(), "recording.har")
	app.SetPickers(bridge.Pickers{Save: func(_, name string) (string, error) {
		if name != "recording.har" {
			t.Errorf("offered the name %q", name)
		}
		return target, nil
	}})

	saved := app.Recorder().SaveHAR()

	if saved.Error != "" || saved.Path != target {
		t.Fatalf("saved %+v", saved)
	}
	raw, err := os.ReadFile(target)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(string(raw), "pw-1234567-token") {
		t.Errorf("the credential of the calls is in the HAR file:\n%s", raw)
	}
	var har struct {
		Log struct{ Entries []json.RawMessage }
	}
	if err := json.Unmarshal(raw, &har); err != nil || len(har.Log.Entries) != 2 {
		t.Errorf("want a HAR file with two entries: err %v\n%s", err, raw)
	}
}

func TestRecorder_SaveHAR_Given_no_recording_no_dialog_a_cancel_or_a_failure_Then_each_is_told_and_nothing_is_written(t *testing.T) {
	idle, _, _ := runShop(t)
	app, _, _ := recordedShop(t, "/pets/1")
	dir := t.TempDir()

	none := idle.Recorder().SaveHAR()
	noDialog := app.Recorder().SaveHAR()
	app.SetPickers(bridge.Pickers{Save: func(_, _ string) (string, error) { return "", nil }})
	cancelled := app.Recorder().SaveHAR()
	app.SetPickers(bridge.Pickers{Save: func(_, _ string) (string, error) { return "", errors.New("the dialog failed") }})
	dialogFailed := app.Recorder().SaveHAR()
	app.SetPickers(bridge.Pickers{Save: func(_, _ string) (string, error) { return filepath.Join(dir, "missing", "a.har"), nil }})
	unwritable := app.Recorder().SaveHAR()

	if none.Error != "There is no recording to save." || none.Path != "" {
		t.Errorf("none: %+v", none)
	}
	if noDialog.Error == "" {
		t.Errorf("without a dialog the person must be told: %+v", noDialog)
	}
	if cancelled.Error != "" || cancelled.Path != "" {
		t.Errorf("cancelling is not an error: %+v", cancelled)
	}
	if !strings.Contains(dialogFailed.Error, "the dialog failed") {
		t.Errorf("dialog failure: %+v", dialogFailed)
	}
	if unwritable.Error == "" || unwritable.Path != "" {
		t.Errorf("a file that cannot be written must be an error: %+v", unwritable)
	}
}

func TestRecorder_Call_Given_a_call_that_is_not_held_Then_the_detail_is_empty(t *testing.T) {
	app, _, _ := recordedShop(t, "/pets/1")

	got := app.Recorder().Call(9999)

	if got.URL != "" || got.Method != "" {
		t.Errorf("a call that is not held has no detail: %+v", got)
	}
}
