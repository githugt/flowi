// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"fmt"
	"strings"
)

const (
	// mcpDiffContext is how many unchanged lines are shown around a change.
	mcpDiffContext = 2
	// mcpDiffCells is the most line pairs the exact comparison works on; past it a changed stretch is shown whole.
	mcpDiffCells = 1_000_000
)

type docsDiffOp struct {
	kind byte // ' ', '-' or '+'
	line string
	at   int // the line in the new text (from 1) this op sits at
}

// lineDiff is a unified diff of two texts: the changed lines with two lines of context, and a header with the line of the new
// text that each stretch starts at. added and removed count the lines.
func lineDiff(oldText, newText string) (diff string, added, removed int) {
	a, b := docsSplitLines(oldText), docsSplitLines(newText)
	ops := docsDiffOps(a, b)
	for _, o := range ops {
		switch o.kind {
		case '+':
			added++
		case '-':
			removed++
		}
	}
	if added+removed == 0 {
		return "", 0, 0
	}
	keep := make([]bool, len(ops))
	for i, o := range ops {
		if o.kind == ' ' {
			continue
		}
		for j := max(0, i-mcpDiffContext); j <= min(len(ops)-1, i+mcpDiffContext); j++ {
			keep[j] = true
		}
	}
	var out strings.Builder
	for i, o := range ops {
		if !keep[i] {
			continue
		}
		if i == 0 || !keep[i-1] {
			fmt.Fprintf(&out, "@@ line %d @@\n", o.at)
		}
		out.WriteString(string(o.kind) + o.line + "\n")
	}
	return out.String(), added, removed
}

func docsSplitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// docsDiffOps is the edit script from a to b: the common start and end are matched at once, and the stretch between them by the
// longest common subsequence.
func docsDiffOps(a, b []string) []docsDiffOp {
	start := 0
	for start < len(a) && start < len(b) && a[start] == b[start] {
		start++
	}
	endA, endB := len(a), len(b)
	for endA > start && endB > start && a[endA-1] == b[endB-1] {
		endA--
		endB--
	}
	var ops []docsDiffOp
	for i := range start {
		ops = append(ops, docsDiffOp{' ', a[i], i + 1})
	}
	ops = append(ops, docsMiddleOps(a[start:endA], b[start:endB], start)...)
	for i := endA; i < len(a); i++ {
		ops = append(ops, docsDiffOp{' ', a[i], endB + (i - endA) + 1})
	}
	return ops
}

func docsMiddleOps(a, b []string, offset int) []docsDiffOp {
	var ops []docsDiffOp
	if len(a)*len(b) > mcpDiffCells {
		for _, l := range a {
			ops = append(ops, docsDiffOp{'-', l, offset + 1})
		}
		for i, l := range b {
			ops = append(ops, docsDiffOp{'+', l, offset + i + 1})
		}
		return ops
	}
	// lcs[i][j] is the length of the longest common subsequence of a[i:] and b[j:].
	lcs := make([][]int, len(a)+1)
	for i := range lcs {
		lcs[i] = make([]int, len(b)+1)
	}
	for i := len(a) - 1; i >= 0; i-- {
		for j := len(b) - 1; j >= 0; j-- {
			if a[i] == b[j] {
				lcs[i][j] = lcs[i+1][j+1] + 1
			} else {
				lcs[i][j] = max(lcs[i+1][j], lcs[i][j+1])
			}
		}
	}
	i, j := 0, 0
	for i < len(a) || j < len(b) {
		switch {
		case i < len(a) && j < len(b) && a[i] == b[j]:
			ops = append(ops, docsDiffOp{' ', a[i], offset + j + 1})
			i++
			j++
		case i < len(a) && (j == len(b) || lcs[i+1][j] >= lcs[i][j+1]): // removals before additions, as diff shows them
			ops = append(ops, docsDiffOp{'-', a[i], offset + j + 1})
			i++
		default:
			ops = append(ops, docsDiffOp{'+', b[j], offset + j + 1})
			j++
		}
	}
	return ops
}
