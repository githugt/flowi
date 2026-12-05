// SPDX-License-Identifier: AGPL-3.0-or-later

package uidev

import (
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/githugt/flowi/lib/engine"
)

// The made-up order desk that answers "Create an order" when it is sent from its own editor, so "Send, then see what
// changed" can be looked at: the answer is a little different each time, as a real one is. The id and the creation time
// change on every send (the fields a person ignores), and over four sends the order is paid, a discount comes and goes,
// and the third send is a gateway error, so a good response after it is compared with the one before the error.
// Flow runs do not come through here: they use the fixed record (responseOf).

// orderDesk counts the sends it has answered.
type orderDesk struct {
	mu   sync.Mutex
	sent int
}

// answer is the record of the next send: rec with its body and status set. The status is the engine's too: a 503 is a failed send.
func (d *orderDesk) answer(rec engine.Record) (engine.Record, engine.Status) {
	d.mu.Lock()
	d.sent++
	n := d.sent
	d.mu.Unlock()

	body := map[string]any{
		"id":         fmt.Sprintf("o-%d", 100+n),
		"status":     "pending",
		"total":      39.8,
		"currency":   "EUR",
		"items":      []any{map[string]any{"sku": "A-100", "qty": 2}},
		"created_at": time.Now().UTC().Format(time.RFC3339),
	}
	status := engine.StatusPassed
	switch n % 4 {
	case 2: // paid, with a discount
		body["status"], body["total"], body["discount"] = "paid", 35.8, 4
	case 3: // the gateway gives up
		body = map[string]any{"error": "upstream_timeout", "message": "payments did not answer within 5000 ms"}
		rec.Status, status = 503, engine.StatusFailed
	case 0: // paid, the discount is gone and there is one more of the item
		body["status"], body["total"] = "paid", 35.8
		body["items"] = []any{map[string]any{"sku": "A-100", "qty": 3}}
	}
	raw, _ := json.Marshal(body) // a map of plain values always marshals
	rec.Body = engine.Body{JSON: body, ContentType: "application/json", Size: int64(len(raw))}
	return rec, status
}
