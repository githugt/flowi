// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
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
