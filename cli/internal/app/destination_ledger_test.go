// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/settings"
	"github.com/githugt/flowi/lib/workspace"
)

// hookReceiver is a chat service: it keeps the path and text of each message and answers with status.
type hookReceiver struct {
	mu     sync.Mutex
	status int
	paths  []string
	texts  []string
}

func (h *hookReceiver) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	data, _ := io.ReadAll(r.Body)
	var body map[string]any
	_ = json.Unmarshal(data, &body)
	h.mu.Lock()
	h.paths = append(h.paths, r.URL.Path)
	text, _ := body["text"].(string)
	h.texts = append(h.texts, text)
	status := h.status
	h.mu.Unlock()
	w.WriteHeader(status)
}

func (h *hookReceiver) seen() (paths, texts []string) {
	h.mu.Lock()
	defer h.mu.Unlock()
	return append([]string(nil), h.paths...), append([]string(nil), h.texts...)
}

// destinationEnv is the send environment whose Tools collection names a Slack destination at the receiver.
func destinationEnv(t *testing.T, status int) (*sendEnv, *hookReceiver) {
	t.Helper()
	rcv := &hookReceiver{status: status}
	srv := httptest.NewServer(rcv)
	t.Cleanup(srv.Close)
	e := newSendEnv(t)
	writeFile(t, filepath.Join(e.dir, "tools", "flowi.yaml"), fmt.Sprintf("format: 1\nid: 01JA00000000000000000000T1\nname: Tools\ndestinations:\n  - name: team\n    description: The team channel\n    kind: slack\n    url: %q\n", srv.URL+"/hook/{{secret.password}}"))
	return e, rcv
}

