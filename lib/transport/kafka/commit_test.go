// SPDX-License-Identifier: Apache-2.0

package kafka

import (
	"fmt"
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/transport"
)

func TestCommittable_Given_an_unconfirmed_message_Then_only_its_partition_stops_there(t *testing.T) {
	kept := []transport.Message{
		{Partition: 0, Offset: 1}, {Partition: 1, Offset: 7}, {Partition: 0, Offset: 2}, {Partition: 1, Offset: 8}, {Partition: 0, Offset: 3},
	}

	var got []string
	for _, m := range committable(kept, []bool{true, true, false, true, true}) {
		got = append(got, fmt.Sprintf("%d/%d", m.Partition, m.Offset))
	}

	if !slices.Equal(got, []string{"0/1", "1/7", "1/8"}) {
		t.Fatalf("commits %v", got)
	}
}
