// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"fmt"
	"strings"
)

// Limits of the diff: a file of a request or a flow is small, so the common start and end are cut off first and the middle
// is compared line by line; a middle too large to compare that way is shown as one replaced block.
const (
	diffContext   = 3
	diffMaxMiddle = 3000
)

// unifiedDiff is the change from old to new as a unified diff with three lines of context, headed by the names of the two
// files. It is empty when the texts are the same.
func unifiedDiff(oldName, newName, oldText, newText string) string {
	if oldText == newText && oldName == newName {
		return ""
	}
	a, b := splitLines(oldText), splitLines(newText)
	ops := diffOps(a, b)
	var out strings.Builder
	fmt.Fprintf(&out, "--- a/%s\n+++ b/%s\n", oldName, newName)
	for _, h := range hunksOf(ops) {
		out.WriteString(h.String())
	}
	return out.String()
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	return strings.Split(strings.TrimSuffix(s, "\n"), "\n")
}

// diffOp is one line of the diff: ' ' kept, '-' removed, '+' added.
type diffOp struct {
	kind byte
	text string
}

// diffOps lines up a and b: the common start and end are kept, and the middle is compared by its longest common
// subsequence.
func diffOps(a, b []string) []diffOp {
	start := 0
	for start < len(a) && start < len(b) && a[start] == b[start] {
		start++
	}
	endA, endB := len(a), len(b)
	for endA > start && endB > start && a[endA-1] == b[endB-1] {
		endA--
		endB--
	}
	var ops []diffOp
	for _, l := range a[:start] {
		ops = append(ops, diffOp{' ', l})
	}
	ops = append(ops, middleOps(a[start:endA], b[start:endB])...)
	for _, l := range a[endA:] {
		ops = append(ops, diffOp{' ', l})
	}
	return ops
}

func middleOps(a, b []string) []diffOp {
	var ops []diffOp
	if len(a) > diffMaxMiddle || len(b) > diffMaxMiddle {
		for _, l := range a {
			ops = append(ops, diffOp{'-', l})
		}
		for _, l := range b {
			ops = append(ops, diffOp{'+', l})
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
	for i < len(a) && j < len(b) {
		switch {
		case a[i] == b[j]:
			ops = append(ops, diffOp{' ', a[i]})
			i++
			j++
		case lcs[i+1][j] >= lcs[i][j+1]:
			ops = append(ops, diffOp{'-', a[i]})
			i++
		default:
			ops = append(ops, diffOp{'+', b[j]})
			j++
		}
	}
	for ; i < len(a); i++ {
		ops = append(ops, diffOp{'-', a[i]})
	}
	for ; j < len(b); j++ {
		ops = append(ops, diffOp{'+', b[j]})
	}
	return ops
}

type diffHunk struct {
	oldStart, oldLines, newStart, newLines int
	lines                                  []diffOp
}

func (h diffHunk) String() string {
	var b strings.Builder
	fmt.Fprintf(&b, "@@ -%s +%s @@\n", rangeText(h.oldStart, h.oldLines), rangeText(h.newStart, h.newLines))
	for _, l := range h.lines {
		b.WriteByte(l.kind)
		b.WriteString(l.text)
		b.WriteByte('\n')
	}
	return b.String()
}

func rangeText(start, n int) string {
	if n == 1 {
		return fmt.Sprint(start)
	}
	if n == 0 {
		start-- // an empty range is named by the line before it
	}
	return fmt.Sprintf("%d,%d", start, n)
}

// hunksOf groups the changed lines with their context: changes at most twice the context apart share a hunk.
func hunksOf(ops []diffOp) []diffHunk {
	oldNo, newNo := make([]int, len(ops)+1), make([]int, len(ops)+1)
	oldNo[0], newNo[0] = 1, 1
	for i, op := range ops {
		oldNo[i+1], newNo[i+1] = oldNo[i], newNo[i]
		if op.kind != '+' {
			oldNo[i+1]++
		}
		if op.kind != '-' {
			newNo[i+1]++
		}
	}
	var hunks []diffHunk
	for i := 0; i < len(ops); {
		if ops[i].kind == ' ' {
			i++
			continue
		}
		start, last := max(0, i-diffContext), i
		for j := i + 1; j < len(ops) && j-last-1 <= 2*diffContext; j++ {
			if ops[j].kind != ' ' {
				last = j
			}
		}
		end := min(len(ops), last+1+diffContext)
		h := diffHunk{oldStart: oldNo[start], newStart: newNo[start], lines: ops[start:end]}
		for _, l := range h.lines {
			if l.kind != '+' {
				h.oldLines++
			}
			if l.kind != '-' {
				h.newLines++
			}
		}
		hunks = append(hunks, h)
		i = end
	}
	return hunks
}
