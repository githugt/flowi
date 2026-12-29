// SPDX-License-Identifier: Apache-2.0

package skills

import (
	"bytes"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// What Install did with one skill.
const (
	Wrote     = "wrote"     // there was no file
	Replaced  = "replaced"  // a different file was there and force was given
	Unchanged = "unchanged" // the same text was already there; nothing was written
)

// Installed says what Install did with one skill.
type Installed struct {
	Name   string `json:"name"`
	Path   string `json:"path"`
	Action string `json:"action"`
}

// ConflictError means Install found files of the same name with different content and was not told to replace them. Nothing
// was written.
type ConflictError struct{ Paths []string }

func (e *ConflictError) Error() string {
	return "these files exist with different content and were not replaced: " + strings.Join(e.Paths, ", ")
}

// Install writes <dir>/<name>/SKILL.md for each named skill (all of them when none is named). A file that already holds the
// same text is left alone, so installing twice changes nothing. A file with other content is never replaced unless force is
// set; otherwise a ConflictError lists them all and nothing at all is written, so a half-installed set cannot happen.
func Install(dir string, force bool, names ...string) ([]Installed, error) {
	chosen, err := Select(names...)
	if err != nil {
		return nil, err
	}
	plan := make([]Installed, 0, len(chosen))
	var conflicts []string
	for _, s := range chosen {
		path := filepath.Join(dir, s.Name, FileName)
		action, err := planFile(path, s.Text)
		if err != nil {
			return nil, err
		}
		if action == Replaced && !force {
			conflicts = append(conflicts, path)
		}
		plan = append(plan, Installed{Name: s.Name, Path: path, Action: action})
	}
	if len(conflicts) > 0 {
		return nil, &ConflictError{Paths: conflicts}
	}
	for i, p := range plan {
		if p.Action == Unchanged {
			continue
		}
		if err := writeSkill(p.Path, chosen[i].Text); err != nil {
			return nil, err
		}
	}
	return plan, nil
}

// planFile says what writing text to path would do: Wrote for a new file, Unchanged for the same text, Replaced for other text.
func planFile(path, text string) (string, error) {
	have, err := os.ReadFile(path) //nolint:gosec // path is the install folder, chosen by the person, plus a skill's own name
	switch {
	case errors.Is(err, os.ErrNotExist):
		return Wrote, nil
	case err != nil:
		return "", fmt.Errorf("reading %s: %w", path, err)
	case bytes.Equal(normalizeLines(have), normalizeLines([]byte(text))):
		return Unchanged, nil
	}
	return Replaced, nil
}

// normalizeLines treats a file that git turned into CRLF line ends as the same text.
func normalizeLines(b []byte) []byte { return bytes.ReplaceAll(b, []byte("\r\n"), []byte("\n")) }

func writeSkill(path, text string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o750); err != nil {
		return fmt.Errorf("creating %s: %w", filepath.Dir(path), err)
	}
	// Write beside the target and rename, so an interrupted write never leaves half a skill under the real name.
	tmp, err := os.CreateTemp(filepath.Dir(path), ".tmp-*")
	if err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	defer os.Remove(tmp.Name()) //nolint:errcheck // removes the temp file only if the rename did not happen
	_, err = tmp.WriteString(text)
	if err == nil {
		err = tmp.Chmod(0o644) //nolint:gosec // a skill is documentation, meant to be read by the client and committed with the project
	}
	if closeErr := tmp.Close(); err == nil {
		err = closeErr
	}
	if err == nil {
		err = os.Rename(tmp.Name(), path)
	}
	if err != nil {
		return fmt.Errorf("writing %s: %w", path, err)
	}
	return nil
}
