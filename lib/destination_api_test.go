// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// receiver is a chat service: it keeps what it was sent and answers with status.
type receiver struct {
	mu     sync.Mutex
	status int
	got    []map[string]any
	paths  []string
}

func (r *receiver) ServeHTTP(w http.ResponseWriter, req *http.Request) {
	data, _ := io.ReadAll(req.Body)
	var body map[string]any
	_ = json.Unmarshal(data, &body) // a body that is not JSON is recorded as empty
	r.mu.Lock()
	r.got = append(r.got, body)
	r.paths = append(r.paths, req.URL.Path)
	status := r.status
	r.mu.Unlock()
	w.WriteHeader(status)
}

func TestDestinations_Given_destinations_When_saved_Then_they_are_listed_after_a_reload(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	collection := w.Collections().List()[0].Manifest.ID
	want := []model.Destination{
		{Name: "team", Kind: model.DestSlack, URL: "{{secret.slack_hook}}"},
		{Name: "oncall", Kind: model.DestPagerDuty, Key: "{{secret.pd_key}}", Severity: model.SeverityCritical},
	}

	// Act
	err := w.Collections().SetDestinations(collection, want, SaveOptions{})
	got, listErr := w.Collections().Destinations(collection)

	// Assert
	if err != nil || listErr != nil {
		t.Fatalf("save %v, list %v", err, listErr)
	}
	if len(got) != 2 || got[0] != want[0] || got[1] != want[1] {
		t.Errorf("got %+v, want %+v", got, want)
	}
}

func TestDestinations_Given_one_that_cannot_be_used_When_saved_Then_FLW_DEST_001_and_nothing_is_written(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	collection := w.Collections().List()[0].Manifest.ID
	bad := []model.Destination{{Name: "team", Kind: model.DestSlack}, {Name: "log", Kind: model.DestRequest, Request: "no/such/request"}}

	// Act
	err := w.Collections().SetDestinations(collection, bad, SaveOptions{})

	// Assert
	var list *diag.ListError
	if !errors.As(err, &list) || len(list.List) != 2 || list.List[0].Code != diag.CodeDestInvalid {
		t.Fatalf("err = %v", err)
	}
	if got, _ := w.Collections().Destinations(collection); len(got) != 0 {
		t.Errorf("nothing may be saved, got %+v", got)
	}
}

func TestTestDestination_Given_a_receiver_that_accepts_When_tested_Then_sent_and_the_secret_stays_out_of_the_message(t *testing.T) {
	// Arrange
	isolateTempDir(t)
	rcv := &receiver{status: http.StatusOK}
	srv := httptest.NewServer(rcv)
	t.Cleanup(srv.Close)
	w := demoWorkspace(t)
	collection := w.Collections().List()[0].Manifest.ID
	dest := model.Destination{Name: "team", Kind: model.DestSlack, URL: srv.URL + "/hook/{{secret.password}}"}
	if err := w.Collections().SetDestinations(collection, []model.Destination{dest}, SaveOptions{}); err != nil {
		t.Fatal(err)
	}

	// Act
	got, err := w.Sending().TestDestination(context.Background(), collection, "team", "local")

	// Assert
	if err != nil || !got.Sent {
		t.Fatalf("result %+v, err %v", got, err)
	}
	if len(rcv.got) != 1 || rcv.paths[0] != "/hook/demo" {
		t.Fatalf("receiver got %v at %v: the address must read the secret", rcv.got, rcv.paths)
	}
	if text, _ := rcv.got[0]["text"].(string); !strings.Contains(text, "Destination test passed") || strings.Contains(text, "demo") {
		t.Errorf("text = %q", text)
	}
}

func TestTestDestination_Given_a_receiver_that_refuses_When_tested_Then_the_problem_says_so_without_the_address(t *testing.T) {
	// Arrange
	isolateTempDir(t)
	rcv := &receiver{status: http.StatusForbidden}
	srv := httptest.NewServer(rcv)
	t.Cleanup(srv.Close)
	w := demoWorkspace(t)
	collection := w.Collections().List()[0].Manifest.ID
	dest := model.Destination{Name: "team", Kind: model.DestSlack, URL: srv.URL + "/hook/{{secret.password}}"}
	if err := w.Collections().SetDestinations(collection, []model.Destination{dest}, SaveOptions{}); err != nil {
		t.Fatal(err)
	}

	// Act
	got, err := w.Sending().TestDestination(context.Background(), collection, "team", "local")

	// Assert
	// Before: a hook Slack had revoked answered 403 and a digest step said nothing was wrong beyond a status.
	if err != nil || got.Sent {
		t.Fatalf("result %+v, err %v", got, err)
	}
	if !strings.Contains(got.Problem, "403") || strings.Contains(got.Problem, "demo") || strings.Contains(got.Problem, srv.URL) {
		t.Errorf("problem = %q", got.Problem)
	}
}

func TestTestDestination_Given_an_unknown_name_When_tested_Then_the_problem_names_the_known_ones(t *testing.T) {
	// Arrange
	isolateTempDir(t)
	w := demoWorkspace(t)
	collection := w.Collections().List()[0].Manifest.ID

	// Act
	_, err := w.Sending().TestDestination(context.Background(), collection, "pagers", "local")

	// Assert
	// The draft flow is validated before it runs, so the unknown name is refused rather than failing at the step.
	if err == nil || !strings.Contains(err.Error(), "pagers") {
		t.Fatalf("err = %v", err)
	}
}
