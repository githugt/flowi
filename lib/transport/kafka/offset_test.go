// SPDX-License-Identifier: Apache-2.0

package kafka_test

import (
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/twmb/franz-go/pkg/kgo"

	"github.com/githugt/flowi/lib/transport"
	"github.com/githugt/flowi/lib/transport/kafka"
)

// readFrom reads what is on "orders" from the offset binding, for as long as a short listen takes.
func readFrom(t *testing.T, server, offset string, extra map[string]string) []string {
	t.Helper()
	binding := map[string]string{"offset": offset}
	for k, v := range extra {
		binding[k] = v
	}
	res, err := kafka.New().Run(t.Context(), transport.Operation{
		Server: server, Channel: "orders", Binding: binding,
		Receive: &transport.Receive{Count: -1, Timeout: 700 * time.Millisecond},
	})
	if err != nil {
		t.Fatal(err)
	}
	return bodies(res.Received)
}

// dated puts records on "orders" stamped with the times given.
func dated(t *testing.T, server string, at map[string]time.Time, order ...string) {
	t.Helper()
	cl := client(t, server)
	for _, v := range order {
		if err := cl.ProduceSync(t.Context(), &kgo.Record{Topic: "orders", Value: []byte(v), Timestamp: at[v]}).FirstErr(); err != nil {
			t.Fatal(err)
		}
	}
}

func TestRun_Given_an_offset_number_Then_reading_starts_there(t *testing.T) {
	// Before: a topic could only be read from its start or its end.
	server := cluster(t)
	produce(t, server, "orders", "m0", "m1", "m2")

	for _, tc := range []struct {
		offset string
		want   []string
	}{{"1", []string{"m1", "m2"}}, {"99", nil}, {"0", []string{"m0", "m1", "m2"}}} {
		if got := readFrom(t, server, tc.offset, nil); !slices.Equal(got, tc.want) {
			t.Errorf("offset %s read %v, want %v", tc.offset, got, tc.want)
		}
	}
}

func TestRun_Given_a_time_or_how_long_ago_Then_reading_starts_there(t *testing.T) {
	// Before: "what arrived in the last hour" could not be asked.
	server := cluster(t)
	now := time.Now()
	dated(t, server, map[string]time.Time{"old": now.Add(-48 * time.Hour), "recent": now.Add(-10 * time.Minute)}, "old", "recent")

	for _, tc := range []struct {
		offset string
		want   []string
	}{
		{"-1h", []string{"recent"}},
		{now.Add(-72 * time.Hour).UTC().Format(time.RFC3339), []string{"old", "recent"}},
		{"-1m", nil},
	} {
		if got := readFrom(t, server, tc.offset, nil); !slices.Equal(got, tc.want) {
			t.Errorf("offset %s read %v, want %v", tc.offset, got, tc.want)
		}
	}
}

func TestRun_Given_a_group_with_nothing_committed_Then_it_starts_where_the_offset_says(t *testing.T) {
	server := cluster(t)
	now := time.Now()
	dated(t, server, map[string]time.Time{"old": now.Add(-48 * time.Hour), "recent": now.Add(-10 * time.Minute)}, "old", "recent")

	res, err := kafka.New().Run(t.Context(), transport.Operation{
		Server: server, Channel: "orders", Binding: map[string]string{"group": "fresh", "offset": "-1h"},
		Receive: &transport.Receive{Timeout: 20 * time.Second},
	})

	if err != nil || !slices.Equal(bodies(res.Received), []string{"recent"}) {
		t.Fatalf("err %v read %v", err, bodies(res.Received))
	}
}

func TestRun_Given_an_offset_that_means_nothing_Then_it_says_what_is_accepted(t *testing.T) {
	for _, bad := range []string{"yesterday", "-5", "-1.5x"} {
		_, err := kafka.New().Run(t.Context(), transport.Operation{
			Server: "kafka://127.0.0.1:1", Channel: "orders", Binding: map[string]string{"offset": bad},
			Receive: &transport.Receive{},
		})

		if err == nil || !strings.Contains(err.Error(), "how long ago") {
			t.Errorf("%q: err %v", bad, err)
		}
	}
}
