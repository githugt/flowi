// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"bytes"
	"errors"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
)

func TestParseReportFlags(t *testing.T) {
	tests := []struct {
		in      []string
		want    []reportSpec
		wantErr bool
	}{
		{in: []string{"junit=out.xml", "json=r.json", "markdown=r.md", "text=r.txt"},
			want: []reportSpec{{"junit", "out.xml"}, {"json", "r.json"}, {"markdown", "r.md"}, {"text", "r.txt"}}},
		{in: []string{"har=run.har"}, want: []reportSpec{{"har", "run.har"}}},
		{in: []string{"mermaid=run.mmd"}, want: []reportSpec{{"mermaid", "run.mmd"}}},
		{in: []string{"html=run.html"}, want: []reportSpec{{"html", "run.html"}}},
		{in: []string{"pdf=r.pdf"}, wantErr: true},
		{in: []string{"junit"}, wantErr: true},
		{in: []string{"junit="}, wantErr: true},
	}
	for _, tt := range tests {
		t.Run(strings.Join(tt.in, ","), func(t *testing.T) {
			got, err := parseReports(tt.in)

			var usage *UsageError
			if tt.wantErr != errors.As(err, &usage) {
				t.Fatalf("err %v", err)
			}
			if !tt.wantErr && len(got) != len(tt.want) {
				t.Fatalf("got %v", got)
			}
			for i := range got {
				if got[i] != tt.want[i] {
					t.Fatalf("got %v", got)
				}
			}
		})
	}
}

func TestPlainRunOutput_should_indent_by_path_and_end_with_summary(t *testing.T) {
	var out, errOut bytes.Buffer
	p := runText{out: &out, err: &errOut}
	fail := diag.New(diag.CodeRunAssertFailed, diag.Location{}, map[string]string{"check": "x", "message": "", "node": "n"})
	for _, ev := range []engine.Event{
		engine.NodeFinished{Path: "login", Node: "login", Status: engine.StatusPassed, Duration: 120 * time.Millisecond},
		engine.NodeFinished{Path: "login/pre:request:0/sign", Node: "sign", Status: engine.StatusPassed, Depth: 1},
		engine.NodeFinished{Path: "users[0]/create", Node: "create", Status: engine.StatusFailed, Duration: time.Millisecond, Diags: diag.List{fail}},
		engine.NodeFinished{Path: "users", Node: "users", Status: engine.StatusFailed, Duration: 5 * time.Millisecond},
		engine.Log{Path: "say", Node: "say", Message: "hello"},
		engine.Digest{Node: "d", Format: "markdown", Text: "# Digest\n"},
	} {
		p.event(ev)
	}
	p.summary(engine.RunResult{RunID: "R1", Seed: 7, Status: engine.StatusFailed, ReportFile: "/r.json"}, 2*time.Second)

	want := "✓ login  120ms\n" +
		"  ✗ users[0]/create  1ms\n" +
		"      FLW-RUN-001 assertion failed: x\n" +
		"✗ users  5ms\n" +
		"  log say: hello\n" +
		"# Digest\n" +
		"✗ failed  2s  run R1 · seed 7 · report /r.json\n"
	if out.String() != want {
		t.Fatalf("got:\n%s\nwant:\n%s", out.String(), want)
	}
}

func TestRunText_Given_each_kind_of_event_Then_the_line_says_how_the_step_ended_and_where_the_words_go(t *testing.T) {
	// Arrange
	timeout := diag.New(diag.CodeRunAssertFailed, diag.Location{}, map[string]string{"check": "status == 200", "message": "", "node": "n"})
	tests := []struct {
		name    string
		event   engine.Event
		out     string
		errText string
	}{
		{"a failure that a route handled", engine.NodeFinished{Path: "pay", Status: engine.StatusFailed, Handled: true, Duration: 2 * time.Millisecond, Diags: diag.List{timeout}}, "↷ pay  2ms\n    FLW-RUN-001 assertion failed: status == 200\n", ""},
		{"a step that errored on the way", engine.NodeFinished{Path: "pay", Status: engine.StatusError, Duration: time.Millisecond}, "! pay  1ms\n", ""},
		{"a step left out on purpose", engine.NodeFinished{Path: "audit", Status: engine.StatusSkipped}, "○ audit  0s\n", ""},
		{"a step that was cancelled", engine.NodeFinished{Path: "slow", Status: engine.StatusCancelled, Duration: 3 * time.Second}, "⊘ slow  3s\n", ""},
		{"a step inside a loop item", engine.NodeFinished{Path: "items[1]/get", Status: engine.StatusPassed, Duration: time.Millisecond}, "  ✓ items[1]/get  1ms\n", ""},
		{"a warning", engine.Warning{Diag: timeout}, "  ! FLW-RUN-001 assertion failed: status == 200\n", ""},
		{"a cancelled run", engine.RunCancelled{}, "", "cancelled — waiting for running nodes to stop\n"},
		{"a run that did not stop in time", engine.RunAborted{Grace: 5 * time.Second, Inflight: []string{"slow", "other"}}, "", "aborted after 5s; still running: slow, other\n"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			var out, errOut bytes.Buffer
			p := runText{out: &out, err: &errOut}

			// Act
			p.event(tt.event)

			// Assert
			if out.String() != tt.out || errOut.String() != tt.errText {
				t.Fatalf("stdout %q (want %q), stderr %q (want %q)", out.String(), tt.out, errOut.String(), tt.errText)
			}
		})
	}
}
