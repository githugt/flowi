// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestStreamsPublish_Given_the_caller_stops_part_way_Then_the_rest_are_not_sent_and_what_was_sent_is_reported(t *testing.T) {
	// Before: n/a. Stop on a send is how a person ends a long replay; nothing asserted that it ends it.
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"publish": publishRequest(to.URL)})
	id := w.Collections().List()[0].Manifest.ID
	ctx, stop := context.WithCancel(context.Background())
	defer stop()
	msgs := []CapturedMessage{{Seq: 1, Body: "one"}, {Seq: 2, Body: "two"}, {Seq: 3, Body: "three"}}

	r, err := w.Streams().Publish(ctx, PublishOptions{
		Collection: id, To: "publish", Messages: msgs,
		OnProgress: func(done, _ int) {
			if done == 1 {
				stop()
			}
		},
	})

	to.waitFor(t, 1)
	if !errors.Is(err, context.Canceled) || r.Sent != 1 || !slices.Equal(to.texts(), []string{"one"}) {
		t.Fatalf("err %v, sent %d, the destination got %q", err, r.Sent, to.texts())
	}
}

func TestStreamsPublish_Given_a_request_that_is_not_there_Then_it_is_an_error_and_nothing_is_sent(t *testing.T) {
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"publish": publishRequest(to.URL)})
	id := w.Collections().List()[0].Manifest.ID

	_, err := w.Streams().Publish(context.Background(), PublishOptions{Collection: id, To: "no/such", Messages: []CapturedMessage{{Seq: 1, Body: "a"}}})

	if err == nil || len(to.texts()) != 0 {
		t.Fatalf("err %v, the destination got %q", err, to.texts())
	}
}

func TestStreamsPublish_Given_no_messages_Then_nothing_is_sent_and_it_is_not_an_error(t *testing.T) {
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"publish": publishRequest(to.URL)})
	id := w.Collections().List()[0].Manifest.ID
	var heard int

	r, err := w.Streams().Publish(context.Background(), PublishOptions{Collection: id, To: "publish", OnProgress: func(int, int) { heard++ }})

	if err != nil || r.Sent != 0 || len(r.Failed) != 0 || heard != 0 {
		t.Fatalf("err %v sent %d failed %v progress calls %d", err, r.Sent, r.Failed, heard)
	}
}

func TestStreamsPublish_Given_a_destination_that_cannot_be_reached_Then_each_failure_counts_as_dealt_with_in_the_progress(t *testing.T) {
	w := streamWorkspace(t, map[string]string{"publish": publishRequest("ws://127.0.0.1:1")})
	id := w.Collections().List()[0].Manifest.ID
	var last [2]int

	r, err := w.Streams().Publish(context.Background(), PublishOptions{
		Collection: id, To: "publish", Messages: []CapturedMessage{{Seq: 1, Body: "a"}, {Seq: 2, Body: "b"}},
		OnProgress: func(done, total int) { last = [2]int{done, total} },
	})

	if err != nil || r.Sent != 0 || len(r.Failed) != 2 || last != [2]int{2, 2} {
		t.Fatalf("err %v sent %d failed %v last progress %v", err, r.Sent, r.Failed, last)
	}
}

func TestStreamsReplay_Given_dry_Then_the_file_is_read_and_counted_and_nothing_is_sent(t *testing.T) {
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"publish": publishRequest(to.URL)})
	id := w.Collections().List()[0].Manifest.ID
	if _, err := w.Streams().Save(id, "captures/m.csv", []CapturedMessage{{Seq: 1, Body: "a"}, {Seq: 2, Body: "b"}}); err != nil {
		t.Fatal(err)
	}

	r, err := w.Streams().Replay(context.Background(), ReplayOptions{From: "captures/m.csv", To: "publish", Dry: true})

	if err != nil || r.Sent != 2 || len(to.texts()) != 0 {
		t.Fatalf("err %v sent %d, the destination got %q", err, r.Sent, to.texts())
	}
}

