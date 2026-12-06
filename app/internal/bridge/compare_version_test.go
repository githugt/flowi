// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// sendTwoVersions sends version 1 of the login request, adds version 2 and sends that with another answer.
func sendTwoVersions(t *testing.T) (reqs *bridge.RequestService, node string, exchanges []bridge.ExchangeChoice) {
	t.Helper()
	reqs, v, pub, b := openLogin(t)
	reqs.Send(v.Node, "")
	if err := reqs.NewVersion(v.Node, "2"); err != nil {
		t.Fatal(err)
	}
	b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusPassed, Seed: 8,
		Record: &engine.Record{Status: 200, Version: "2", RequestPath: "auth/login", Body: engine.Body{JSON: map[string]any{"ok": true, "extra": 1}}}}}
	reqs.Send(v.Node, "")
	return reqs, v.Node, pub.last["request"].(bridge.RequestView).Exchanges
}

func TestRequestService_CompareWith_Given_a_send_of_another_version_When_picked_Then_it_is_compared(t *testing.T) {
	// Before: only sends of the shown version could be compared, so "what did version 2 change in the answer?" had no
	// way to be asked.
	reqs, node, exchanges := sendTwoVersions(t)
	older := exchanges[1]

	got, err := reqs.CompareWith(node, older.ID)

	if err != nil || older.Version == exchanges[0].Version || got.OlderVersion != older.Version || got.NewerVersion != exchanges[0].Version {
		t.Fatalf("err %v diff %+v (exchanges %+v)", err, got, exchanges)
	}
	if len(got.Body) != 1 || got.Body[0].Path != "$.extra" || got.Body[0].Kind != "added" {
		t.Fatalf("body %+v", got.Body)
	}
}

func TestRequestService_ComparePrevious_Given_only_another_version_before_Then_there_is_nothing_to_compare(t *testing.T) {
	// The automatic comparison stays within a version: a send of another one is only compared when it is picked.
	reqs, node, _ := sendTwoVersions(t)

	_, err := reqs.ComparePrevious(node)

	if err == nil || !strings.Contains(err.Error(), "no earlier response") {
		t.Fatalf("err %v", err)
	}
}
