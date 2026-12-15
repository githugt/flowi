// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"errors"
	"fmt"
	"strings"
)

// ConflictSide is the side of a git conflict to keep.
type ConflictSide string

// The sides: "mine" is what the current branch had (above =======), "theirs" what came in (below it).
const (
	KeepMine   ConflictSide = "mine"
	KeepTheirs ConflictSide = "theirs"
)

// ErrConflictNotSimple says the markers are not in a shape that can be resolved by taking one side.
var ErrConflictNotSimple = errors.New("the conflict markers are not in the usual shape, so Flowi will not guess: fix the file in an editor")

// marker says which kind of conflict marker a line is: "<<<<<<<", "|||||||", "=======" or ">>>>>>>", or "".
func marker(line string) string {
	line = strings.TrimRight(line, "\r\n")
	for _, m := range []string{"<<<<<<<", "|||||||", ">>>>>>>"} {
		if line == m || strings.HasPrefix(line, m+" ") {
			return m
		}
	}
	if line == "=======" {
		return "======="
	}
	return ""
}

// CountConflicts is how many conflict hunks the text holds, or an error when the markers are not well formed.
func CountConflicts(text string) (int, error) {
	n := 0
	_, err := walkConflicts(text, "", &n)
	return n, err
}

// ResolveConflict takes one side of every conflict hunk of text and drops the other side and the marker lines (and, with
// the diff3 style, the common ancestor). It refuses a file whose markers are unbalanced or nested, and one with no
// conflict at all, so it never rewrites anything but the plain case.
func ResolveConflict(text string, side ConflictSide) (string, error) {
	if side != KeepMine && side != KeepTheirs {
		return "", fmt.Errorf("unknown side %q", side)
	}
	n := 0
	out, err := walkConflicts(text, side, &n)
	if err != nil {
		return "", err
	}
	if n == 0 {
		return "", errors.New("the file holds no conflict markers")
	}
	return out, nil
}

// walkConflicts reads the text line by line as a small state machine. With a side it also builds the resolved text.
func walkConflicts(text string, side ConflictSide, n *int) (string, error) {
	const (
		outside = iota
		mine
		base
		theirs
	)
	state := outside
	var b strings.Builder
	for _, line := range strings.SplitAfter(text, "\n") {
		if line == "" {
			continue
		}
		switch m := marker(line); {
		case m == "<<<<<<<" && state == outside:
			state = mine
			*n++
		case m == "|||||||" && state == mine:
			state = base
		case m == "=======" && (state == mine || state == base):
			state = theirs
		case m == ">>>>>>>" && state == theirs:
			state = outside
		case m != "" && (m != "=======" || state != outside):
			// A marker where it cannot be: nested hunks, or an end without a start.
			return "", ErrConflictNotSimple
		case state == outside, state == mine && side == KeepMine, state == theirs && side == KeepTheirs:
			b.WriteString(line)
		}
	}
	if state != outside {
		return "", ErrConflictNotSimple
	}
	return b.String(), nil
}
