// SPDX-License-Identifier: Apache-2.0

package ostrash

import (
	"os"
	"path/filepath"
)

// move puts the folder in ~/.Trash, under a free name. Finder shows it there; "Put Back" is not available for what a
// program placed in the folder itself.
func move(path string) error {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ErrUnavailable
	}
	dir := filepath.Join(home, ".Trash")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return ErrUnavailable
	}
	return relocate(path, filepath.Join(dir, uniqueIn(dir, filepath.Base(path))))
}
