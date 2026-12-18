// SPDX-License-Identifier: Apache-2.0

// Package ostrash moves a file or folder to the operating system's trash (the Recycle Bin on Windows, the Trash on
// macOS and in freedesktop desktops), so that what was removed can be got back.
package ostrash

import (
	"errors"
	"os"
	"path/filepath"
)

// ErrUnavailable means the system has no trash that could take it (no home folder, no desktop, a read-only disk).
var ErrUnavailable = errors.New("the system has no trash that can take this")

// Move sends path to the trash. It returns an error, and leaves path where it was, when it cannot.
func Move(path string) error {
	abs, err := filepath.Abs(path)
	if err != nil {
		return err
	}
	if _, err := os.Lstat(abs); err != nil {
		return err
	}
	return move(abs)
}
