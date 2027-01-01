// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/serve/runs"
	"github.com/githugt/flowi/lib/serve/scheduler"
)

func toldWorkspace(t *testing.T, kind string) (*Workspace, string, *receiver) {
	t.Helper()
	isolateTempDir(t)
	rcv := &receiver{status: http.StatusOK}
	srv := httptest.NewServer(rcv)
	t.Cleanup(srv.Close)
	w := demoWorkspace(t)
	c := w.Collections().List()[0].Manifest
	dest := model.Destination{Name: "team", Kind: kind, URL: srv.URL + "/hook/{{secret.password}}", Key: "{{secret.password}}"}
	if err := w.Collections().SetDestinations(c.ID, []model.Destination{dest}, SaveOptions{}); err != nil {
		t.Fatal(err)
	}
	return w, c.Name, rcv
}

func failedAlert(collection string) scheduler.Alert {
	return scheduler.Alert{Schedule: "nightly", Flow: "no-such-flow", Collection: collection, Env: "local",
		Record: runs.Record{Status: "did not start", Outcome: runs.Outcome{Messages: []string{"there is no such flow"}}}}
}

// Before: a schedule's alert went only to an address written in the schedule itself.
func TestTellDestination_Given_a_run_that_could_not_start_When_told_Then_the_destination_gets_the_reason(t *testing.T) {
	w, collection, rcv := toldWorkspace(t, model.DestSlack)

	err := w.tellDestination(context.Background(), failedAlert(collection), "team", false)

	if err != nil || len(rcv.got) != 1 || rcv.paths[0] != "/hook/demo" {
		t.Fatalf("err %v, got %v at %v", err, rcv.got, rcv.paths)
	}
	body := rcv.got[0]
	if text, _ := body["text"].(string); !strings.Contains(text, "no-such-flow") || !strings.Contains(text, "there is no such flow") {
		t.Errorf("message %v", body)
	}
}

func TestTellDestination_Given_a_chat_destination_When_told_to_recover_Then_nothing_is_sent(t *testing.T) {
	w, collection, rcv := toldWorkspace(t, model.DestSlack)
	a := failedAlert(collection)
	a.Record.Status = "passed"

	if err := w.tellDestination(context.Background(), a, "team", true); err != nil || len(rcv.got) != 0 {
		t.Fatalf("err %v, got %v", err, rcv.got)
	}
}

func TestSchedules_Given_a_destination_the_collection_lacks_When_added_Then_it_is_refused(t *testing.T) {
	w, _, _ := toldWorkspace(t, model.DestSlack)
	flow := w.Collections().List()[0].Flows[0]

	err := w.Schedules().Add(model.Schedule{Name: "nightly", Flow: string(flow.ID), Cron: "@daily", OnFailure: "nobody-here"})

	if err == nil || !strings.Contains(err.Error(), "nobody-here") || len(w.Schedules().List()) != 0 {
		t.Fatalf("err = %v", err)
	}
}
