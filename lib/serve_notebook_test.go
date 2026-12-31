// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"errors"
	"net/http"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/serve/runs"
)

func TestStartRun_Given_a_notebook_When_started_Then_it_runs_and_says_which_block_failed(t *testing.T) {
	isolateTempDir(t)
	w := demoWorkspace(t)
	id := w.Collections().List()[0].Manifest.ID
	if err := w.Notebooks().Save(id, "nightly", "# Nightly\n\n```flowi\nrequest: no/such/request\n```\n", true); err != nil {
		t.Fatal(err)
	}

	h, err := w.startRun(context.Background(), runs.Request{Notebook: "nightly", Env: "local"})
	if err != nil {
		t.Fatal(err)
	}
	out := h.Wait()

	if out.Status != "failed" || len(out.Messages) != 1 || !strings.HasPrefix(out.Messages[0], "block 1: ") {
		t.Fatalf("outcome %+v", out)
	}
}

func TestServe_Given_a_token_When_a_notebook_is_posted_Then_it_runs_and_the_answer_says_how(t *testing.T) {
	isolateTempDir(t)
	w := demoWorkspace(t)
	id := w.Collections().List()[0].Manifest.ID
	if err := w.Notebooks().Save(id, "guides/nightly", "# Nightly\n\n```flowi\nrequest: no/such/request\n```\n", true); err != nil {
		t.Fatal(err)
	}
	token, err := w.Auth().NewTriggerToken()
	if err != nil {
		t.Fatal(err)
	}
	s := serveOnFreePorts(t, w)

	status, _, body := call(t, "POST", "http://"+s.TriggerAddr()+"/notebooks/guides%2Fnightly/run?wait=20s", token, `{"env":"local"}`)

	if status != http.StatusOK || !strings.Contains(body, `"status":"failed"`) || !strings.Contains(body, `"notebook":"guides/nightly"`) {
		t.Fatalf("%d %s", status, body)
	}
}

func TestStartRun_Given_no_such_notebook_Then_not_found(t *testing.T) {
	isolateTempDir(t)
	w := demoWorkspace(t)

	_, err := w.startRun(context.Background(), runs.Request{Notebook: "../flowi"})

	var se *runs.StartError
	if !errors.As(err, &se) || se.Kind != runs.KindNotFound {
		t.Fatalf("err %v", err)
	}
}
