// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/githugt/flowi/lib/engine"
)

func TestNotebookBodyText_Given_a_response_Then_a_credential_in_it_never_reaches_the_page(t *testing.T) {
	// Before: n/a. A notebook is a file in the collection and may be shared: a token in a result would be shared too.
	tests := []struct {
		name     string
		rec      engine.Record
		wantLang string
		hide     string
		show     string
	}{
		{"json credential field", engine.Record{Body: engine.Body{JSON: map[string]any{"id": 7, "access_token": "typed-tok"}}}, "json", "typed-tok", `"id": 7`},
		{"form credential field", engine.Record{Body: engine.Body{Text: "user=ada&password=typed-pw&note=hi", ContentType: "application/x-www-form-urlencoded"}}, "text", "typed-pw", "user=ada"},
		{"form field with an escaped name", engine.Record{Body: engine.Body{Text: "api%5Fkey=typed-key&x=1", ContentType: "application/x-www-form-urlencoded; charset=utf-8"}}, "text", "typed-key", "x=1"},
		{"plain text is left as it is", engine.Record{Body: engine.Body{Text: "password=not-a-form", ContentType: "text/plain"}}, "text", "", "password=not-a-form"},
		{"binary body is only counted", engine.Record{Body: engine.Body{Base64: "AAEC", Size: 3}}, "text", "AAEC", "(3 bytes, not shown)"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			text, lang := bodyText(tt.rec)

			if lang != tt.wantLang || (tt.hide != "" && strings.Contains(text, tt.hide)) || !strings.Contains(text, tt.show) {
				t.Errorf("lang %q, text:\n%s", lang, text)
			}
		})
	}
}

func TestNotebookBodyText_Given_a_message_record_or_an_empty_body_Then_there_is_nothing_to_show(t *testing.T) {
	message := engine.Record{Kind: engine.KindAsync, Body: engine.Body{Text: "hello"}}
	empty := engine.Record{}

	gotMessage, _ := bodyText(message)
	gotEmpty, langEmpty := bodyText(empty)

	if gotMessage != "" || gotEmpty != "" || langEmpty != "" {
		t.Errorf("message %q, empty %q %q", gotMessage, gotEmpty, langEmpty)
	}
}

func TestNotebookClip_Given_a_huge_body_Then_it_is_cut_on_a_character_and_says_how_much_is_left(t *testing.T) {
	long := strings.Repeat("é", maxNotebookBody) // two bytes each, so the limit falls inside a character

	got := clip(long)

	if !utf8.ValidString(got) || len(got) > maxNotebookBody+40 || !strings.Contains(got, "more bytes") {
		t.Errorf("clipped to %d bytes, valid %v: …%s", len(got), utf8.ValidString(got), got[max(0, len(got)-40):])
	}
	if short := "small"; clip(short) != short {
		t.Error("a short body was changed")
	}
}

func TestNotebookValueStrings_Given_values_Then_a_credential_is_hidden_and_a_long_one_is_cut_on_a_character(t *testing.T) {
	// Before: a long value was cut at a byte, which could split a character and leave invalid UTF-8 in the page.
	long := strings.Repeat("é", 150) // 300 bytes: byte 200 is inside a character? 200 is even, so use an odd start
	long = "x" + long

	got := valueStrings(map[string]any{"token": "typed-tok", "name": "ada", "long": long})

	if got["token"] != "(redacted)" || got["name"] != "ada" {
		t.Errorf("values %v", got)
	}
	if !utf8.ValidString(got["long"]) || !strings.HasSuffix(got["long"], "…") {
		t.Errorf("the long value is %q", got["long"])
	}
	if valueStrings(nil) != nil {
		t.Error("no values should be nil")
	}
}

func TestNotebooksRun_Given_a_notebook_that_is_not_there_Then_it_says_so(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0].Manifest.ID

	_, err := w.Notebooks().Run(context.Background(), c, "missing", NotebookRunOptions{})

	if !errors.Is(err, ErrNoNotebook) {
		t.Fatalf("err %v", err)
	}
}

func TestNotebooksRun_Given_only_Then_just_those_blocks_run_and_the_others_are_left_without_results(t *testing.T) {
	isolateTempDir(t)
	w := demoWorkspace(t)
	c := w.Collections().List()[0].Manifest.ID
	text := "# T\n\n```flowi\nname: one\nrequest: config\n```\n\n```flowi\nname: two\nrequest: config\n```\n"

	run, err := w.Notebooks().RunIn(context.Background(), c, "t", text, NotebookRunOptions{Env: "local", Only: []int{1}})

	if err != nil || len(run.Results) != 1 || run.Results[0].Index != 1 || run.Passed != 1 || strings.Count(run.Page, "<!-- flowi:result -->") != 1 {
		t.Fatalf("run %+v err %v", run, err)
	}
}

func TestNotebooksRun_Given_the_caller_stops_Then_the_blocks_not_yet_run_have_no_result_and_nothing_is_written(t *testing.T) {
	isolateTempDir(t)
	w := demoWorkspace(t)
	c := w.Collections().List()[0].Manifest.ID
	text := "# T\n\n```flowi\nrequest: config\n```\n"
	file := filepath.Join(w.Collections().List()[0].Root, "notebooks", "t.md")
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(text), 0o644); err != nil {
		t.Fatal(err)
	}
	ctx, stop := context.WithCancel(context.Background())
	stop()

	run, err := w.Notebooks().Run(ctx, c, "t", NotebookRunOptions{Env: "local", Write: true})

	got, _ := os.ReadFile(file)
	if err != nil || len(run.Results) != 0 || strings.Contains(string(got), "flowi:result") {
		t.Fatalf("run %+v err %v, file:\n%s", run, err, got)
	}
}
