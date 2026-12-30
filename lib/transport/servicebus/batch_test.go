// SPDX-License-Identifier: Apache-2.0

package servicebus

import "testing"

// Before: every receive asked for ten messages, and those it did not need stayed locked.
func TestBatchSize_Given_a_count_When_messages_are_kept_Then_only_those_lacking_are_asked_for(t *testing.T) {
	tests := []struct {
		name        string
		count, kept int
		want        int
	}{
		{"one wanted", 1, 0, 1},
		{"some in hand", 5, 3, 2},
		{"more than a batch", 25, 0, receiveBatch},
		{"every message there is", -1, 40, receiveBatch},
		{"never none", 2, 2, 1},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := batchSize(tt.count, tt.kept); got != tt.want {
				t.Fatalf("batchSize(%d, %d) = %d, want %d", tt.count, tt.kept, got, tt.want)
			}
		})
	}
}
