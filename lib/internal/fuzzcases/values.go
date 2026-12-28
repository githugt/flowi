// SPDX-License-Identifier: Apache-2.0

package fuzzcases

import (
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"
	"unicode/utf8"
)

// MaxValueSize is the most text one value of a template may make (a megabyte): enough to break a limit, not to break this machine.
const MaxValueSize = 1 << 20

var templateRe = regexp.MustCompile(`\$\{([a-z]+)(?::([^}]*))?\}`)

// ParseValue reads a value the person wrote. Text that is valid JSON is that value: null, 12, true, [] or {"a":1}, and
// "12" with its quotes is the text 12. Anything else is text as it stands. In text, ${long:5000}, ${repeat:ab:300},
// ${nul}, ${crlf}, ${rtl} and ${emoji} stand for a run of letters, a repeated text, a NUL, a line break, a right-to-left override and a four-byte character. ${…} is used, not {{…}}, because a flow already
// reads {{…}} in the text of its steps.
func ParseValue(text string) (any, error) {
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err == nil && !dec.More() {
		if s, isText := v.(string); isText {
			return expand(s)
		}
		return v, nil
	}
	return expand(text)
}

// expand replaces each template of s by what it makes, and refuses a result past MaxValueSize.
func expand(s string) (any, error) {
	var problem error
	out := templateRe.ReplaceAllStringFunc(s, func(m string) string {
		parts := templateRe.FindStringSubmatch(m)
		made, err := makeTemplate(parts[1], parts[2], strings.Contains(m, ":"))
		if err != nil && problem == nil {
			problem = fmt.Errorf("%s: %w", m, err)
		}
		return made
	})
	switch {
	case problem != nil:
		return nil, problem
	case len(out) > MaxValueSize:
		return nil, fmt.Errorf("a value of %d bytes is too long: the most is %d", len(out), MaxValueSize)
	}
	return out, nil
}

func makeTemplate(name, arg string, hasArg bool) (string, error) {
	switch name {
	case "long":
		n, err := count(arg, 1)
		return strings.Repeat("a", max(n, 0)), err
	case "repeat":
		i := strings.LastIndexByte(arg, ':')
		if i < 0 {
			return "", errors.New("write ${repeat:text:times}")
		}
		n, err := count(arg[i+1:], max(1, len(arg[:i])))
		return strings.Repeat(arg[:i], max(n, 0)), err
	case "nul", "crlf", "rtl", "emoji":
		if hasArg {
			return "", fmt.Errorf("${%s} takes nothing after it", name)
		}
		return map[string]string{"nul": "\x00", "crlf": "\r\n", "rtl": "\u202e", "emoji": "\U0001F4A9"}[name], nil
	}
	return "", fmt.Errorf("there is no ${%s}: the ones there are are long, repeat, nul, crlf, rtl and emoji", name)
}

// count reads a number of repeats; unit is how many bytes each repeat makes, so a huge count is refused before it is built.
func count(text string, unit int) (int, error) {
	n, err := strconv.Atoi(strings.TrimSpace(text))
	switch {
	case err != nil || n < 0:
		return 0, errors.New("write a whole number of times")
	case n*unit > MaxValueSize:
		return 0, fmt.Errorf("that is %d bytes: the most is %d", n*unit, MaxValueSize)
	}
	return n, nil
}

// ParsePath reads a place the way a failure names it: owner.email, tags[0], items[1].name. "" and body are the whole body.
func ParsePath(text string) ([]any, error) {
	rest := strings.TrimSpace(text)
	if rest == "" || rest == "body" {
		return nil, nil
	}
	var path []any
	for first := true; rest != ""; first = false {
		if !first {
			if rest[0] == '.' {
				rest = rest[1:]
			} else if rest[0] != '[' {
				return nil, fmt.Errorf("%q is not a place: write owner.email or tags[0]", text)
			}
		}
		if strings.HasPrefix(rest, "[") {
			end := strings.IndexByte(rest, ']')
			n, err := 0, error(nil)
			if end > 0 {
				n, err = strconv.Atoi(rest[1:end])
			}
			if end < 0 || err != nil || n < 0 {
				return nil, fmt.Errorf("%q is not a place: a position is written [0]", text)
			}
			path, rest = append(path, n), rest[end+1:]
			continue
		}
		end := strings.IndexAny(rest, ".[")
		if end < 0 {
			end = len(rest)
		}
		if end == 0 {
			return nil, fmt.Errorf("%q is not a place: write owner.email or tags[0]", text)
		}
		path, rest = append(path, rest[:end]), rest[end:]
	}
	return path, nil
}

// showValue is a short look at a value: a long text is cut and its length said.
func showValue(v any) string {
	const most = 48
	switch x := v.(type) {
	case nil:
		return "null"
	case string:
		if n := utf8.RuneCountInString(x); n > most {
			return strconv.Quote(string([]rune(x)[:most])) + fmt.Sprintf("… (%d characters)", n)
		}
		return strconv.Quote(x)
	case json.Number:
		return x.String()
	case map[string]any:
		if len(x) == 0 {
			return "{}"
		}
		return "{…}"
	case []any:
		if len(x) == 0 {
			return "[]"
		}
		return "[…]"
	}
	return fmt.Sprint(v)
}
