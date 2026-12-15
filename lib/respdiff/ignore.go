// SPDX-License-Identifier: Apache-2.0

package respdiff

import (
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
)

// Pattern is a place in a JSON body that a comparison leaves out, written as a small subset of JSONPath: $ for the
// body, .name or ['name'] or ["name"] for a field, [3] for a list position and [*] for any list position, so
// $.items[*].id is the id of every item. Fields that change on every send (an id, a timestamp) are left out this way.
type Pattern struct {
	steps []patternStep
}

type patternStep struct {
	name  string
	index int
	kind  stepKind
}

type stepKind byte

const (
	stepName stepKind = iota
	stepIndex
	stepAny
)

// ErrPattern is returned for text that is not a pattern.
var ErrPattern = errors.New("not a path of a JSON body")

// ParsePattern reads a pattern. The paths a comparison writes ($.items[3].price, $["x id"]) are patterns too: they
// match themselves.
func ParsePattern(s string) (Pattern, error) {
	steps, err := parseSteps(s, true)
	if err != nil {
		return Pattern{}, err
	}
	return Pattern{steps: steps}, nil
}

// ParsePatterns reads patterns, leaving out the ones that are not (nothing can match them) and saying how many.
func ParsePatterns(list []string) (ps []Pattern, skipped int) {
	for _, s := range list {
		p, err := ParsePattern(s)
		if err != nil {
			skipped++
			continue
		}
		ps = append(ps, p)
	}
	return ps, skipped
}

// Matches says whether the pattern covers path, a path of a comparison or of the response tree.
func (p Pattern) Matches(path string) bool {
	have, err := parseSteps(path, false)
	if err != nil || len(have) != len(p.steps) {
		return false
	}
	for i, w := range p.steps {
		h := have[i]
		switch {
		case w.kind == stepAny && h.kind != stepIndex:
			return false
		case w.kind != stepAny && (w.kind != h.kind || w.name != h.name || w.index != h.index):
			return false
		}
	}
	return true
}

// PatternOf is the pattern that ignores the field at path: the path with every list position as [*]. The path is
// written the way a comparison or the response tree writes it.
func PatternOf(path string) (string, error) {
	steps, err := parseSteps(path, false)
	if err != nil {
		return "", err
	}
	var b strings.Builder
	b.WriteString("$")
	for _, s := range steps {
		switch s.kind {
		case stepIndex:
			b.WriteString("[*]")
		default:
			b.WriteString(keyPath(s.name))
		}
	}
	return b.String(), nil
}

// parseSteps reads the steps of a path; pattern allows [*].
func parseSteps(path string, pattern bool) ([]patternStep, error) {
	if !strings.HasPrefix(path, "$") {
		return nil, fmt.Errorf("%q: %w", path, ErrPattern)
	}
	var out []patternStep
	for i := 1; i < len(path); {
		step, next, ok := readStep(path, i, pattern)
		if !ok {
			return nil, fmt.Errorf("%q: %w", path, ErrPattern)
		}
		out = append(out, step)
		i = next
	}
	return out, nil
}

// readStep reads the step that starts at path[i] and says where the next one starts.
func readStep(path string, i int, pattern bool) (patternStep, int, bool) {
	rest := path[i:]
	switch {
	case rest[0] == '.':
		j := strings.IndexAny(rest[1:], ".[")
		if j < 0 {
			j = len(rest) - 1
		}
		if j == 0 {
			return patternStep{}, 0, false
		}
		return patternStep{name: rest[1 : 1+j]}, i + 1 + j, true
	case strings.HasPrefix(rest, `["`):
		j := 2
		for j < len(rest) && rest[j] != '"' {
			j += 1 + b2i(rest[j] == '\\')
		}
		if j+1 >= len(rest) || rest[j+1] != ']' {
			return patternStep{}, 0, false
		}
		var name string
		if json.Unmarshal([]byte(rest[1:j+1]), &name) != nil {
			return patternStep{}, 0, false
		}
		return patternStep{name: name}, i + j + 2, true
	case strings.HasPrefix(rest, "['"):
		var name strings.Builder
		j := 2
		for j < len(rest) && (rest[j] != '\'' || j+1 >= len(rest) || rest[j+1] != ']') {
			if rest[j] == '\\' && j+1 < len(rest) && rest[j+1] == '\'' {
				j++
			}
			name.WriteByte(rest[j])
			j++
		}
		if j >= len(rest) {
			return patternStep{}, 0, false
		}
		return patternStep{name: name.String()}, i + j + 2, true
	case pattern && strings.HasPrefix(rest, "[*]"):
		return patternStep{kind: stepAny}, i + 3, true
	case rest[0] == '[':
		j := strings.IndexByte(rest, ']')
		if j < 0 {
			return patternStep{}, 0, false
		}
		n, err := strconv.Atoi(rest[1:j])
		if err != nil || n < 0 || rest[1] == '+' || rest[1] == '-' {
			return patternStep{}, 0, false
		}
		return patternStep{kind: stepIndex, index: n}, i + j + 1, true
	}
	return patternStep{}, 0, false
}

func b2i(b bool) int {
	if b {
		return 1
	}
	return 0
}
