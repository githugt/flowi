// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/settings"

	"github.com/githugt/flowi/app/internal/backend"
	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/uithread"
)

// shopServer signs in, keeps an order and pays for it. The payment fails as many times as down says, then works.
type shopServer struct {
	mu    sync.Mutex
	calls []string
	down  int
}

func (s *shopServer) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.calls = append(s.calls, r.Method+" "+r.URL.Path)
	w.Header().Set("Content-Type", "application/json")
	if strings.HasSuffix(r.URL.Path, "/pay") && s.down > 0 {
		s.down--
		w.WriteHeader(http.StatusInternalServerError)
	}
	_, _ = w.Write([]byte(`{"id":"o-7"}`))
}

func (s *shopServer) made() []string {
	s.mu.Lock()
	defer s.mu.Unlock()
	return slices.Clone(s.calls)
}

// realShop opens the Run window on a real collection of three requests against a shopServer: "a-make" keeps the id of
// the order it makes, "b-pay" pays that order and "c-look" reads nothing from either.
func realShop(t *testing.T, down int) (*bridge.App, *shopServer) {
	t.Helper()
	server := &shopServer{down: down}
	srv := httptest.NewServer(server)
	t.Cleanup(srv.Close)
	dir := t.TempDir()
	write := func(path, content string) {
		t.Helper()
		full := filepath.Join(dir, "shop", path)
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(content), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	write("flowi.yaml", "format: 1\nid: 01JA0000000000000000000201\nname: Shop\n")
	request := func(n int, name, method, path, more string) {
		write("requests/"+name+".req.yaml", fmt.Sprintf("id: 01JA000000000000000000021%d\nname: %s\nversions:\n  \"1\":\n    method: %s\n    url: %s%s\n%s", n, name, method, srv.URL, path, more))
	}
	request(1, "a-make", "POST", "/orders", "    extract:\n      order_id:\n        from: body\n        path: $.id\n        keep: collection\n")
	request(2, "b-pay", "POST", "/orders/{{order_id}}/pay", "    assert:\n      - status == 200\n")
	request(3, "c-look", "GET", "/catalogue", "")
	environ := []string{"FLOWI_CONFIG_DIR=" + filepath.Join(dir, "config"), "FLOWI_VAULT_KEY=test-only"}
	paths, err := settings.DiscoverPaths(environ)
	if err != nil {
		t.Fatal(err)
	}
	ws, _, err := flowi.OpenWorkspace(context.Background(), flowi.WorkspaceOptions{Paths: paths, Environ: environ})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := ws.Collections().Mount(filepath.Join(dir, "shop")); err != nil {
		t.Fatal(err)
	}
	events := &published{}
	app := bridge.NewApp(backend.New(ws, uithread.NewGuard(true)), bridge.NewInlineActor(), events.emit)
	app.Start(t.Context())
	window, err := app.Run().Open("c:01JA0000000000000000000201", "")
	if err != nil || window.Ticked != 3 {
		t.Fatalf("open %d %v", window.Ticked, err)
	}
	if _, err := app.Run().SetFail("go"); err != nil {
		t.Fatal(err)
	}
	return app, server
}

// windowWhen polls the window until is true of it.
func windowWhen(t *testing.T, app *bridge.App, what string, is func(bridge.RunWindow) bool) bridge.RunWindow {
	t.Helper()
	deadline := time.Now().Add(10 * time.Second)
	for {
		v, err := app.Run().View()
		if err != nil {
			t.Fatal(err)
		}
		if is(v) {
			return v
		}
		if time.Now().After(deadline) {
			t.Fatalf("waited for %s: %+v %+v", what, v.Held, v.Result)
		}
		time.Sleep(5 * time.Millisecond)
	}
}

func heldAt(t *testing.T, app *bridge.App, id string) bridge.RunWindow {
	t.Helper()
	return windowWhen(t, app, "a pause before "+id, func(v bridge.RunWindow) bool { return v.Held == id })
}

// Before: the Run window could only run the whole list.
func TestStartStepped_Given_a_list_Then_each_step_is_sent_only_when_asked_for(t *testing.T) {
	app, server := realShop(t, 0)

	if _, err := app.Run().StartStepped(false); err != nil {
		t.Fatal(err)
	}
	first := heldAt(t, app, "a-make")
	before := len(server.made())
	_, _ = app.Run().Next()
	second := heldAt(t, app, "b-pay")
	afterOne := server.made()
	_, _ = app.Run().RunRest()
	app.Run().WaitRun()
	done, _ := app.Run().View()

	if before != 0 || first.Action.Kind != "next" || !first.Stepping || first.HeldText != "Waiting before “a-make”" {
		t.Fatalf("before the first step: %d calls, %+v %q", before, first.Action, first.HeldText)
	}
	if !slices.Equal(afterOne, []string{"POST /orders"}) || second.Result.Passed != 1 {
		t.Fatalf("after one step: %v %+v", afterOne, second.Result)
	}
	if done.Phase != "finished" || done.Held != "" || done.Stepping || done.Result.Passed != 3 || len(server.made()) != 3 {
		t.Errorf("done %s %+v calls %v", done.Phase, done.Result, server.made())
	}
}

func TestStartStepped_Given_a_held_step_When_the_run_is_stopped_Then_nothing_more_is_sent(t *testing.T) {
	app, server := realShop(t, 0)
	_, _ = app.Run().StartStepped(false)
	heldAt(t, app, "a-make")

	app.Run().Cancel()
	app.Run().WaitRun()
	done, _ := app.Run().View()

	if done.Phase != "finished" || done.Held != "" || len(server.made()) != 0 {
		t.Fatalf("phase %s held %q calls %v", done.Phase, done.Held, server.made())
	}
	// Before: the step it was waiting before read "passed", though nothing was sent for it.
	if done.Result.Passed != 0 || done.Result.Failed != 0 {
		t.Errorf("passed %d failed %d of a run that sent nothing: %+v", done.Result.Passed, done.Result.Failed, done.Result)
	}
}

// Before: there was no way to see what a list would send without sending it.
func TestDryRun_Given_a_list_Then_it_shows_what_each_step_would_send_and_sends_nothing(t *testing.T) {
	app, server := realShop(t, 0)

	dry, err := app.Run().DryRun()

	if err != nil || len(dry.Rows) != 3 || len(server.made()) != 0 {
		t.Fatalf("rows %+v err %v calls %v", dry.Rows, err, server.made())
	}
	pay := dry.Rows[1]
	if pay.Method != "POST" || !strings.HasSuffix(pay.URL, "/orders/{{order_id}}/pay") || !pay.Writes || pay.Problem != "" {
		t.Errorf("pay %+v", pay)
	}
	if !slices.Equal(pay.Notes, []string{"{{order_id}} is set by “a-make” when the run gets there."}) {
		t.Errorf("notes %q", pay.Notes)
	}
}

func rowsByID(v bridge.RunWindow) map[string]bridge.RunnerRow {
	out := map[string]bridge.RunnerRow{}
	for _, g := range v.Groups {
		for _, r := range g.Steps {
			out[r.ID] = r
		}
	}
	return out
}

// Before: after a failure the whole list had to be sent again, the steps that had worked too.
func TestRerunFailed_Given_one_step_that_failed_Then_only_it_is_sent_again_with_what_the_others_read(t *testing.T) {
	// Arrange: the payment fails the first time
	app, server := realShop(t, 1)
	first, err := ended(app)(app.Run().Start(false))
	if err != nil || first.Result.Failed != 1 || first.Result.Passed != 2 || first.Result.Compared != "" {
		t.Fatalf("first run %+v %v", first.Result, err)
	}
	sent := len(server.made())

	// Act
	second, err := ended(app)(app.Run().RerunFailed(false))

	// Assert: the order was not made again, and its id still reached the payment
	if err != nil || !slices.Equal(server.made()[sent:], []string{"POST /orders/o-7/pay"}) {
		t.Fatalf("sent again %v err %v notice %q row %+v", server.made()[sent:], err, second.Notice, rowsByID(second)["b-pay"].Result)
	}
	if second.Result.Status != "passed" || second.Result.Passed != 3 || second.Result.Failed != 0 {
		t.Errorf("result %+v", second.Result)
	}
	if second.Result.Compared != "Since the run before: 1 step now passes." || rowsByID(second)["b-pay"].Result.Was != "was failed" {
		t.Errorf("compared %q, row %+v", second.Result.Compared, rowsByID(second)["b-pay"].Result)
	}
	if look := rowsByID(second)["c-look"].Result; look == nil || look.State != "passed" || look.Was != "" {
		t.Errorf("a step left out keeps its result: %+v", look)
	}
}

func TestStart_Given_a_second_run_after_New_run_Then_it_is_compared_with_the_first(t *testing.T) {
	app, server := realShop(t, 0)
	if _, err := ended(app)(app.Run().Start(false)); err != nil {
		t.Fatal(err)
	}
	if _, err := app.Run().Back(); err != nil {
		t.Fatal(err)
	}
	server.mu.Lock()
	server.down = 1
	server.mu.Unlock()

	again, err := ended(app)(app.Run().Start(false))

	pay := rowsByID(again)["b-pay"].Result
	if err != nil || again.Result.Compared != "Since the run before: 1 step now fails." || pay.Was != "was passed" {
		t.Fatalf("compared %q row %+v err %v", again.Result.Compared, pay, err)
	}
}

func TestRerunFailed_Given_nothing_that_failed_or_no_run_Then_nothing_is_sent(t *testing.T) {
	app, server := realShop(t, 0)

	before, err := app.Run().RerunFailed(false)
	if err != nil || !strings.Contains(before.Notice, "no finished run") || len(server.made()) != 0 {
		t.Fatalf("notice %q calls %v err %v", before.Notice, server.made(), err)
	}
	_, _ = ended(app)(app.Run().Start(false))
	sent := len(server.made())
	after, err := app.Run().RerunFailed(false)

	if err != nil || after.Notice != "every step passed" || len(server.made()) != sent {
		t.Fatalf("notice %q err %v", after.Notice, err)
	}
}

// Before: the Run window could not hand its list to k6.
func TestK6_Given_a_list_Then_the_script_has_its_requests_and_nothing_is_sent(t *testing.T) {
	app, server := realShop(t, 0)

	got, err := app.Run().K6()

	if err != nil || got.File != "shop-run.k6.js" || len(server.made()) != 0 {
		t.Fatalf("%q err %v calls %v", got.File, err, server.made())
	}
	for _, want := range []string{"/orders", "/catalogue", "orders/${nodes.a_make.order_id}/pay"} {
		if !strings.Contains(got.Script, want) {
			t.Errorf("the script has no %q:\n%s", want, got.Script)
		}
	}
}
