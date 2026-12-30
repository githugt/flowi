// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"strings"
	"testing"
	"time"

	"github.com/githugt/flowi/app/internal/vm"
)

func TestCapture_Given_a_recording_When_asked_how_far_it_has_come_Then_it_is_the_nearer_of_the_count_and_the_time(t *testing.T) {
	// A recording with no count limit counts against what the list can hold, so a time-limited one is not full at the
	// first message.
	tests := []struct {
		name    string
		limits  vm.CaptureLimits
		bodies  []string
		elapsed time.Duration
		want    int
	}{
		{"count limit", vm.CaptureLimits{Max: 4}, []string{"a", "b"}, 0, 50},
		{"time limit only", vm.CaptureLimits{ForSeconds: 40}, []string{"a", "b", "c"}, 10 * time.Second, 25},
		{"both, the count is nearer", vm.CaptureLimits{Max: 4, ForSeconds: 100}, []string{"a", "b", "c"}, 10 * time.Second, 75},
		{"both, the time is nearer", vm.CaptureLimits{Max: 100, ForSeconds: 20}, []string{"a"}, 10 * time.Second, 50},
		{"no limit at all", vm.CaptureLimits{}, []string{"a", "b", "c"}, 10 * time.Second, 0},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			f := newCaptureFixture(t)
			if err := f.c.Start(tt.limits); err != nil {
				t.Fatal(err)
			}
			f.push(t, tt.bodies...)
			*f.clock = f.clock.Add(tt.elapsed)

			got := f.c.Percent()

			if got != tt.want {
				t.Errorf("percent %d, want %d", got, tt.want)
			}
		})
	}
}

func TestCapture_Given_the_phases_When_asked_for_percent_and_stopped_text_Then_idle_is_nothing_recorded_is_all_and_each_stop_has_words(t *testing.T) {
	f := newCaptureFixture(t)
	idle := f.c.Percent()
	if err := f.c.Start(vm.CaptureLimits{Max: 2}); err != nil {
		t.Fatal(err)
	}
	f.push(t, "a", "b")
	byCount := f.c.StoppedText()

	if idle != 0 || f.c.Percent() != 100 || byCount != "stopped at the count" {
		t.Errorf("idle %d, recorded %d, text %q", idle, f.c.Percent(), byCount)
	}
	if got := f.c.Limits(); got.Max != 2 {
		t.Errorf("limits %+v", got)
	}
}

func TestCapture_Given_each_way_a_recording_can_stop_Then_the_text_says_which(t *testing.T) {
	stoppedBy := func(t *testing.T, limits vm.CaptureLimits, stop func(f *captureFixture)) string {
		t.Helper()
		f := newCaptureFixture(t)
		if err := f.c.Start(limits); err != nil {
			t.Fatal(err)
		}
		f.push(t, "a")
		stop(f)
		return f.c.StoppedText()
	}

	byTime := stoppedBy(t, vm.CaptureLimits{ForSeconds: 5}, func(f *captureFixture) {
		*f.clock = f.clock.Add(6 * time.Second)
		f.sched.fire()
	})
	byYou := stoppedBy(t, vm.CaptureLimits{}, func(f *captureFixture) { f.c.Stop() })
	byEnd := stoppedBy(t, vm.CaptureLimits{}, func(f *captureFixture) {
		f.sess.End("receiving: the server went away")
		f.p.until(t, func() bool { return f.live.State() == vm.LiveEnded })
	})

	for name, got := range map[string]string{"time": byTime, "you": byYou, "end": byEnd} {
		want := map[string]string{"time": "time limit", "you": "stopped by you", "end": "connection ended"}[name]
		if !strings.Contains(got, want) {
			t.Errorf("%s: %q does not say %q", name, got, want)
		}
	}
}
