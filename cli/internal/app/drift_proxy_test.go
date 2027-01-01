// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"encoding/json"
	"io"
	"net/http"
	"net/http/httptest"
	"net/http/httputil"
	"net/url"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"

	"github.com/githugt/flowi/lib/examples/demoserver"
)

// driftingAPI is the demo server behind a proxy that can change the answer of POST /v2/login: the shape the schemas
// were learned from, a field added, or a field taken away.
type driftingAPI struct {
	URL  string
	mode atomic.Value // "", "new" or "missing"
}

func newDriftingAPI(t *testing.T) *driftingAPI {
	t.Helper()
	upstream := httptest.NewServer(demoserver.Handler(demoserver.Options{Password: demoPassword}))
	t.Cleanup(upstream.Close)
	target, err := url.Parse(upstream.URL)
	if err != nil {
		t.Fatal(err)
	}
	d := &driftingAPI{}
	d.mode.Store("")
	proxy := httputil.NewSingleHostReverseProxy(target)
	proxy.ModifyResponse = func(res *http.Response) error {
		mode := d.mode.Load().(string)
		if mode == "" || res.Request.URL.Path != "/v2/login" {
			return nil
		}
		body, err := io.ReadAll(res.Body)
		if err != nil {
			return err
		}
		var doc map[string]any
		if err := json.Unmarshal(body, &doc); err != nil {
			return err
		}
		switch mode {
		case "new":
			doc["plan"] = "pro"
		case "missing":
			delete(doc, "user")
		}
		body, err = json.Marshal(doc)
		if err != nil {
			return err
		}
		res.Body = io.NopCloser(strings.NewReader(string(body)))
		res.ContentLength = int64(len(body))
		res.Header.Set("Content-Length", strconv.Itoa(len(body)))
		return nil
	}
	front := httptest.NewServer(proxy)
	t.Cleanup(front.Close)
	d.URL = front.URL
	return d
}

// learned is a workspace whose schemas were learned from one run against the unchanged API.
func learned(t *testing.T) (*sendEnv, *driftingAPI) {
	t.Helper()
	e := newSendEnv(t)
	api := newDriftingAPI(t)
	if code, _, errOut := e.run(t.Context(), "env", "set", "local", "base_url", api.URL); code != 0 {
		t.Fatalf("env set: %d %s", code, errOut)
	}
	if code, _, errOut := e.run(t.Context(), "run", "user-creation", "--env", "local"); code != 0 {
		t.Fatalf("the learning run: exit %d\n%s", code, errOut)
	}
	return e, api
}

func TestDrift_Given_a_field_the_schema_never_saw_Then_it_is_shown_and_only_fails_when_new_is_a_failing_kind(t *testing.T) {
	e, api := learned(t)
	api.mode.Store("new")

	code, out, errOut := e.run(t.Context(), "drift", "user-creation", "--env", "local")
	strictCode, strictOut, _ := e.run(t.Context(), "drift", "user-creation", "--env", "local", "--fail-on", "new,missing,changed")

	if code != 0 {
		t.Errorf("a new field rarely breaks a client, so by default it does not fail the check: exit %d\n%s%s", code, out, errOut)
	}
	if !strings.Contains(out, "!") || !strings.Contains(out, "new") || !strings.Contains(out, "plan") {
		t.Errorf("the new field is not shown, marked as not failing:\n%s", out)
	}
	if strictCode != 1 || !strings.Contains(strictOut, "✗") {
		t.Errorf("--fail-on new must fail the check and mark it: exit %d\n%s", strictCode, strictOut)
	}
}

func TestDrift_Given_a_required_field_that_is_gone_Then_the_check_fails_with_exit_1_and_names_the_path(t *testing.T) {
	e, api := learned(t)
	api.mode.Store("missing")

	code, out, _ := e.run(t.Context(), "drift", "user-creation", "--env", "local")

	if code != 1 {
		t.Fatalf("exit %d, want 1\n%s", code, out)
	}
	if !strings.Contains(out, "✗") || !strings.Contains(out, "missing") || !strings.Contains(out, "user") {
		t.Errorf("the missing field is not named:\n%s", out)
	}
	if strings.Contains(out, demoPassword) {
		t.Errorf("the password is in the output:\n%s", out)
	}
}

func TestDrift_Given_json_output_Then_standard_output_is_one_document_with_the_differences(t *testing.T) {
	e, api := learned(t)
	api.mode.Store("missing")

	code, out, _ := e.run(t.Context(), "--output", "json", "drift", "user-creation", "--env", "local")

	var doc map[string]any
	if err := json.Unmarshal([]byte(out), &doc); err != nil {
		t.Fatalf("standard output is not one JSON document: %v\n%s", err, out)
	}
	if code != 1 || !strings.Contains(out, "missing") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestDrift_Given_update_Then_the_drift_is_the_new_baseline_and_a_run_that_still_fails_still_fails_the_check(t *testing.T) {
	e, api := learned(t)
	api.mode.Store("missing")

	code, _, errOut := e.run(t.Context(), "drift", "user-creation", "--env", "local", "--update")
	again, out, _ := e.run(t.Context(), "drift", "user-creation", "--env", "local")

	// Before: both exited 0, although the flow fails without the field and its later steps were never compared.
	if code != 1 || !strings.Contains(errOut, "review and commit the *.schemas files") {
		t.Errorf("--update accepts and says what to commit, and the failed run still fails: exit %d\n%s", code, errOut)
	}
	if again != 1 || !strings.Contains(out, "0 difference(s)") || !strings.Contains(out, "incomplete") {
		t.Errorf("after accepting, the same API has no drift but the run still fails: exit %d\n%s", again, out)
	}
}

func TestDrift_Given_request_without_update_Then_it_is_a_usage_error_and_nothing_runs(t *testing.T) {
	e, _ := learned(t)

	code, out, errOut := e.run(t.Context(), "drift", "user-creation", "--env", "local", "--request", "auth/login")

	if code != 2 || !strings.Contains(errOut, "--request only narrows --update") || out != "" {
		t.Fatalf("exit %d\n%s%s", code, out, errOut)
	}
}

// Before: the flows stage learned the new field first, widening the schema the drift stage then compared with, so
// `flowi test --drift` exited 0 against an API that had changed.
func TestTest_Given_flows_that_pass_and_a_response_that_drifted_Then_the_drift_stage_fails_with_exit_7(t *testing.T) {
	e, api := learned(t)
	api.mode.Store("new")

	code, _, errOut := e.run(t.Context(), "test", "--collection", "User creation", "--env", "local", "--drift", "--drift-fail-on", "new")

	if code != 7 || !strings.Contains(errOut, "drift") {
		t.Fatalf("exit %d, want 7\n%s", code, errOut)
	}
}

func TestTest_Given_flows_that_pass_and_a_response_that_did_not_drift_Then_the_drift_stage_passes(t *testing.T) {
	e, _ := learned(t)

	code, _, errOut := e.run(t.Context(), "test", "--collection", "User creation", "--env", "local", "--drift", "--drift-fail-on", "new")

	if code != 0 || !strings.Contains(errOut, "✓ drift") {
		t.Fatalf("exit %d\n%s", code, errOut)
	}
}
