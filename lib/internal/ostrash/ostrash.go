// SPDX-License-Identifier: Apache-2.0

// Package ostrash moves a file or folder to the operating system's trash (the Recycle Bin on Windows, the Trash on
// macOS and in freedesktop desktops), so that what was removed can be got back.
package ostrash

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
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

// uniqueIn returns a name for base that is free in dir: base itself, or base with a number before its extension.
func uniqueIn(dir, base string) string {
	name := base
	ext := filepath.Ext(base)
	stem := base[:len(base)-len(ext)]
	for n := 2; ; n++ {
		if _, err := os.Lstat(filepath.Join(dir, name)); errors.Is(err, fs.ErrNotExist) {
			return name
		}
		name = fmt.Sprintf("%s %d%s", stem, n, ext)
	}
}

// relocate moves src to dst: a rename, and where that crosses disks, a copy followed by removing the original.
func relocate(src, dst string) error {
	if err := os.Rename(src, dst); err == nil {
		return nil
	}
	if err := copyTree(src, dst); err != nil {
		_ = os.RemoveAll(dst)
		return err
	}
	return os.RemoveAll(src)
}

func copyTree(src, dst string) error {
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil {
			return err
		}
		target := filepath.Join(dst, rel)
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return os.MkdirAll(target, info.Mode().Perm()|0o700)
		case info.Mode()&fs.ModeSymlink != 0:
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return os.Symlink(link, target)
		default:
			return copyFile(p, target, info.Mode().Perm())
		}
	})
}

func copyFile(src, dst string, mode fs.FileMode) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.OpenFile(dst, os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
