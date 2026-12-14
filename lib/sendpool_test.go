// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"testing"

	"github.com/githugt/flowi/lib/internal/httpx"
	"github.com/githugt/flowi/lib/settings"
)

func TestWorkspace_Given_a_pool_with_a_transport_When_a_setting_changes_Then_the_pool_is_emptied_and_stays_usable(t *testing.T) {
	// Before: every send built a transport of its own, so there was nothing to drop; a pooled one must not outlive
	// the settings it was built under.
	w := demoWorkspace(t)
	deps := w.engineDeps()
	c, err := httpx.NewClient(httpx.Options{Pool: deps.SendPool})
	if err != nil {
		t.Fatal(err)
	}
	c.Close()
	if deps.SendPool == nil || deps.SendPool.Size() != 1 {
		t.Fatalf("the pool %v holds no transport", deps.SendPool)
	}

	if err := w.Settings().Set(settings.LayerUser, "http.version", "1.1"); err != nil {
		t.Fatal(err)
	}

	if got := w.engineDeps().SendPool; got != deps.SendPool || got.Size() != 0 {
		t.Fatalf("pool after a settings change: same %v, size %d", got == deps.SendPool, got.Size())
	}
	if _, err := httpx.NewClient(httpx.Options{Pool: deps.SendPool}); err != nil {
		t.Fatalf("the pool is closed after a reset: %v", err)
	}
}
