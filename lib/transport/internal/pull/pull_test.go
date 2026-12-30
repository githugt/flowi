// SPDX-License-Identifier: Apache-2.0

package pull_test

import (
	"context"
	"errors"
	"fmt"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/transport"
	"github.com/githugt/flowi/lib/transport/internal/pull"
)

func msg(id string) transport.Message {
	return transport.Message{Body: []byte(id), Headers: []transport.Header{{Name: "message_id", Value: id}}}
}

func idOf(m transport.Message) string { return string(m.Body) }

// feed gives the messages in one round, then nothing until the run ends.
func feed(ids ...string) pull.Fetch[string] {
	given := false
	return func(ctx context.Context, book *pull.Book[string]) ([]transport.Message, error) {
		if given {
			<-ctx.Done()
			return nil, ctx.Err()
		}
		given = true
		var round []transport.Message
		for _, id := range ids {
			book.Hold(id, "h-"+id)
			round = append(round, msg(id))
		}
		return round, nil
	}
}

type settled struct{ kept, others []string }

func recorder(out *settled) func(context.Context, []string, []string) error {
	return func(_ context.Context, kept, others []string) error {
		out.kept, out.others = kept, others
		return nil
	}
}

func TestCollect_should_settle_the_kept_handles_apart_from_the_rest(t *testing.T) {
	var got settled
	rc := transport.Receive{Count: 1, Timeout: 5 * time.Second, Match: func(m transport.Message) (bool, error) { return idOf(m) == "b", nil }}

	kept, err := pull.Collect(t.Context(), rc, idOf, feed("a", "b", "c"), recorder(&got))

	if err != nil || len(kept) != 1 || idOf(kept[0]) != "b" {
		t.Fatalf("err %v, kept %+v", err, kept)
	}
	slices.Sort(got.others)
	if !slices.Equal(got.kept, []string{"h-b"}) || !slices.Equal(got.others, []string{"h-a", "h-c"}) {
		t.Fatalf("settled %+v, want kept [h-b] and others [h-a h-c]", got)
	}
}

func TestCollect_should_settle_what_was_kept_when_the_receive_times_out(t *testing.T) {
	var got settled
	rc := transport.Receive{Count: 2, Timeout: 100 * time.Millisecond}

	kept, err := pull.Collect(t.Context(), rc, idOf, feed("a"), recorder(&got))

	if !errors.Is(err, transport.ErrTimeout) || len(kept) != 1 || !slices.Equal(got.kept, []string{"h-a"}) {
		t.Fatalf("err %v, kept %d, settled %+v", err, len(kept), got)
	}
}

func TestCollect_should_report_a_failed_fetch(t *testing.T) {
	var got settled
	fetch := func(context.Context, *pull.Book[string]) ([]transport.Message, error) {
		return nil, errors.New("pull failed")
	}

	_, err := pull.Collect(t.Context(), transport.Receive{Timeout: 5 * time.Second}, idOf, fetch, recorder(&got))

	if err == nil || !strings.Contains(err.Error(), "pull failed") {
		t.Fatalf("err %v, want the fetch's error", err)
	}
}

// Before: a goroutine fetched ahead, so a satisfied receive had often asked for another round and abandoned it.
func TestCollect_Given_a_receive_When_it_has_what_it_asked_for_Then_nothing_more_is_fetched(t *testing.T) {
	tests := []struct {
		name string
		rc   transport.Receive
	}{
		{"its count", transport.Receive{Count: 2}},
		{"a message that fails its hook", transport.Receive{Count: 5, OnKept: func(transport.Message) error { return errors.New("no") }}},
		{"its size limit", transport.Receive{Count: 5, MaxBytes: 1}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			fetched := 0
			fetch := func(_ context.Context, book *pull.Book[string]) ([]transport.Message, error) {
				fetched++
				book.Hold("a", "h-a")
				book.Hold("b", "h-b")
				return []transport.Message{msg("a"), msg("b")}, nil
			}
			var got settled
			tt.rc.Timeout = 5 * time.Second

			_, _ = pull.Collect(t.Context(), tt.rc, idOf, fetch, recorder(&got))

			if fetched != 1 {
				t.Fatalf("fetched %d times, want once", fetched)
			}
		})
	}
}

func TestCollect_should_report_a_failed_settle_when_nothing_else_failed(t *testing.T) {
	rc := transport.Receive{Count: 1, Timeout: 5 * time.Second}
	settle := func(context.Context, []string, []string) error { return errors.New("ack failed") }

	kept, err := pull.Collect(t.Context(), rc, idOf, feed("a"), settle)

	if err == nil || !strings.Contains(err.Error(), "ack failed") || len(kept) != 1 {
		t.Fatalf("err %v, kept %d, want the settle error with the message still returned", err, len(kept))
	}
}

func TestCollect_should_still_settle_when_the_context_has_ended(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	var live *bool
	settle := func(c context.Context, _, _ []string) error { ok := c.Err() == nil; live = &ok; return nil }

	_, _ = pull.Collect(ctx, transport.Receive{Timeout: time.Second}, idOf, feed("a"), settle)

	if live == nil || !*live {
		t.Fatalf("settle must run with a live context of its own (ran: %v)", live != nil)
	}
}

// Before: n/a. A fetch that asks for a number of messages needs to know how many are still lacking.
func TestCollect_Given_messages_are_kept_When_the_next_round_is_fetched_Then_the_book_says_how_many(t *testing.T) {
	var seen []int
	fetch := func(_ context.Context, book *pull.Book[string]) ([]transport.Message, error) {
		seen = append(seen, book.Kept())
		id := fmt.Sprint(len(seen))
		book.Hold(id, "h-"+id)
		return []transport.Message{msg(id)}, nil
	}
	var got settled

	_, err := pull.Collect(t.Context(), transport.Receive{Count: 3, Timeout: 5 * time.Second}, idOf, fetch, recorder(&got))

	if err != nil || !slices.Equal(seen, []int{0, 1, 2}) {
		t.Fatalf("err %v, kept at each fetch %v", err, seen)
	}
}
