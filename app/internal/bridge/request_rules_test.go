// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"slices"
	"testing"

	"github.com/githugt/flowi/app/internal/bridge"
)

func TestRequestService_Given_an_open_request_When_viewed_Then_the_view_carries_the_editors_decisions(t *testing.T) {
	// Before: the editor worked out its sections, the checks' help and the Simple body choice itself.
	reqs, v, pub, _ := openLogin(t)

	reqs.Send(v.Node, "")
	got := pub.last["request"].(bridge.RequestView)

	if !slices.Contains(got.Sections.All, "Examples") || got.Sections.Main[0] != "Params" || got.CheckContext != "request.check" || got.CheckExample == "" || got.Hooks.BuiltInAt < -1 {
		t.Fatalf("sections %v, check help %q %q, hooks %+v", got.Sections, got.CheckContext, got.CheckExample, got.Hooks)
	}
}

func TestRequestService_Given_a_refused_send_over_a_real_response_When_viewed_Then_it_shows_as_previous(t *testing.T) {
	// Before: the response pane decided this from older and noReply.
	reqs, v, pub, b := openLogin(t)
	reqs.Send(v.Node, "")
	b.SendErr = errors.New("the backend is down")

	reqs.Send(v.Node, "")
	got := pub.last["request"].(bridge.RequestView)

	if got.Response == nil || !got.Response.ShowsPrevious {
		t.Fatalf("want the older response shown as previous: %+v", got.Response)
	}
}
