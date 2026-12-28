// SPDX-License-Identifier: AGPL-3.0-or-later

package uidev

import (
	"context"
	"math"
	"time"

	flowi "github.com/githugt/flowi/lib"
)

// LoadFlow plays a canned load test: a second of the test every Pace, with the p95 rising as users arrive, and the
// checkout's "pay" step the slow one. It reads the options like the real one (users, ramp, hold, limits).
func (b *Backend) LoadFlow(ctx context.Context, _ flowi.FlowTarget, o flowi.LoadOptions) (flowi.LoadResult, error) {
	total := int((o.Ramp + o.Hold).Seconds())
	pause := cmpDuration(b.Pace, 200*time.Millisecond)
	var series []flowi.LoadPoint
	turns, failed := 0, 0
	cancelled := false
	for sec := 1; sec <= total; sec++ {
		select {
		case <-ctx.Done():
			cancelled = true
		case <-time.After(pause):
		}
		if cancelled {
			break
		}
		vus := o.VUs
		if o.Ramp > 0 && float64(sec) < o.Ramp.Seconds() {
			vus = max(1, int(float64(o.VUs)*float64(sec)/o.Ramp.Seconds()))
		}
		per := float64(vus) * 4
		turns += int(per)
		bad := 0
		if vus > o.VUs*3/4 && sec%7 == 0 {
			bad = 1
		}
		failed += bad
		series = append(series, flowi.LoadPoint{Second: float64(sec), VUs: vus, Turns: turns, PerSecond: per, P95: 180 + 14*float64(vus) + 25*math.Sin(float64(sec)/3), ErrorRate: float64(bad) / per, TotalError: failed})
		if o.Observe != nil {
			o.Observe(series[len(series)-1])
		}
	}
	steps := []flowi.LoadStep{
		{ID: "create", Name: "Create order", Stats: flowi.LoadStats{Count: turns, Errors: failed, P50: 60, P90: 110, P95: 140, P99: 230, Max: 410, Mean: 75}},
		{ID: "pay", Name: "Charge", Stats: flowi.LoadStats{Count: turns, Errors: failed, P50: 150, P90: 380, P95: 520, P99: 900, Max: 1400, Mean: 210}},
	}
	res := flowi.LoadResult{Env: o.Env, Flow: "checkout", VUs: o.VUs, Duration: float64(len(series)), Series: series, Steps: steps, Cancelled: cancelled,
		Turns: flowi.LoadStats{Count: turns, Errors: failed, P50: 220, P90: 500, P95: 680, P99: 1100, Max: 1500, Mean: 290}, Thresholds: []flowi.LoadVerdict{}}
	res.Passed = !cancelled
	for _, th := range o.Thresholds {
		saw, unit := res.Turns.Metric(th.Metric)
		if th.Step != "" {
			for _, s := range steps {
				if s.ID == th.Step {
					saw, unit = s.Stats.Metric(th.Metric)
				}
			}
		}
		ok := saw < th.Max
		res.Passed = res.Passed && ok
		res.Thresholds = append(res.Thresholds, flowi.LoadVerdict{Text: th.Text, Passed: ok, Saw: saw, Unit: unit})
	}
	return res, nil
}

func cmpDuration(a, b time.Duration) time.Duration {
	if a > 0 {
		return a
	}
	return b
}
