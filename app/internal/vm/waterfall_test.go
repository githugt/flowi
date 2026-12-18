// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"testing"
	"time"

	"github.com/githugt/flowi/lib/engine"

	"github.com/githugt/flowi/app/internal/vm"
)

func names(ps []vm.Phase) (out []string) {
	for _, p := range ps {
		out = append(out, p.Name)
	}
	return out
}

func equal(a, b []string) bool {
	if len(a) != len(b) {
		return false
	}
	for i := range a {
		if a[i] != b[i] {
			return false
		}
	}
	return true
}

func TestWaterfall_should_name_the_phases_of_each_kind_of_request(t *testing.T) {
	ms := time.Millisecond
	tests := []struct {
		name string
		kind string
		in   engine.Timings
		want []string
	}{
		{name: "HTTP keeps its five phases", kind: "", in: engine.Timings{DNS: ms, Connect: 2 * ms, TLS: 3 * ms, TTFB: 20 * ms, Total: 25 * ms}, want: []string{"DNS", "Connect", "TLS", "Waiting", "Download"}},
		{name: "a data query reads connect, query and fetch", kind: engine.KindDataset, in: engine.Timings{Connect: 4 * ms, TTFB: 14 * ms, Total: 20 * ms}, want: []string{"Connect", "Query", "Fetch"}},
		// Before: a gRPC call showed its connect and TLS and nothing after, so the bar was far shorter than the call.
		{name: "a gRPC call shows what the connection did not take as the call", kind: engine.KindGRPC, in: engine.Timings{Connect: 4 * ms, TLS: 6 * ms, Total: 100 * ms}, want: []string{"Connect", "TLS", "Call"}},
		{name: "a messaging call has connect and the call", kind: engine.KindAsync, in: engine.Timings{Connect: 4 * ms, Total: 50 * ms}, want: []string{"Connect", "Call"}},
		{name: "a data query with no split is left without phases", kind: engine.KindDataset, in: engine.Timings{Total: 20 * ms}, want: nil},
		{name: "HTTP with no response has no call phase", kind: "", in: engine.Timings{Connect: ms, Total: 5 * ms}, want: []string{"Connect"}},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got := names(vm.Waterfall(tt.in, tt.kind))

			if !equal(got, tt.want) {
				t.Fatalf("got %v, want %v", got, tt.want)
			}
		})
	}
}
