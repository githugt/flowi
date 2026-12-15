// SPDX-License-Identifier: Apache-2.0

package examplefile

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/theory/jsonpath"
)

// The tests that go beyond missing, present and equals.
const (
	TestContains = "contains"
	TestRegex    = "regex"
	TestJSONPath = "jsonpath"
)

// maxRegexLen bounds a pattern a file may carry. Go's regexp runs in linear time, so a long pattern costs memory only.
const maxRegexLen = 1024

// holds reports whether one condition is true for the call.
func holds(w When, c CallData) bool {
	if w.Test == TestJSONPath {
		return jsonPathHolds(w, c)
	}
	v, ok := c.Value(w.Path)
	present := ok && v != ""
	switch w.Test {
	case TestMissing:
		return !present
	case TestPresent:
		return present
	case TestEquals:
		return ok && v == w.Value
	case TestContains:
		return ok && strings.Contains(v, w.Value)
	case TestRegex:
		re, err := regexp.Compile(w.Value)
		return err == nil && ok && re.MatchString(v)
	}
	return false
}

// jsonPathHolds is true when the JSONPath of the condition selects a value of the call's body whose text is Value.
func jsonPathHolds(w When, c CallData) bool {
	p, err := jsonpath.Parse(w.Expr)
	if err != nil || c.Body == nil {
		return false
	}
	for node := range p.Select(c.Body).All() {
		if text, ok := textOf(node, node != nil); ok && text == w.Value {
			return true
		}
	}
	return false
}

// Check reports a condition that can never hold because it is malformed: a pattern that is not a regular expression,
// or a JSONPath that does not parse. A file carrying one is not used, so the mistake shows at once and not as an
// example that never matches.
func Check(w When) error {
	switch w.Test {
	case TestRegex:
		if len(w.Value) > maxRegexLen {
			return fmt.Errorf("when %s: the pattern is longer than %d characters", w.Path, maxRegexLen)
		}
		if _, err := regexp.Compile(w.Value); err != nil {
			return fmt.Errorf("when %s: %w", w.Path, err)
		}
	case TestJSONPath:
		if _, err := jsonpath.Parse(w.Expr); err != nil {
			return fmt.Errorf("when %s: the JSONPath %q: %w", w.Path, w.Expr, err)
		}
	}
	return nil
}

// Specificity ranks a list of conditions: how many there are, then how much each says (an exact value says more than
// a pattern, a pattern more than a part, a part more than that something is there). When several examples match a
// call, the one with the greater rank is the answer; equal ranks fall back to file order.
func Specificity(when []When) (count, weight int) {
	for _, w := range when {
		switch w.Test {
		case TestEquals, TestJSONPath:
			weight += 4
		case TestRegex:
			weight += 3
		case TestContains:
			weight += 2
		default:
			weight++
		}
	}
	return len(when), weight
}

func describeOne(w When) string {
	switch w.Test {
	case TestMissing:
		return w.Path + " is missing"
	case TestPresent:
		return w.Path + " is present"
	case TestContains:
		return w.Path + " contains “" + w.Value + "”"
	case TestRegex:
		return w.Path + " matches /" + w.Value + "/"
	case TestJSONPath:
		return w.Path + " " + w.Expr + " = “" + w.Value + "”"
	}
	return w.Path + " = “" + w.Value + "”"
}
