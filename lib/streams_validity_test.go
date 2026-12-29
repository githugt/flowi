// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

// publishJSONRequest is a destination whose message is a JSON body.
func publishJSONRequest(server string) string {
	return fmt.Sprintf("id: 01JA00000000000000000000B2\nname: Publish JSON\nversions:\n  \"1\":\n    async:\n      protocol: ws\n      server: %q\n      channel: /\n      send:\n        body:\n          json: '{\"line\": \"{{payload}}\"}'\n", server)
}

func TestStreamsPublish_Given_a_json_destination_When_a_message_is_not_json_Then_it_is_set_aside_with_why_and_the_rest_are_sent(t *testing.T) {
	// Before: a message was sent to any destination, whatever it held, so a text line went to a JSON destination.
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"publish": publishJSONRequest(to.URL)})
	id := w.Collections().List()[0].Manifest.ID
	msgs := []CapturedMessage{{Seq: 1, Body: `{"id":1}`}, {Seq: 2, Body: `hello there`}, {Seq: 3, Body: `{"id":3}`}}

	r, err := w.Streams().Publish(context.Background(), PublishOptions{Collection: id, To: "publish", Messages: msgs})

	if err != nil {
		t.Fatal(err)
	}
	to.waitFor(t, 2)
	if r.Sent != 2 || len(r.Invalid) != 1 || r.Invalid[0].Seq != 2 || !strings.Contains(r.Invalid[0].Reason, "not valid JSON") || len(to.texts()) != 2 {
		t.Fatalf("sent %d invalid %+v got %q", r.Sent, r.Invalid, to.texts())
	}
}

func TestStreamsPublish_Given_a_json_destination_When_dry_Then_it_says_which_messages_are_not_valid_and_sends_nothing(t *testing.T) {
	// Before: a dry run counted every message as one that would be sent.
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"publish": publishJSONRequest(to.URL)})
	id := w.Collections().List()[0].Manifest.ID

	r, err := w.Streams().Publish(context.Background(), PublishOptions{Collection: id, To: "publish", Dry: true, Messages: []CapturedMessage{{Seq: 1, Body: `{"id":1}`}, {Seq: 2, Body: ``}}})

	if err != nil || r.Sent != 1 || len(r.Invalid) != 1 || r.Invalid[0].Seq != 2 || len(to.texts()) != 0 {
		t.Fatalf("err %v sent %d invalid %+v, the destination got %q", err, r.Sent, r.Invalid, to.texts())
	}
}

func TestStreamsPublish_Given_a_text_destination_When_a_message_is_not_json_Then_it_is_sent(t *testing.T) {
	// Before: n/a. Only a destination whose body is JSON asks for JSON; a text one takes any message.
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"publish": publishRequest(to.URL)})
	id := w.Collections().List()[0].Manifest.ID

	r, err := w.Streams().Publish(context.Background(), PublishOptions{Collection: id, To: "publish", Dry: true, Messages: []CapturedMessage{{Seq: 1, Body: `not json`}}})

	if err != nil || r.Sent != 1 || len(r.Invalid) != 0 {
		t.Fatalf("err %v sent %d invalid %+v", err, r.Sent, r.Invalid)
	}
}

func TestStreamsPublish_Given_on_progress_When_messages_are_dealt_with_Then_it_hears_how_many_of_how_many_in_order(t *testing.T) {
	// Before: a send said nothing until it was over.
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"publish": publishJSONRequest(to.URL)})
	id := w.Collections().List()[0].Manifest.ID
	var heard []string

	_, err := w.Streams().Publish(context.Background(), PublishOptions{
		Collection: id, To: "publish", Messages: []CapturedMessage{{Seq: 1, Body: `{"a":1}`}, {Seq: 2, Body: `x`}, {Seq: 3, Body: "has •••••• in it"}},
		OnProgress: func(done, total int) { heard = append(heard, fmt.Sprintf("%d/%d", done, total)) },
	})

	if err != nil || !slices.Equal(heard, []string{"1/3", "2/3", "3/3"}) {
		t.Fatalf("err %v heard %v", err, heard)
	}
}

func TestStreamsMessages_Given_a_capture_file_Then_its_messages_are_read_and_a_file_outside_is_refused(t *testing.T) {
	// Before: a capture file could only be replayed whole by name, never looked at first.
	w := streamWorkspace(t, nil)
	id := w.Collections().List()[0].Manifest.ID
	if _, err := w.Streams().Save(id, "captures/day.csv", []CapturedMessage{{Seq: 1, Body: `{"id":1}`}, {Seq: 2, Body: `{"id":2}`}}); err != nil {
		t.Fatal(err)
	}

	got, err := w.Streams().Messages(id, "captures/day.csv")
	_, outside := w.Streams().Messages(id, "../day.csv")

	if err != nil || len(got) != 2 || got[1].Body != `{"id":2}` || outside == nil {
		t.Fatalf("got %+v err %v, outside %v", got, err, outside)
	}
}

func TestRequestsNewFileOver_Given_a_capture_file_Then_the_new_request_reads_it_and_its_query_runs_as_it_is(t *testing.T) {
	// Before: a data file request started on a sample path, so using a recording as data meant typing its path and table.
	w := streamWorkspace(t, nil)
	id := w.Collections().List()[0].Manifest.ID
	if _, err := w.Streams().Save(id, "captures/day.csv", []CapturedMessage{{Seq: 1, Body: `{"id":1}`}}); err != nil {
		t.Fatal(err)
	}

	target, err := w.Requests().NewFileOver(context.Background(), id, "reports/day", "csv", "captures/day.csv")

	if err != nil {
		t.Fatal(err)
	}
	_, r, _ := w.requestFor(target)
	f := r.Versions[0].File
	if f == nil || f.Path != "captures/day.csv" || f.Query != "SELECT * FROM day LIMIT 10" {
		t.Fatalf("file block %+v", f)
	}
}

func TestIsCaptureFile_Given_files_When_asked_Then_only_a_file_with_the_capture_columns_is_one(t *testing.T) {
	// Before: n/a. Nothing told a capture file from any other CSV.
	w := streamWorkspace(t, nil)
	id := w.Collections().List()[0].Manifest.ID
	saved, err := w.Streams().Save(id, "captures/day.csv", []CapturedMessage{{Seq: 1, Body: `a`}})
	if err != nil {
		t.Fatal(err)
	}
	other := filepath.Join(filepath.Dir(saved), "notes.csv")
	if err := os.WriteFile(other, []byte("a,b\n1,2\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	if !IsCaptureFile(saved) || IsCaptureFile(other) || IsCaptureFile(filepath.Join(filepath.Dir(saved), "missing.csv")) {
		t.Fatalf("saved %v other %v", IsCaptureFile(saved), IsCaptureFile(other))
	}
}