func TestDestination_Given_a_destination_When_listed_Then_it_shows_its_name_and_kind_and_never_its_address(t *testing.T) {
	e, _ := destinationEnv(t, http.StatusOK)

	code, out, errOut := e.run(context.Background(), "destination", "ls", "--collection", "Tools")
	jsonCode, jsonOut, _ := e.run(context.Background(), "--output", "json", "destination", "ls", "--collection", "Tools")

	if code != 0 || !strings.Contains(out, "Tools: team  (slack)") || !strings.Contains(out, "The team channel") || strings.Contains(out, "/hook/") {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
	if jsonCode != 0 || !strings.Contains(jsonOut, `"name": "team"`) || strings.Contains(jsonOut, "/hook/") || strings.Contains(jsonOut, "secret") {
		t.Errorf("json: exit %d\n%s", jsonCode, jsonOut)
	}
}

func TestDestination_Given_a_collection_with_none_When_listed_Then_it_says_where_to_add_one(t *testing.T) {
	e := newSendEnv(t)

	code, out, _ := e.run(context.Background(), "destination", "ls", "--collection", "Tools")

	if code != 0 || !strings.Contains(out, "No destinations") {
		t.Errorf("exit %d\n%s", code, out)
	}
}

func TestDestination_Given_a_receiver_that_accepts_When_tested_Then_a_sample_is_sent_that_says_a_run_passed_and_holds_no_secret(t *testing.T) {
	e, rcv := destinationEnv(t, http.StatusOK)

	code, out, errOut := e.run(context.Background(), "destination", "test", "team", "--collection", "Tools", "--env", "local")

	paths, texts := rcv.seen()
	if code != 0 || !strings.Contains(out, "Sent a test message to team.") || len(paths) != 1 || paths[0] != "/hook/"+demoPassword {
		t.Fatalf("exit %d\nstdout: %s\nstderr: %s\npaths %v", code, out, errOut, paths)
	}
	if !strings.Contains(texts[0], "Destination test passed") || strings.Contains(texts[0], demoPassword) {
		t.Errorf("the sample says %q", texts[0])
	}
}

func TestDestination_Given_a_receiver_that_refuses_When_tested_Then_it_fails_with_why_and_without_the_address(t *testing.T) {
	e, _ := destinationEnv(t, http.StatusForbidden)

	code, out, errOut := e.run(context.Background(), "destination", "test", "team", "--collection", "Tools", "--env", "local")

	if code == 0 || !strings.Contains(errOut, "did not accept") || !strings.Contains(errOut, "403") || strings.Contains(errOut+out, "/hook/") || strings.Contains(errOut+out, demoPassword) {
		t.Errorf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
}

func TestDestination_Given_a_name_the_collection_lacks_When_tested_Then_it_fails_and_names_it(t *testing.T) {
	e, rcv := destinationEnv(t, http.StatusOK)

	code, _, errOut := e.run(context.Background(), "destination", "test", "pagers", "--collection", "Tools", "--env", "local")

	paths, _ := rcv.seen()
	if code == 0 || !strings.Contains(errOut, "pagers") || len(paths) != 0 {
		t.Errorf("exit %d\n%s\nthe receiver got %v", code, errOut, paths)
	}
}

// ledgerRun writes a saved run of a flow of the User creation collection that left resources behind, where the CLI
// reads saved runs from.
func ledgerRun(t *testing.T, e *sendEnv, run string, resources []map[string]any) {
	t.Helper()
	doc := map[string]any{"id": run, "kind": "flow", "flow_path": "orders", "flow_name": "Orders", "env": "local", "status": "failed", "started": time.Now(), "nodes": []any{}, "resources": resources}
	data, err := json.Marshal(doc)
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(workspace.DataDir(settings.Paths{ConfigDir: filepath.Join(e.dir, "config")}, workspace.DefaultName, "01JA0000000000000000000001"), "runs", "01JA0000000000000000000F01")
	writeFile(t, filepath.Join(dir, run+".json"), string(data))
}

func resource(label, request, state string, secret bool) map[string]any {
	return map[string]any{"step": "undo", "label": label, "request": request, "when": "always", "state": state, "secret": secret, "with": map[string]string{"id": label}}
}

func TestLedger_Given_a_run_that_left_data_behind_When_listed_and_cleaned_Then_it_is_listed_then_removed(t *testing.T) {
	e := newSendEnv(t)
	ledgerRun(t, e, "20260101a", []map[string]any{resource("order 1", "config", "pending", false), resource("order 2", "config", "failed", false)})

	listCode, listOut, _ := e.run(context.Background(), "ledger", "ls", "--collection", "User creation")
	cleanCode, cleanOut, cleanErr := e.run(context.Background(), "ledger", "clean", "20260101a", "--collection", "User creation")
	afterCode, afterOut, _ := e.run(context.Background(), "ledger", "ls", "--collection", "User creation")

	if listCode != 0 || !strings.Contains(listOut, "20260101a") || !strings.Contains(listOut, "order 1") || !strings.Contains(listOut, "order 2") {
		t.Errorf("ls: exit %d\n%s", listCode, listOut)
	}
	if cleanCode != 0 || !strings.Contains(cleanOut, "removed 2, failed 0, skipped 0") {
		t.Errorf("clean: exit %d\n%s\n%s", cleanCode, cleanOut, cleanErr)
	}
	if afterCode != 0 || !strings.Contains(afterOut, "Nothing left behind") {
		t.Errorf("ls after: exit %d\n%s", afterCode, afterOut)
	}
}

func TestLedger_Given_an_entry_that_held_a_secret_When_cleaned_Then_it_is_skipped_with_why_and_the_exit_is_a_failure(t *testing.T) {
	e := newSendEnv(t)
	ledgerRun(t, e, "20260101a", []map[string]any{resource("secret one", "config", "pending", true)})

	code, out, errOut := e.run(context.Background(), "ledger", "clean", "--all", "--collection", "User creation")

	if code == 0 || !strings.Contains(out, "skipped 1") || !strings.Contains(out, "held a secret") || !strings.Contains(errOut, "could not be removed") {
		t.Errorf("exit %d\nstdout: %s\nstderr: %s", code, out, errOut)
	}
}

func TestLedger_Given_neither_a_run_nor_all_or_both_When_cleaned_Then_it_is_a_usage_error_and_nothing_is_sent(t *testing.T) {
	e := newSendEnv(t)
	ledgerRun(t, e, "20260101a", []map[string]any{resource("order 1", "config", "pending", false)})

	noneCode, _, noneErr := e.run(context.Background(), "ledger", "clean", "--collection", "User creation")
	bothCode, _, bothErr := e.run(context.Background(), "ledger", "clean", "20260101a", "--all", "--collection", "User creation")
	unknownCode, unknownOut, _ := e.run(context.Background(), "ledger", "clean", "20269999z", "--collection", "User creation")
	_, listOut, _ := e.run(context.Background(), "ledger", "ls", "--collection", "User creation")

	if noneCode == 0 || !strings.Contains(noneErr, "give a run id, or --all") || bothCode == 0 || !strings.Contains(bothErr, "give a run id, or --all") {
		t.Errorf("none: %d %s; both: %d %s", noneCode, noneErr, bothCode, bothErr)
	}
	if unknownCode != 0 || !strings.Contains(unknownOut, "Nothing to remove.") {
		t.Errorf("unknown run: exit %d\n%s", unknownCode, unknownOut)
	}
	if !strings.Contains(listOut, "order 1") {
		t.Errorf("the entry must still be listed:\n%s", listOut)
	}
}
