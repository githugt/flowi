// SPDX-License-Identifier: Apache-2.0

package redis_test

import (
	"testing"
	"time"

	goredis "github.com/redis/go-redis/v9"

	"github.com/githugt/flowi/lib/transport"
	"github.com/githugt/flowi/lib/transport/redis"
)

func TestRun_Given_a_group_receive_to_confirm_When_one_is_not_confirmed_Then_it_stays_pending(t *testing.T) {
	// Before: an entry was acknowledged as it was kept, so one that could not be sent on looked handled.
	m := startRedis(t)
	left := addEntry(t, m, "orders", "one")
	addEntry(t, m, "orders", "two")
	rc := recv(2, 5*time.Second)
	rc.Confirm = func([]transport.Message) []bool { return []bool{false, true} }

	res, err := redis.New().Run(t.Context(), transport.Operation{
		Server: server(m), Channel: "orders", Receive: rc,
		Binding: map[string]string{"mode": "stream", "group": "g", "consumer": "c1", "start": "0"}})

	if err != nil || len(res.Received) != 2 {
		t.Fatalf("err %v, received %d", err, len(res.Received))
	}
	pending, err := client(t, m).XPendingExt(t.Context(), &goredis.XPendingExtArgs{Stream: "orders", Group: "g", Start: "-", End: "+", Count: 10}).Result()
	if err != nil || len(pending) != 1 || pending[0].ID != left {
		t.Fatalf("err %v, pending %+v, want only %s", err, pending, left)
	}
}
