// SPDX-License-Identifier: Apache-2.0

// Package rootpath keeps a file path a collection names inside the collection folder. A collection is often cloned
// from someone else, so a path in it ("../../.ssh/id", an absolute path, or a symlink that points elsewhere) must not
// reach the person's other files.
package rootpath

import (
	"errors"
	"fmt"
	"io/fs"
	"path/filepath"
	"strings"
)

// ErrOutside means a path leaves the collection folder.
var ErrOutside = errors.New("the path is outside the collection folder")

// Resolve returns path (absolute, or relative to root) with its symlinks resolved, when the result is inside root.
// Before: callers compared the paths as text, so a symlink inside the collection that pointed at ~/.aws/credentials
// passed. A path that does not exist yet is checked as written (its folder's symlinks are still resolved).
func Resolve(root, path string) (string, error) {
	realRoot, err := filepath.EvalSymlinks(root)
	if err != nil {
		return "", fmt.Errorf("resolving the collection folder: %w", err)
	}
	if !filepath.IsAbs(path) {
		path = filepath.Join(realRoot, path)
	}
	resolved, err := evalExisting(filepath.Clean(path))
	if err != nil {
		return "", fmt.Errorf("resolving %q: %w", path, err)
	}
	if !within(realRoot, resolved) {
		return "", fmt.Errorf("%w: %s", ErrOutside, path)
	}
	return resolved, nil
}

// evalExisting resolves the symlinks of path; when the file does not exist it resolves the deepest folder that does
// and puts the missing rest back, so the caller still gets the "no such file" error from its own open.
func evalExisting(path string) (string, error) {
	rest := ""
	for p := path; ; p = filepath.Dir(p) {
		resolved, err := filepath.EvalSymlinks(p)
		if err == nil {
			return filepath.Join(resolved, rest), nil
		}
		if !errors.Is(err, fs.ErrNotExist) || filepath.Dir(p) == p {
			return "", err
		}
		rest = filepath.Join(filepath.Base(p), rest)
	}
}

func within(root, path string) bool {
	rel, err := filepath.Rel(root, path)
	return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