func TestStreamsReplay_Given_a_file_that_is_missing_or_holds_only_the_columns_Then_the_first_is_an_error_and_the_second_sends_nothing(t *testing.T) {
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"publish": publishRequest(to.URL)})
	id := w.Collections().List()[0].Manifest.ID
	if _, err := w.Streams().Save(id, "captures/empty.csv", nil); err != nil {
		t.Fatal(err)
	}

	_, missing := w.Streams().Replay(context.Background(), ReplayOptions{From: "captures/none.csv", To: "publish"})
	empty, emptyErr := w.Streams().Replay(context.Background(), ReplayOptions{From: "captures/empty.csv", To: "publish"})

	if missing == nil || !strings.Contains(missing.Error(), "reading the capture") {
		t.Errorf("a missing file: %v", missing)
	}
	if emptyErr != nil || empty.Sent != 0 || len(to.texts()) != 0 {
		t.Errorf("an empty capture: err %v sent %d", emptyErr, empty.Sent)
	}
}

func TestStreamsReplay_Given_a_request_that_is_not_there_Then_it_is_an_error(t *testing.T) {
	w := streamWorkspace(t, map[string]string{})
	id := w.Collections().List()[0].Manifest.ID
	if _, err := w.Streams().Save(id, "captures/m.csv", []CapturedMessage{{Seq: 1, Body: "a"}}); err != nil {
		t.Fatal(err)
	}

	_, err := w.Streams().Replay(context.Background(), ReplayOptions{From: "captures/m.csv", To: "no/such"})

	if err == nil {
		t.Fatal("a replay to a request that does not exist did not fail")
	}
}

func TestStreamsSave_Given_messages_with_commas_quotes_and_lines_and_a_credential_header_Then_replay_gets_the_text_back_and_the_header_is_redacted(t *testing.T) {
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"publish": publishRequest(to.URL)})
	id := w.Collections().List()[0].Manifest.ID
	odd := "a, \"b\"\nsecond line, {{vars.x}}"
	msgs := []CapturedMessage{
		{Seq: 4, Key: "k,1", Type: "order", Body: odd, Headers: map[string]string{"Authorization": "Bearer typed-tok", "X-Api_Key": "typed-key", "X-Trace": "t-1"}},
		{Seq: 9, Body: ""},
	}

	file, err := w.Streams().Save(id, "captures/odd.csv", msgs)
	back, readErr := w.Streams().Messages(id, "captures/odd.csv")

	data, _ := os.ReadFile(file)
	if err != nil || readErr != nil || len(back) != 2 {
		t.Fatalf("save %v read %v: %+v", err, readErr, back)
	}
	if back[0].Seq != 4 || back[0].Key != "k,1" || back[0].Type != "order" || back[0].Body != odd || back[1].Seq != 9 || back[1].Body != "" {
		t.Errorf("the messages did not come back as they went: %+v", back)
	}
	// Before: a header written X-Api_Key was not taken for a credential, so its value was kept in the file.
	if strings.Contains(string(data), "typed-tok") || strings.Contains(string(data), "typed-key") || !strings.Contains(string(data), "(redacted)") || !strings.Contains(string(data), "t-1") {
		t.Errorf("the headers in the file:\n%s", data)
	}
}

func TestStreamsCapture_Given_a_file_outside_the_collection_Then_it_is_refused_before_anything_is_listened_to(t *testing.T) {
	// Before: the path was checked after the listening, so a typo in --into threw away every message that had arrived.
	feedURL := feed(t, `a`, `b`)
	w := streamWorkspace(t, map[string]string{"listen": listenRequest(feedURL, "all", "30s")})
	heard := 0

	c, err := w.Streams().Capture(context.Background(), CaptureOptions{Request: "listen", Max: 1, Into: "../escape.csv", OnMessage: func(CapturedMessage) { heard++ }})

	if !errors.Is(err, ErrStreamPath) || heard != 0 || len(c.Messages) != 0 {
		t.Fatalf("err %v, %d messages heard", err, heard)
	}
}

