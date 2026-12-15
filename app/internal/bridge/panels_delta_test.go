// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"encoding/json"
	"fmt"
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

type sentEvent struct {
	name string
	data any
}

// panelsApp is an app whose emitted events are collected, after its start-up events.
func panelsApp(t *testing.T) (*App, *[]sentEvent) {
	t.Helper()
	var sent []sentEvent
	app := NewApp(&vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}, NewInlineActor(), func(name string, data any) {
		sent = append(sent, sentEvent{name, data})
	})
	app.Start(t.Context())
	sent = nil
	return app, &sent
}

// Before: every log line sent the whole panels view (log, problems, history) to the window.
func TestPanelsService_Given_a_log_line_When_it_is_added_Then_only_the_line_is_sent(t *testing.T) {
	app, sent := panelsApp(t)
	app.log.Begin("send 1") // the first view carries everything; later lines carry themselves
	*sent = nil

	app.log.Add("→ GET https://s/a")
	app.log.Add("← 200 (3ms)")

	if len(*sent) != 2 || (*sent)[0].name != "panelslog" || (*sent)[1].name != "panelslog" {
		t.Fatalf("events %+v, want two panelslog", *sent)
	}
	got := (*sent)[1].data.(LogAppend)
	if got.From != app.log.Seq()-1 || got.To != app.log.Seq() || len(got.Sections) != 1 || got.Sections[0].Title != "" ||
		len(got.Sections[0].Lines) != 1 || got.Sections[0].Lines[0].Message != "← 200 (3ms)" || got.Sections[0].Lines[0].Tone != "success" {
		t.Fatalf("append %+v", got)
	}
}

func TestPanelsService_Given_a_changed_history_When_a_log_line_follows_Then_the_whole_view_goes_once(t *testing.T) {
	app, sent := panelsApp(t)
	app.log.Begin("send 1")
	*sent = nil

	app.history.Clear()
	app.log.Add("line")
	app.log.Add("line two")

	names := []string{}
	for _, e := range *sent {
		names = append(names, e.name)
	}
	if fmt.Sprint(names) != "[panels panelslog panelslog]" {
		t.Fatalf("events %v", names)
	}
	last := (*sent)[len(*sent)-1].data.(LogAppend)
	if last.To != app.log.Seq() {
		t.Fatalf("last append ends at %d, log is at %d", last.To, app.log.Seq())
	}
}

func TestPanelsService_Given_a_cleared_log_When_the_next_line_is_added_Then_the_view_is_whole_and_the_numbers_go_on(t *testing.T) {
	app, sent := panelsApp(t)
	app.log.Add("one")
	*sent = nil

	app.log.Clear()
	whole := (*sent)[0]
	app.log.Add("two")

	p, ok := whole.data.(Panels)
	if whole.name != "panels" || !ok || len(p.Log) != 0 || p.LogSeq != 1 {
		t.Fatalf("after Clear: %s %+v", whole.name, whole.data)
	}
	next := (*sent)[len(*sent)-1].data.(LogAppend)
	if next.From != 1 || next.To != 2 {
		t.Fatalf("append %+v continues from the cleared view's LogSeq", next)
	}
}

func TestPanelsService_State_should_carry_the_log_number_the_events_continue_from(t *testing.T) {
	app, _ := panelsApp(t)
	app.log.Begin("send")
	app.log.Add("a")

	got := app.Panels().State()

	if got.LogSeq != 2 {
		t.Fatalf("LogSeq %d, want 2", got.LogSeq)
	}
}

// Measures what a log line costs on the wire, before (the whole view) and after (the line).
func TestPanelsService_Given_a_5000_line_log_When_a_line_is_added_Then_the_payload_is_tiny(t *testing.T) {
	app, sent := panelsApp(t)
	app.log.Begin("run")
	for i := range 4999 {
		app.log.Add(fmt.Sprintf("← 200 (%d ms) some log text that is about as long as a real line", i))
	}
	*sent = nil
	whole, _ := json.Marshal(app.Panels().State())

	app.log.Add("← 200 (1 ms) the next line")

	delta, _ := json.Marshal((*sent)[0].data)
	t.Logf("whole panels view %d bytes, one appended line %d bytes", len(whole), len(delta))
	if len(delta)*100 > len(whole) {
		t.Fatalf("delta %d bytes against %d for the whole view", len(delta), len(whole))
	}
}
