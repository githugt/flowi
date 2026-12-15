// SPDX-License-Identifier: Apache-2.0

package dataset

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"

	"github.com/githugt/flowi/lib/internal/rootpath"
)

// confine returns path when it is inside q.Root, or when q may leave it. Before: a file path joined onto the root
// as it was, so "../../home/me/.ssh/x" or an absolute path read any file the person could, from a cloned collection.
// Symlinks are resolved too: before, a link "data/x.csv" to "~/.aws/credentials" passed the text comparison.
// A query with no Root (a try-out request that is not in a collection) is not confined.
func confine(q Query, path string) (string, error) {
	if q.Root == "" || q.AllowOutsideRoot {
		return path, nil
	}
	rel, err := filepath.Rel(filepath.Clean(q.Root), filepath.Clean(path))
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", fmt.Errorf("the path \"%s\" is outside the collection folder. To read it, turn on the setting datasets.allow_outside_collection (Settings > Requests); a collection cannot turn it on", q.Server)
	}
	resolved, err := rootpath.Resolve(q.Root, path)
	switch {
	case errors.Is(err, rootpath.ErrOutside):
		return "", fmt.Errorf("the path \"%s\" leaves the collection folder through a link. To read it, turn on the setting datasets.allow_outside_collection (Settings > Requests); a collection cannot turn it on", q.Server)
	case err != nil:
		return path, nil // a folder or file that is not there: the caller's own open reports it
	}
	return resolved, nil
}
