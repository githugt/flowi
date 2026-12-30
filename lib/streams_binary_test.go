// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"encoding/base64"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/coder/websocket"
	"github.com/githugt/flowi/lib/vault"
)

// binaryFeed is a WebSocket server that sends each payload as a binary frame.
func binaryFeed(t *testing.T, payloads ...[]byte) string {
	t.Helper()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := websocket.Accept(w, r, nil)
		if err != nil {
			return
		}
		defer func() { _ = c.CloseNow() }()
		for _, p := range payloads {
			if c.Write(r.Context(), websocket.MessageBinary, p) != nil {
				return
			}
		}
		for {
			if _, _, err := c.Read(r.Context()); err != nil {
				return
			}
		}
	}))
	t.Cleanup(srv.Close)
	return "ws" + strings.TrimPrefix(srv.URL, "http")
}

// Before: a binary message was captured with an empty body, so the file lost it and forwarding sent nothing.
func TestStreamsCapture_Given_binary_messages_Then_their_bytes_are_kept_saved_and_sent_on_unchanged(t *testing.T) {
	payload := []byte{0x00, 0xff, 0x7b, 0x7b, 0x22, 0xfe, 0x0a}
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"listen": listenRequest(binaryFeed(t, payload), "1", "10s"), "publish": publishRequest(to.URL)})

	c, err := w.Streams().Capture(context.Background(), CaptureOptions{Request: "listen", Into: "data/bin.csv"})
	if err != nil {
		t.Fatal(err)
	}
	r, err := w.Streams().Replay(context.Background(), ReplayOptions{From: "data/bin.csv", To: "publish"})
	if err != nil {
		t.Fatal(err)
	}

	to.waitFor(t, 1)
	if len(c.Messages) != 1 || !c.Messages[0].Binary || c.Messages[0].Body != base64.StdEncoding.EncodeToString(payload) {
		t.Fatalf("captured %+v", c.Messages)
	}
	if r.Sent != 1 || !slices.Equal(to.texts(), []string{string(payload)}) {
		t.Fatalf("sent %d, the destination got %q, failed %v invalid %v", r.Sent, to.texts(), r.Failed, r.Invalid)
	}
}

// Before: n/a, a file written before messages could be binary has no encoding column and reads as text.
func TestStreamsMessages_Given_a_capture_file_without_an_encoding_column_Then_it_still_reads(t *testing.T) {
	w := streamWorkspace(t, nil)
	c := w.Collections().List()[0]
	file, err := w.Streams().Save(c.Manifest.ID, "data/old.csv", []CapturedMessage{{Seq: 1, Body: "x"}})
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte("seq,at,type,key,partition,offset,headers,body\n1,,text,,0,0,{},aGk=\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	msgs, err := w.Streams().Messages(c.Manifest.ID, "data/old.csv")

	if err != nil || len(msgs) != 1 || msgs[0].Binary || msgs[0].Body != "aGk=" || !IsCaptureFile(file) {
		t.Fatalf("%+v %v capture=%v", msgs, err, IsCaptureFile(file))
	}
}

// Before: n/a. A binary body that was edited into something that is not base64 is not sent as if it were.
func TestStreamsPublish_Given_a_binary_message_that_is_not_base64_or_holds_the_mask_Then_it_is_not_sent(t *testing.T) {
	to := newSink(t)
	w := streamWorkspace(t, map[string]string{"publish": publishRequest(to.URL)})
	masked := base64.StdEncoding.EncodeToString([]byte("a " + vault.Mask + " b"))

	r, err := w.Streams().Publish(context.Background(), PublishOptions{Collection: w.Collections().List()[0].Manifest.ID, To: "publish",
		Messages: []CapturedMessage{{Seq: 1, Binary: true, Body: "not base64!"}, {Seq: 2, Binary: true, Body: masked}}})

	if err != nil || r.Sent != 0 || len(r.Invalid) != 1 || !slices.Equal(r.Skipped, []int{2}) {
		t.Fatalf("%+v %v", r, err)
	}
}

func TestStreamsSave_Given_a_binary_message_that_is_JSON_with_a_credential_Then_the_file_holds_neither_it_nor_a_rounded_number(t *testing.T) {
	// Before: only text bodies were redacted, so the same JSON sent as a binary frame was written with its password
	// (in base64); and a redacted body had its large numbers rounded.
	w := streamWorkspace(t, map[string]string{"listen": listenRequest("ws://127.0.0.1:9", "1", "1s")})
	c := w.Collections().List()[0].Manifest.ID
	payload := `{"id":9007199254740993,"password":"not-a-real-password"}`
	msg := CapturedMessage{Seq: 1, Binary: true, Body: base64.StdEncoding.EncodeToString([]byte(payload))}
	text := CapturedMessage{Seq: 2, Body: payload}

	_, err := w.Streams().Save(c, "captures/a.csv", []CapturedMessage{msg, text})

	if err != nil {
		t.Fatal(err)
	}
	got, err := w.Streams().Messages(c, "captures/a.csv")
	if err != nil || len(got) != 2 {
		t.Fatalf("messages %+v err %v", got, err)
	}
	raw, _ := base64.StdEncoding.DecodeString(got[0].Body)
	for _, body := range []string{string(raw), got[1].Body} {
		if strings.Contains(body, "not-a-real-password") || !strings.Contains(body, "9007199254740993") {
			t.Errorf("saved %s", body)
		}
	}
}

func TestStreams_Given_a_capture_folder_that_is_a_link_out_of_the_collection_Then_nothing_is_read_or_written_there(t *testing.T) {
	// Before: the path was only checked as text, so a cloned collection with such a link had captures written into,
	// and replayed from, a folder of the person's own.
	w := streamWorkspace(t, map[string]string{"listen": listenRequest("ws://127.0.0.1:9", "1", "1s")})
	c := w.Collections().List()[0]
	outside := t.TempDir()
	mine := filepath.Join(outside, "mine.csv")
	if err := os.WriteFile(mine, []byte("seq,body\n1,private\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.Symlink(outside, filepath.Join(c.Root, "captures")); err != nil {
		t.Skip("symlinks are not available here:", err)
	}

	_, saveErr := w.Streams().Save(c.Manifest.ID, "captures/mine.csv", []CapturedMessage{{Seq: 1, Body: "theirs"}})
	_, readErr := w.Streams().Messages(c.Manifest.ID, "captures/mine.csv")

	if !errors.Is(saveErr, ErrStreamPath) || !errors.Is(readErr, ErrStreamPath) {
		t.Errorf("save %v, read %v", saveErr, readErr)
	}
	if data, _ := os.ReadFile(mine); string(data) != "seq,body\n1,private\n" {
		t.Errorf("the file outside now holds %q", data)
	}
}
