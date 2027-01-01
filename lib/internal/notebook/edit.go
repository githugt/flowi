// SPDX-License-Identifier: Apache-2.0

package notebook

import (
	"errors"
	"fmt"
	"sort"
	"strings"

	"github.com/goccy/go-yaml"
)

// End is the position that puts a new block after the last one (or at the end of a page that has none).
const End = -1

// ErrNoBlock is returned when an edit names a block the page does not have.
var ErrNoBlock = errors.New("the page has no such block")

// YAML is the block as a fence holds it: fields in a fixed order, so a block edited by a form reads the same each time.
// Comments a person wrote inside the block are not kept: a form wrote it.
func (b Block) YAML() string {
	var out strings.Builder
	line := func(key, value string) {
		if value != "" {
			fmt.Fprintf(&out, "%s: %s\n", key, scalar(value))
		}
	}
	if b.Number > 0 {
		fmt.Fprintf(&out, "number: %d\n", b.Number)
	}
	line("name", b.Name)
	line("request", b.Request)
	line("flow", b.Flow)
	line("version", b.Version)
	line("env", b.Env)
	values, key := b.With, "with"
	if b.Flow != "" {
		values, key = b.Inputs, "inputs"
	}
	if len(values) > 0 {
		out.WriteString(key + ":\n")
		names := make([]string, 0, len(values))
		for k := range values {
			names = append(names, k)
		}
		sort.Strings(names)
		for _, k := range names {
			fmt.Fprintf(&out, "  %s: %s\n", scalar(k), scalar(values[k]))
		}
	}
	line("expect", b.Expect)
	if len(b.Assert) > 0 {
		out.WriteString("assert:\n")
		for _, a := range b.Assert {
			fmt.Fprintf(&out, "  - %s\n", scalar(a))
		}
	}
	return out.String()
}

// scalar writes a string as a YAML scalar, quoted when it has to be ({{x}}, "2", a colon…).
func scalar(s string) string {
	data, err := yaml.Marshal(s)
	if err != nil {
		return fmt.Sprintf("%q", s)
	}
	return strings.TrimRight(string(data), "\n")
}

// fenced is the block as the lines of a fenced block.
func fenced(b Block) string { return "```" + Language + "\n" + b.YAML() + "```\n" }

// ReplaceBlock writes block index again from b, and leaves everything else of the page as it was, the result under it
// included (a run replaces it).
func (n Notebook) ReplaceBlock(index int, b Block) (Notebook, error) {
	parts := append([]part(nil), n.parts...)
	for i, p := range parts {
		if p.kind == partBlock && p.block.Index == index {
			parts[i] = part{kind: partBlock, raw: fenced(b), block: p.block}
			return Parse(Notebook{parts: parts}.Source()), nil
		}
	}
	return n, fmt.Errorf("block %d: %w", index, ErrNoBlock)
}

// InsertBlock puts b after block after (and the result under it), or at the end of the page for End. lead is text put
// above it, a sentence that says what the block is for; empty adds none.
func (n Notebook) InsertBlock(after int, b Block, lead string) (Notebook, error) {
	at := len(n.parts)
	if after != End {
		at = -1
		for i, p := range n.parts {
			if p.kind == partBlock && p.block.Index == after {
				at = i + 1
				if at < len(n.parts) && n.parts[at].kind == partResult {
					at++
				}
			}
		}
		if at < 0 {
			return n, fmt.Errorf("block %d: %w", after, ErrNoBlock)
		}
	}
	before, rest := Notebook{parts: n.parts[:at]}.Source(), Notebook{parts: n.parts[at:]}.Source()
	var add strings.Builder
	switch {
	case before == "" || strings.HasSuffix(before, "\n\n"):
	case strings.HasSuffix(before, "\n"):
		add.WriteString("\n")
	default:
		add.WriteString("\n\n")
	}
	if lead = strings.TrimSpace(lead); lead != "" {
		add.WriteString(lead + "\n\n")
	}
	add.WriteString(fenced(b))
	if rest != "" && !strings.HasPrefix(rest, "\n") {
		add.WriteString("\n")
	}
	return Parse(before + add.String() + rest), nil
}

// RemoveBlock takes block index out, with its result. The text around it stays.
func (n Notebook) RemoveBlock(index int) (Notebook, error) {
	var parts []part
	found := false
	for i := 0; i < len(n.parts); i++ {
		p := n.parts[i]
		if p.kind == partBlock && p.block.Index == index {
			found = true
			if i+1 < len(n.parts) && n.parts[i+1].kind == partResult {
				i++
			}
			continue
		}
		parts = append(parts, p)
	}
	if !found {
		return n, fmt.Errorf("block %d: %w", index, ErrNoBlock)
	}
	return Parse(Notebook{parts: parts}.Source()), nil
}
