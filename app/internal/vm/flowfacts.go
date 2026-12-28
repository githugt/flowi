// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import "fmt"

// stepWord spells out the numbers a flow's header names; a bigger flow is counted in digits.
func stepWord(n int) string {
	words := [...]string{"No", "One", "Two", "Three", "Four", "Five", "Six", "Seven", "Eight", "Nine", "Ten", "Eleven", "Twelve"}
	if n < len(words) {
		return words[n]
	}
	return fmt.Sprintf("%d", n)
}

// FlowFacts is the line under a flow's name: how many steps it has and, from its past runs, how long it usually takes:
// "Five steps, usually 1.9 s". The time is left out when no run has been timed. median is TookText of the median run.
func FlowFacts(steps int, median string) string {
	if steps < 0 {
		steps = 0
	}
	count := stepWord(steps)
	noun := "steps"
	if steps == 1 {
		noun = "step"
	}
	if median == "" {
		return count + " " + noun
	}
	return fmt.Sprintf("%s %s, usually %s", count, noun, median)
}
