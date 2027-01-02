// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"

	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// Before: past sends were a time, a status, a duration and a size, so two sends to different places looked alike.
func TestRequestService_View_Given_sends_to_two_addresses_Then_the_history_names_each(t *testing.T) {
	// Arrange
	reqs, node, b := openChecksRequest(t)
	send := func(url string) {
		b.NextSend = &vmtest.Sending{Result: engine.SendResult{Status: engine.StatusPassed, Record: &engine.Record{Status: 200, Request: engine.SentRequest{Method: "GET", URL: url}}}}
		reqs.Send(node, "")
	}

	// Act
	send("https://shop.example.test/orders/1")
	send("https://shop.example.test/orders/2?full=1")
	view, err := reqs.Open(node)

	// Assert
	if err != nil || len(view.Exchanges) != 2 {
		t.Fatalf("exchanges %+v err %v", view.Exchanges, err)
	}
	newest, oldest := view.Exchanges[0].Label, view.Exchanges[1].Label
	if !strings.HasSuffix(newest, "· /orders/2?full=1") || !strings.HasSuffix(oldest, "· /orders/1") {
		t.Errorf("labels %q and %q", newest, oldest)
	}
}
