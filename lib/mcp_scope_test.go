// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/lib/mcp"
)

func TestMCPScope_Given_more_calls_than_the_allowance_Then_rate_limited_until_the_minute_passes(t *testing.T) {
	clock := time.Date(2026, 1, 1, 12, 0, 0, 0, time.UTC)
	s := &mcpScope{now: func() time.Time { return clock }}
	for range mcpCallsPerMinute {
		if f := s.allowCall(); f != nil {
			t.Fatalf("a call inside the allowance was refused: %v", f)
		}
	}

	// Before: a loop that went wrong could send as fast as the API answered.
	f := s.allowCall()
	clock = clock.Add(61 * time.Second)
	again := s.allowCall()

	if f == nil || f.Code != mcp.CodeRateLimited || !strings.Contains(f.Message, "try again in") {
		t.Errorf("over the allowance: %+v", f)
	}
	if again != nil {
		t.Errorf("after the minute: %+v", again)
	}
}

func TestMCPScope_Given_a_read_only_server_Then_a_change_is_refused_with_how_the_person_allows_it(t *testing.T) {
	s := &mcpScope{}

	f := s.needWrites("applying a spec")

	if f == nil || f.Code != mcp.CodeReadOnly || !strings.Contains(f.Message, "--allow-writes") {
		t.Errorf("%+v", f)
	}
	if (&mcpScope{writes: true}).needWrites("x") != nil {
		t.Error("a server that may write was refused")
	}
}

func TestMCPTools_Given_an_unknown_toolset_Then_the_error_lists_the_valid_ones(t *testing.T) {
	_, err := newMCPTools(nil, MCPOptions{Toolsets: []string{"explor"}})

	if err == nil || !strings.Contains(err.Error(), "explore") || !strings.Contains(err.Error(), "docs") {
		t.Errorf("%v", err)
	}
}
