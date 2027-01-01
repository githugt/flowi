// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"bytes"
	"encoding/json"
	"log/slog"
	"sync"
)

// deduped says whether name carries one whole view the window replaces outright, so sending the same bytes again
// changes nothing on screen. One-off events (notices, prompts, open, close) are never held back, and neither are the
// per-tab views (flow, flowrun, flowhistory, request, environment): a tab that closes and opens again, or a flow view
// that replaces the run it held, needs the same bytes a second time.
func deduped(name string) bool {
	switch name {
	case "workspace", "sidebar", "panels", "replayer", "recorder", "runner", "blueprints", "auths":
		return true
	}
	return false
}

// DedupeEmit wraps emit so a view event whose bytes equal the last one sent under the same name is not sent again.
// The view is marshalled once, here, and passed on as json.RawMessage, so the window sees the same JSON as before.
//
// Before: a reload, a validation or a log line re-sent whole views that had not changed, and each large one went
// over the bridge and through the front end's state again. Memory is bounded: one byte slice per event name.
func DedupeEmit(emit Emit) Emit {
	var mu sync.Mutex
	last := map[string][]byte{}
	return func(name string, data any) {
		if !deduped(name) {
			emit(name, data)
			return
		}
		b, err := json.Marshal(data)
		if err != nil {
			slog.Warn("an event could not be encoded", "event", name, "error", err)
			emit(name, data)
			return
		}
		mu.Lock()
		same := bytes.Equal(last[name], b)
		last[name] = b
		mu.Unlock()
		if !same {
			emit(name, json.RawMessage(b))
		}
	}
}
