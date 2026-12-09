// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"testing"

	"github.com/githugt/flowi/lib/engine"

	"github.com/githugt/flowi/app/internal/vm"
)

func TestResponseOf_Given_AnHTTPStatus_When_Viewed_Then_ItHasItsReason(t *testing.T) {
	// Before: the window had the number alone, with nowhere to say "Not Found".
	ex := vm.Exchange{Result: engine.SendResult{Status: engine.StatusFailed, Record: &engine.Record{Status: 404}}, Kept: "saved earlier"}

	got := responseOf(ex, vm.ViewJSON)

	if got.Code != "404" || got.Reason != "Not Found" || got.Origin != "saved earlier" {
		t.Errorf("code %q, reason %q, origin %q", got.Code, got.Reason, got.Origin)
	}
}

func TestReasonOf_Given_AGRPCCall_When_Viewed_Then_ThereIsNoReason(t *testing.T) {
	// Before: nothing said a gRPC code is already a word.
	rec := &engine.Record{Kind: engine.KindGRPC, GRPCCode: "NotFound", Status: 200}

	got := reasonOf(rec)

	if got != "" {
		t.Errorf("reason %q", got)
	}
}