func TestStreamsCapture_Given_a_server_that_cannot_be_reached_Then_it_is_an_error_that_says_so(t *testing.T) {
	w := streamWorkspace(t, map[string]string{"listen": listenRequest("ws://127.0.0.1:1", "all", "5s")})

	c, err := w.Streams().Capture(context.Background(), CaptureOptions{Request: "listen", Max: 1})

	if err == nil || len(c.Messages) != 0 {
		t.Fatalf("err %v, %d messages", err, len(c.Messages))
	}
}

func TestStreamsCapture_Given_a_request_that_only_sends_Then_it_is_refused_and_nothing_is_sent(t *testing.T) {
	// Before: the request was sent to find out it does not listen, so a capture of a send request published its message.
	to := newSink(t)
	sendOnly := strings.Replace(publishRequest(to.URL), `text: "{{payload}}"`, `text: "hello"`, 1)
	w := streamWorkspace(t, map[string]string{"hello": sendOnly})

	_, err := w.Streams().Capture(context.Background(), CaptureOptions{Request: "hello", Max: 1})

	if !errors.Is(err, ErrStreamNotMessages) || len(to.texts()) != 0 {
		t.Fatalf("err %v, the destination got %q", err, to.texts())
	}
}

func TestStreamsCapture_Given_a_request_that_is_not_there_Then_it_is_an_error(t *testing.T) {
	w := streamWorkspace(t, map[string]string{})

	_, err := w.Streams().Capture(context.Background(), CaptureOptions{Request: "no/such", Max: 1})

	if err == nil {
		t.Fatal("a capture with a request that does not exist did not fail")
	}
}

func TestStreamsForward_Given_a_destination_that_is_not_there_Then_it_is_refused_before_anything_is_listened_to(t *testing.T) {
	// Before: the destination was looked up after the listening, so a mistyped name cost a whole capture.
	feedURL := feed(t, `a`)
	w := streamWorkspace(t, map[string]string{"listen": listenRequest(feedURL, "all", "30s")})
	heard := 0

	_, _, err := w.Streams().Forward(context.Background(), ForwardOptions{Capture: CaptureOptions{Request: "listen", Max: 1, OnMessage: func(CapturedMessage) { heard++ }}, To: "no/such"})

	if err == nil || heard != 0 {
		t.Fatalf("err %v, %d messages heard", err, heard)
	}
}

func TestStreamsForward_Given_into_Then_what_was_forwarded_is_also_kept_in_the_file(t *testing.T) {
	feedURL := feed(t, `{"id":1}`, `{"id":2}`)
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"listen": listenRequest(feedURL, "2", "10s"), "publish": publishRequest(to.URL)})

	c, r, err := w.Streams().Forward(context.Background(), ForwardOptions{Capture: CaptureOptions{Request: "listen", Into: "captures/f.csv"}, To: "publish"})

	if err != nil || r.Sent != 2 {
		t.Fatalf("err %v sent %d", err, r.Sent)
	}
	data, readErr := os.ReadFile(filepath.Join(w.Collections().List()[0].Root, "captures", "f.csv"))
	if readErr != nil || c.File == "" || !strings.Contains(string(data), `""id"":2`) {
		t.Fatalf("file %q: %v\n%s", c.File, readErr, data)
	}
}

func TestStreamsForward_Given_a_json_destination_and_a_message_that_is_not_json_Then_it_is_listed_as_invalid_and_not_sent(t *testing.T) {
	feedURL := feed(t, `{"id":1}`, `plain words`)
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"listen": listenRequest(feedURL, "2", "10s"), "publish": publishJSONRequest(to.URL)})

	_, r, err := w.Streams().Forward(context.Background(), ForwardOptions{Capture: CaptureOptions{Request: "listen"}, To: "publish"})

	to.waitFor(t, 1)
	if err != nil || r.Sent != 1 || len(r.Invalid) != 1 || r.Invalid[0].Seq != 2 || len(to.texts()) != 1 {
		t.Fatalf("err %v sent %d invalid %+v got %q", err, r.Sent, r.Invalid, to.texts())
	}
}
