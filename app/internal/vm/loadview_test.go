// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"testing"

	flowi "github.com/githugt/flowi/lib"
)

// Before: a load test had no data rows and no way to set a step beside the test before it.
func TestParseLoadData(t *testing.T) {
	rows, err := ParseLoadData("user, plan\nada,pro\n\ngrace,\"free, trial\"\n")
	if err != nil || len(rows) != 2 || rows[0]["user"] != "ada" || rows[0]["plan"] != "pro" || rows[1]["plan"] != "free, trial" {
		t.Fatalf("%v %v", rows, err)
	}
	if rows, err := ParseLoadData("  \n"); rows != nil || err != nil {
		t.Errorf("empty text is no rows: %v %v", rows, err)
	}
	for _, bad := range []string{"user\n", "user,\nada,x", "a,b\n\"unterminated"} {
		if _, err := ParseLoadData(bad); err == nil {
			t.Errorf("%q was accepted", bad)
		}
	}
}

func TestLoadSteps_Given_a_baseline_Then_the_p95_change_is_in_percent(t *testing.T) {
	step := func(id string, p95 float64) flowi.LoadStep {
		return flowi.LoadStep{ID: id, Name: id, Stats: flowi.LoadStats{Count: 10, P95: p95}}
	}
	prev := flowi.LoadResult{Steps: []flowi.LoadStep{step("a", 100), step("b", 200)}}
	now := flowi.LoadResult{Steps: []flowi.LoadStep{step("a", 150), step("b", 100), step("c", 40)}}

	got := LoadSteps(now, &prev)

	if !got[0].HasBaseline || got[0].ChangePct != 50 || got[1].ChangePct != -50 || got[2].HasBaseline || got[2].ChangePct != 0 {
		t.Fatalf("%+v", got)
	}
	if LoadSteps(now, nil)[0].HasBaseline {
		t.Error("no earlier test, no baseline")
	}
}

func TestThin_Given_a_long_series_Then_it_keeps_the_ends_and_the_count(t *testing.T) {
	var s []flowi.LoadPoint
	for i := 0; i < 1000; i++ {
		s = append(s, flowi.LoadPoint{Second: float64(i)})
	}
	got := Thin(s, 100)
	if len(got) != 100 || got[0].Second != 0 || got[99].Second != 999 {
		t.Fatalf("%d %v %v", len(got), got[0], got[99])
	}
	if len(Thin(s[:10], 100)) != 10 {
		t.Error("a short series is kept whole")
	}
}
