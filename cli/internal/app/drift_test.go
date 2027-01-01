// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// learnedSchemas runs the example flow once, which learns a schema from each response, and returns the schema files.
func learnedSchemas(t *testing.T, e *sendEnv) []string {
	t.Helper()
	if code, _, errOut := e.run(context.Background(), "run", "user-creation", "--env", "local"); code != 0 {
		t.Fatalf("the learning run: exit %d\n%s", code, errOut)
	}
	var found []string
	_ = filepath.WalkDir(e.dir, func(p string, d fs.DirEntry, err error) error {
		if err == nil && !d.IsDir() && strings.Contains(filepath.ToSlash(p), ".schemas/") && strings.HasSuffix(p, ".json") {
			found = append(found, p)
		}
		return nil
	})
	return found
}

// driftedLogin learns the example flow, then rewrites what was learned for the login response so that the server's
// answer now differs from it: a required field it no longer gives, and a field of another type.
func driftedLogin(t *testing.T) (e *sendEnv, loginSchema string) {
	t.Helper()
	e = newSendEnv(t)
	for _, p := range learnedSchemas(t, e) {
		if strings.HasSuffix(filepath.ToSlash(p), "auth/login.schemas/2-200.json") {
			loginSchema = p
		}
	}
	if loginSchema == "" {
		t.Fatal("no schema was learned for the login response")
	}
	writeFile(t, loginSchema, `{"type":"object","required":["token","ghost"],"properties":{"token":{"type":"integer"},"ghost":{"type":"string"},"user":{"type":"object","properties":{"id":{"type":"string"}},"required":["id"]}}}`)
	return e, loginSchema
}

func TestDrift_Given_a_response_that_no_longer_matches_what_was_learned_Then_it_is_listed_and_the_exit_is_1(t *testing.T) {
	// Before: the only drift test ran against a server that had not changed, so a check that found drift was never exercised.
	e, schema := driftedLogin(t)
	before, _ := os.ReadFile(schema)

	code, out, errOut := e.run(context.Background(), "drift", "user-creation", "--env", "local")

	if code != 1 {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
	for _, want := range []string{"ghost", "token"} {
		if !strings.Contains(out, want) {
			t.Errorf("the output lacks %q:\n%s", want, out)
		}
	}
	after, _ := os.ReadFile(schema)
	if string(after) != string(before) {
		t.Error("a drift check must not change the stored schema")
	}
}

func TestDrift_Given_only_a_new_field_Then_it_passes_unless_new_is_listed_in_fail_on(t *testing.T) {
	e, schema := driftedLogin(t)
	writeFile(t, schema, `{"type":"object","required":["token"],"properties":{"token":{"type":"string"}}}`)

	lenient, out, errOut := e.run(context.Background(), "drift", "user-creation", "--env", "local")
	strict, _, _ := e.run(context.Background(), "drift", "user-creation", "--env", "local", "--fail-on", "new,missing,changed")

	if lenient != 0 || !strings.Contains(out, "user") {
		t.Errorf("a new field rarely breaks a client: exit %d\nstdout: %s\nstderr: %s", lenient, out, errOut)
	}
	if strict != 1 {
		t.Errorf("--fail-on new must fail on a new field: exit %d", strict)
	}
}

func TestDrift_Given_json_output_Then_the_report_is_one_document_with_the_differences(t *testing.T) {
	e, _ := driftedLogin(t)

	code, out, errOut := e.run(context.Background(), "drift", "user-creation", "--env", "local", "--output", "json")

	if code != 1 || !strings.HasPrefix(strings.TrimSpace(out), "{") || !strings.Contains(out, "ghost") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
}

func TestDrift_Given_update_Then_the_drift_is_accepted_and_the_next_check_is_clean(t *testing.T) {
	e, schema := driftedLogin(t)

	code, _, errOut := e.run(context.Background(), "drift", "user-creation", "--env", "local", "--update")
	again, againOut, againErr := e.run(context.Background(), "drift", "user-creation", "--env", "local")

	if code != 0 || !strings.Contains(errOut, "review and commit the *.schemas files") {
		t.Fatalf("accepting the drift is not a failure: exit %d\nstderr: %s", code, errOut)
	}
	if again != 0 {
		t.Errorf("after accepting, the next check measures against the new shape: exit %d\nstdout: %s\nstderr: %s", again, againOut, againErr)
	}
	var got struct{ Required []string }
	data, _ := os.ReadFile(schema)
	if err := json.Unmarshal(data, &got); err != nil || slices.Contains(got.Required, "ghost") {
		t.Errorf("a field that is gone must no longer be required (err %v):\n%s", err, data)
	}
}

func TestDrift_Given_update_for_one_request_Then_the_others_are_left_alone(t *testing.T) {
	e, schema := driftedLogin(t)
	before, _ := os.ReadFile(schema)

	code, _, errOut := e.run(context.Background(), "drift", "user-creation", "--env", "local", "--update", "--request", "requests/config")
	after, _ := os.ReadFile(schema)

	if code != 0 {
		t.Fatalf("exit %d\n%s", code, errOut)
	}
	if string(before) != string(after) {
		t.Errorf("login was not asked for, so its schema must not change:\n%s\n%s", before, after)
	}
}

func TestDrift_Given_request_without_update_Then_it_is_a_usage_error(t *testing.T) {
	e := newSendEnv(t)

	code, _, errOut := e.run(context.Background(), "drift", "user-creation", "--request", "requests/config")

	if code != 2 || !strings.Contains(errOut, "--request only narrows --update") {
		t.Fatalf("exit %d\n%s", code, errOut)
	}
}

func TestDrift_Given_an_unknown_flow_Then_it_is_refused(t *testing.T) {
	e := newSendEnv(t)

	code, _, errOut := e.run(context.Background(), "drift", "no-such-flow", "--env", "local")

	if code == 0 || errOut == "" {
		t.Fatalf("exit %d\nstderr: %s", code, errOut)
	}
}

// Before: a check whose run failed printed "0 difference(s)" and exited 0, so a cron watcher did not see an outage.
func TestDrift_Given_the_server_cannot_be_reached_Then_the_check_fails_and_says_it_is_incomplete(t *testing.T) {
	e := newSendEnv(t)
	learnedSchemas(t, e)

	code, out, errOut := e.run(context.Background(), "drift", "user-creation", "--env", "staging")
	updating, _, _ := e.run(context.Background(), "drift", "user-creation", "--env", "staging", "--update")

	if code == 0 || updating == 0 {
		t.Fatalf("an outage must not pass: exit %d, with --update %d\nstdout: %s\nstderr: %s", code, updating, out, errOut)
	}
	if !strings.Contains(out, "this check is incomplete") {
		t.Errorf("the output does not say the check is incomplete:\n%s\n%s", out, errOut)
	}
}
