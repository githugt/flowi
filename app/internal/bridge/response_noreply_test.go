// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

func TestRequestService_Given_a_send_that_failed_with_no_answer_When_viewed_Then_the_response_is_no_reply_and_not_older(t *testing.T) {
	// Before: the window could not tell this record from a real response, so it drew "error · 134 µs", "Timings total 0s"
	// and an empty body toolbar under the reason, and called the record the previous response.
	reqs, v, pub, b := openLogin(t)
	b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusError,
		Diags:  diag.List{diag.New(diag.CodeDatasetRequest, diag.Location{}, map[string]string{"detail": "the path is outside the workspace"})},
		Record: &engine.Record{Version: "1", RequestPath: "auth/login", At: time.Now(), Kind: engine.KindDataset, Outcome: engine.OutcomeError, Timings: engine.Timings{Total: 134 * time.Microsecond}}}}

	reqs.Send(v.Node, "")
	got := pub.last["request"].(bridge.RequestView)

	if got.SendError == "" || got.Response == nil || !got.Response.NoReply || got.Response.Older {
		t.Fatalf("want a send error and a response that is no reply and not older: %q %+v", got.SendError, got.Response)
	}
}

func TestRequestService_Given_a_refused_send_over_a_real_response_When_viewed_Then_that_response_is_older_and_has_a_body(t *testing.T) {
	reqs, v, pub, b := openLogin(t)
	reqs.Send(v.Node, "") // the passing send of the fixture
	b.SendErr = errors.New("the backend is down")

	reqs.Send(v.Node, "")
	got := pub.last["request"].(bridge.RequestView)

	if got.SendError == "" || got.Response == nil || !got.Response.Older || got.Response.NoReply {
		t.Fatalf("want the earlier real response kept and marked older: %q %+v", got.SendError, got.Response)
	}
}

func TestRequestService_Given_a_send_that_passed_When_viewed_Then_it_is_neither_no_reply_nor_older(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)

	reqs.Send(v.Node, "")
	got := pub.last["request"].(bridge.RequestView)

	if got.Response == nil || got.Response.NoReply || got.Response.Older {
		t.Fatalf("a passing send: %+v", got.Response)
	}
}

// Before: a 404 was headed "This send did not go through" because its check failed.
func TestRequestService_Given_an_answer_that_fails_a_check_When_viewed_Then_the_send_is_not_called_failed(t *testing.T) {
	reqs, v, pub, b := openLogin(t)
	b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusFailed,
		Diags:  diag.List{diag.New(diag.CodeRunAssertFailed, diag.Location{}, map[string]string{"expr": "status == 200", "detail": "status = 404"})},
		Record: &engine.Record{Status: 404, Version: "1", RequestPath: "auth/login", At: time.Now()}}}

	reqs.Send(v.Node, "")
	got := pub.last["request"].(bridge.RequestView)

	if got.SendError != "" || got.Response == nil || got.Response.Older {
		t.Errorf("send error %q response %+v", got.SendError, got.Response)
	}
}

// Before: after opening an earlier response, a new send still showed the earlier one.
func TestRequestService_Given_an_earlier_response_open_When_sent_again_Then_the_new_one_is_shown(t *testing.T) {
	reqs, v, pub, _ := openLogin(t)
	reqs.Send(v.Node, "")
	first := pub.last["request"].(bridge.RequestView)
	reqs.ShowExchange(v.Node, first.Exchanges[0].ID)

	reqs.Send(v.Node, "")
	got := pub.last["request"].(bridge.RequestView)

	if got.ShowingHistory {
		t.Errorf("still shows the earlier response: %+v", got.Exchanges)
	}
}

// Before: an older 200 opened from the history stood under the latest send's "did not go through" box.
func TestRequestService_view_Given_an_older_response_When_the_latest_send_failed_Then_only_its_own_problem_is_said(t *testing.T) {
	reqs, v, pub, b := openLogin(t)
	reqs.Send(v.Node, "") // the passing send of the fixture
	b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusError,
		Diags:  diag.List{diag.New(diag.CodeDatasetRequest, diag.Location{}, map[string]string{"detail": "nothing is listening"})},
		Record: &engine.Record{Version: "1", RequestPath: "auth/login", At: time.Now(), Outcome: engine.OutcomeError}}}
	reqs.Send(v.Node, "")
	latest := pub.last["request"].(bridge.RequestView)

	reqs.ShowExchange(v.Node, latest.Exchanges[1].ID)
	older := pub.last["request"].(bridge.RequestView)
	reqs.ShowExchange(v.Node, latest.Exchanges[0].ID)
	failed := pub.last["request"].(bridge.RequestView)

	if older.SendError != "" {
		t.Errorf("over the older answer: %q", older.SendError)
	}
	if failed.SendError != latest.SendError || failed.SendError == "" {
		t.Errorf("over the failed send: %q, want %q", failed.SendError, latest.SendError)
	}
}

// Before: "Copy for a bug report" took the latest send while an older response was on screen.
func TestRequestService_BugReport_Given_an_older_response_on_screen_When_copied_Then_that_one_is_reported(t *testing.T) {
	reqs, v, pub, b := openLogin(t)
	reqs.Send(v.Node, "") // the 200 of the fixture
	b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusFailed,
		Record: &engine.Record{Status: 404, Version: "1", RequestPath: "auth/login", At: time.Now()}}}
	reqs.Send(v.Node, "")
	reqs.ShowExchange(v.Node, pub.last["request"].(bridge.RequestView).Exchanges[1].ID)

	older, err := reqs.BugReport(v.Node)
	if err != nil {
		t.Fatal(err)
	}
	reqs.ShowLatest(v.Node)
	latest, err := reqs.BugReport(v.Node)
	if err != nil {
		t.Fatal(err)
	}

	if strings.Contains(older.Text, "404") || !strings.Contains(latest.Text, "404") {
		t.Errorf("older:\n%s\nlatest:\n%s", older.Text, latest.Text)
	}
}
