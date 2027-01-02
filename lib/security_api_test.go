// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/secprobe"
)

// Before: n/a. There was no security check.

func TestSendingCheckSecurity_Given_a_request_anyone_can_call_When_checked_Then_it_is_open_and_can_be_kept_as_a_test(t *testing.T) {
	// Arrange: an endpoint that never looks at the token it is sent.
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) { _, _ = io.WriteString(w, `{"users":[]}`) }))
	defer srv.Close()
	ws := demoWorkspace(t)
	m, err := ws.Collections().Init(t.TempDir()+"/shop", "shop", true)
	if err != nil {
		t.Fatal(err)
	}
	target, err := ws.Requests().New(m.ID, "admin-users")
	if err != nil {
		t.Fatal(err)
	}
	_, r, err := ws.requestFor(target)
	if err != nil {
		t.Fatal(err)
	}
	r.Versions[0].URL = srv.URL + "/admin/users"
	r.Versions[0].Headers = []model.KeyValue{{Key: "Authorization", Value: "Bearer example-token-123456"}}
	if err := ws.Requests().Save(target, r, SaveOptions{DropComments: true}); err != nil {
		t.Fatal(err)
	}

	// Act
	listed := ws.Sending().SecurityRequests(m.ID)
	got, err := ws.Sending().CheckSecurity(context.Background(), SecurityOptions{Collection: m.ID, Checks: []secprobe.Check{secprobe.NoToken}}, target.Request)
	if err != nil {
		t.Fatal(err)
	}

	// Assert
	if !slices.ContainsFunc(listed, func(x SecurityRequest) bool { return x.Path == "admin-users" && x.Method == "GET" && !x.Writes }) {
		t.Errorf("listed %+v", listed)
	}
	if got.Problem != "" || len(got.Cells) != 1 || got.Cells[0].Verdict != secprobe.Open {
		t.Fatalf("got %+v", got)
	}
	if strings.Contains(got.Cells[0].Finding.Sent, "example-token") {
		t.Errorf("sent %q", got.Cells[0].Finding.Sent)
	}
	kept, err := ws.Sending().KeepSecurityTest(*got.Cells[0].Finding)
	if err != nil {
		t.Fatal(err)
	}
	_, test, err := ws.requestFor(kept)
	if err != nil {
		t.Fatal(err)
	}
	if v := test.Versions[0]; v.Expect != "401, 403, 404" || v.URL != srv.URL+"/admin/users" || len(v.Headers) != 0 {
		t.Errorf("kept %+v", v)
	}
}

func TestSendingCheckSecurity_Given_a_request_that_writes_Then_it_needs_to_be_ticked(t *testing.T) {
	ws := demoWorkspace(t)
	c := ws.Collections().List()[0]
	listed := ws.Sending().SecurityRequests(c.Manifest.ID)
	i := slices.IndexFunc(listed, func(x SecurityRequest) bool { return x.Writes })
	if i < 0 {
		t.Fatal("no writing request in the example")
	}

	_, err := ws.Sending().CheckSecurity(context.Background(), SecurityOptions{Collection: c.Manifest.ID, Env: "local", Checks: secprobe.All()}, listed[i].ID)

	if err == nil || !strings.Contains(err.Error(), "changes data") {
		t.Errorf("err %v", err)
	}
}

func TestSendingCheckSecurity_Given_a_variable_without_a_value_When_checked_Then_the_reason_says_what_to_do(t *testing.T) {
	// Before: the row showed the engine's own message, "undefined `id` in URL of getOrder".
	ws := demoWorkspace(t)
	m, err := ws.Collections().Init(t.TempDir()+"/shop", "shop", true)
	if err != nil {
		t.Fatal(err)
	}
	target, err := ws.Requests().New(m.ID, "one-order")
	if err != nil {
		t.Fatal(err)
	}
	_, r, err := ws.requestFor(target)
	if err != nil {
		t.Fatal(err)
	}
	r.Versions[0].URL = "http://127.0.0.1:1/orders/{{id}}"
	if err := ws.Requests().Save(target, r, SaveOptions{DropComments: true}); err != nil {
		t.Fatal(err)
	}

	got, err := ws.Sending().CheckSecurity(context.Background(), SecurityOptions{Collection: m.ID, Checks: []secprobe.Check{secprobe.NoToken}}, target.Request)

	if err != nil {
		t.Fatal(err)
	}
	if want := "Not checked: {{id}} has no value. Set it in the environment, then run again."; got.Problem != want {
		t.Errorf("problem %q", got.Problem)
	}
}
