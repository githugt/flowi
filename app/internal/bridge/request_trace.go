// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"encoding/json"
	"fmt"
	"time"

	"github.com/githugt/flowi/lib/engine"

	"github.com/githugt/flowi/app/internal/vm"
)

// PhaseView is one bar of the waterfall.
type PhaseView struct {
	Name    string  `json:"name"`
	StartMs float64 `json:"startMs"`
	Ms      float64 `json:"ms"`
}

// MessageView is a message a message or gRPC request sent or received.
type MessageView struct {
	Direction string `json:"direction"` // sent or received
	At        string `json:"at"`
	Body      string `json:"body"`
	Key       string `json:"key,omitempty"`
	Kind      string `json:"kind,omitempty"` // json, text or binary; empty for a message with no body
	Type      string `json:"type,omitempty"` // the protocol's name for the message: an SSE event name, a WebSocket frame kind
	// Where a broker put the message and what came with it: a Kafka partition and offset, a JetStream sequence,
	// and the message headers. Zero and empty for a protocol with no word for them.
	Partition int32  `json:"partition,omitempty"`
	Offset    int64  `json:"offset,omitempty"`
	Sequence  uint64 `json:"sequence,omitempty"`
	Headers   []Pair `json:"headers,omitempty"`
	// Size is the body's size in bytes, which for a binary body is not the length of Body (a note saying so), and Hex
	// is a dump of a binary body's first bytes: the bytes are not text, so the Hex view has nothing else to show.
	Size int64  `json:"size,omitempty"`
	Hex  string `json:"hex,omitempty"`
}

// PipelineRowView is a line of the pipeline: the hooks and the request, in
// the order they run, with how the last send went at each.
type PipelineRowView struct {
	Kind     string  `json:"kind"` // section, node, api or builtin (the engine's own step, see builtInRows)
	Title    string  `json:"title"`
	Detail   string  `json:"detail"`
	Level    string  `json:"level,omitempty"`   // a hook step: collection, folder, request or version
	Source   string  `json:"source,omitempty"`  // a hook step of the collection or a folder: the file it is written in
	Summary  string  `json:"summary,omitempty"` // a hook step: what it does, in a line
	Method   string  `json:"method,omitempty"`
	Tip      string  `json:"tip,omitempty"`
	State    string  `json:"state"` // idle, running, passed, failed or not-run
	Reason   string  `json:"reason,omitempty"`
	Duration float64 `json:"ms"`
}

func phasesOf(t engine.Timings, kind string) []PhaseView {
	out := []PhaseView{}
	for _, p := range vm.Waterfall(t, kind) {
		out = append(out, PhaseView{Name: p.Name, StartMs: ms(p.Start), Ms: ms(p.Duration)})
	}
	return out
}

func ms(d time.Duration) float64 { return float64(d) / float64(time.Millisecond) }

func messagesOf(in []engine.RecordMessage) []MessageView {
	out := []MessageView{}
	for _, m := range in {
		body := m.Body.Text
		if body == "" && m.Body.Parsed() != nil {
			body = jsonText(m.Body.Parsed())
		}
		kind := messageKind(m.Body)
		hex := ""
		if kind == "binary" {
			body = fmt.Sprintf("(binary, %d bytes)", m.Body.Size) // the bytes are not text; say what is there
			hex = vm.BodyHex(m.Body)
		}
		var headers []Pair
		for _, h := range m.Headers {
			headers = append(headers, Pair{Key: h.Name, Value: h.Value})
		}
		out = append(out, MessageView{Direction: m.Direction, At: m.At.Local().Format(time.TimeOnly), Body: body, Key: m.Key, Kind: kind, Type: m.Type,
			Partition: m.Partition, Offset: m.Offset, Sequence: m.Sequence, Headers: headers, Size: m.Body.Size, Hex: hex})
	}
	return out
}

// messageKind names what a message body is, for the type pill on its row.
func messageKind(b engine.Body) string {
	switch {
	case b.Base64 != "":
		return "binary"
	case b.Parsed() != nil:
		return "json"
	case b.Text != "":
		return "text"
	}
	return ""
}

func pipelineOf(r *vm.Request, trace *vm.Trace) []PipelineRowView {
	out := []PipelineRowView{}
	for _, row := range r.Pipeline(trace) {
		kind := map[vm.RowKind]string{vm.RowSection: "section", vm.RowNode: "node", vm.RowAPI: "api"}[row.Kind]
		state := map[vm.StepState]string{vm.StepIdle: "idle", vm.StepRunning: "running", vm.StepPassed: "passed", vm.StepFailed: "failed", vm.StepNotRun: "not-run"}[row.State]
		out = append(out, PipelineRowView{Kind: kind, Title: row.Title, Detail: row.Detail, Level: row.Level, Source: row.Source, Summary: row.Summary, Method: row.Method, Tip: row.Tip, State: state, Reason: row.Reason, Duration: ms(row.Duration)})
	}
	return out
}

// jsonText is v as indented JSON; text that cannot be encoded shows as "".
func jsonText(v any) string {
	data, err := json.MarshalIndent(v, "", "  ")
	if err != nil {
		return "" // a parsed body always encodes; nothing useful to show otherwise
	}
	return string(data)
}

// liveOf is the messages a running message request has received so far.
func liveOf(t *vm.Trace) []MessageView {
	if t == nil {
		return []MessageView{}
	}
	return messagesOf(t.Messages())
}
