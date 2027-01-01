// SPDX-License-Identifier: Apache-2.0

// Package skills holds the skills that teach an assistant the order to use Flowi's MCP tools in. Each is a SKILL.md with a
// name and a description in its frontmatter, embedded in the binary, so the same text is installed for a client that reads
// skills from a folder (Install) and offered over MCP as a resource and a prompt, by whoever serves it.
package skills

import (
	"embed"
	"errors"
	"fmt"
	"io/fs"
	"slices"
	"strings"

	"github.com/goccy/go-yaml"
)

//go:embed flowi-*/SKILL.md
var content embed.FS

// FileName is the name of the file in a skill's folder.
const FileName = "SKILL.md"

// Limits a skill keeps to, so it is cheap to load: a client reads the description of every skill on each turn and the whole
// text when it uses one.
const (
	MaxDescription = 300
	MaxLines       = 150
)

// Skill is one skill.
type Skill struct {
	// Name is the skill's name and the name of its folder.
	Name string
	// Description says what the skill is for and when to use it.
	Description string
	// Body is the text after the frontmatter.
	Body string
	// Text is the whole file, frontmatter included: what is installed, shown and served.
	Text string
}

// Parse reads a SKILL.md: a YAML frontmatter between two "---" lines with name and description, then the body.
func Parse(text string) (Skill, error) {
	rest, ok := strings.CutPrefix(strings.ReplaceAll(text, "\r\n", "\n"), "---\n")
	if !ok {
		return Skill{}, errors.New("the file does not start with a --- frontmatter line")
	}
	front, body, ok := strings.Cut(rest, "\n---\n")
	if !ok {
		return Skill{}, errors.New("the frontmatter is not closed by a --- line")
	}
	var meta struct {
		Name        string `yaml:"name"`
		Description string `yaml:"description"`
	}
	if err := yaml.Unmarshal([]byte(front), &meta); err != nil {
		return Skill{}, fmt.Errorf("reading the frontmatter: %w", err)
	}
	if meta.Name == "" || meta.Description == "" {
		return Skill{}, errors.New("the frontmatter needs a name and a description")
	}
	return Skill{Name: meta.Name, Description: meta.Description, Body: strings.TrimLeft(body, "\n"), Text: text}, nil
}

// All returns every skill, sorted by name. The skills are embedded and checked by this package's tests, so an error means a
// broken build, not bad input.
func All() ([]Skill, error) {
	dirs, err := fs.ReadDir(content, ".")
	if err != nil {
		return nil, fmt.Errorf("listing the embedded skills: %w", err)
	}
	out := make([]Skill, 0, len(dirs))
	for _, d := range dirs {
		raw, err := content.ReadFile(d.Name() + "/" + FileName)
		if err != nil {
			return nil, fmt.Errorf("reading skill %s: %w", d.Name(), err)
		}
		s, err := Parse(string(raw))
		if err != nil {
			return nil, fmt.Errorf("skill %s: %w", d.Name(), err)
		}
		if s.Name != d.Name() {
			return nil, fmt.Errorf("skill %s: the name in the frontmatter is %q, it must be the folder's name", d.Name(), s.Name)
		}
		out = append(out, s)
	}
	slices.SortFunc(out, func(a, b Skill) int { return strings.Compare(a.Name, b.Name) })
	return out, nil
}

// Names returns the names of the skills, sorted.
func Names() ([]string, error) {
	all, err := All()
	if err != nil {
		return nil, err
	}
	names := make([]string, len(all))
	for i, s := range all {
		names[i] = s.Name
	}
	return names, nil
}

// ErrUnknown is wrapped by the error of a name that is not a skill; the message lists the names there are.
var ErrUnknown = errors.New("no such skill")

// Select returns the skills with the given names, in that order, or all of them when no name is given.
func Select(names ...string) ([]Skill, error) {
	all, err := All()
	if err != nil {
		return nil, err
	}
	if len(names) == 0 {
		return all, nil
	}
	out := make([]Skill, 0, len(names))
	for _, n := range names {
		i := slices.IndexFunc(all, func(s Skill) bool { return s.Name == n })
		if i < 0 {
			have := make([]string, len(all))
			for j, s := range all {
				have[j] = s.Name
			}
			return nil, fmt.Errorf("%w %q (the skills are %s)", ErrUnknown, n, strings.Join(have, ", "))
		}
		if !slices.ContainsFunc(out, func(s Skill) bool { return s.Name == n }) {
			out = append(out, all[i])
		}
	}
	return out, nil
}
