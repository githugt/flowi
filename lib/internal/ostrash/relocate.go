// SPDX-License-Identifier: Apache-2.0

//go:build linux || darwin

package ostrash

import (
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
)

// The folders of the Linux and macOS trash are moved by us, so a move can need a copy across disks; Windows hands the work to the shell.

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

// copyTree copies src (a file, a link or a folder) to dst, which must not exist. Everything inside a folder is made through
// an os.Root on the new folder, so no name met while walking can take a write outside it, whatever is changed under the walk.
func copyTree(src, dst string) error {
	top, err := os.Lstat(src)
	if err != nil {
		return err
	}
	if !top.IsDir() {
		return copyLeaf(src, dst, top)
	}
	if err := os.MkdirAll(dst, top.Mode().Perm()|0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(dst)
	if err != nil {
		return err
	}
	defer root.Close()
	return filepath.WalkDir(src, func(p string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		rel, err := filepath.Rel(src, p)
		if err != nil || rel == "." {
			return err
		}
		info, err := d.Info()
		if err != nil {
			return err
		}
		switch {
		case d.IsDir():
			return root.Mkdir(rel, info.Mode().Perm()|0o700)
		case info.Mode()&fs.ModeSymlink != 0:
			link, err := os.Readlink(p)
			if err != nil {
				return err
			}
			return root.Symlink(link, rel)
		default:
			return copyFile(p, info.Mode().Perm(), func(flag int, mode fs.FileMode) (*os.File, error) { return root.OpenFile(rel, flag, mode) })
		}
	})
}

// copyLeaf copies one file or link that is not inside a folder.
func copyLeaf(src, dst string, info fs.FileInfo) error {
	if info.Mode()&fs.ModeSymlink != 0 {
		link, err := os.Readlink(src)
		if err != nil {
			return err
		}
		return os.Symlink(link, dst)
	}
	return copyFile(src, info.Mode().Perm(), func(flag int, mode fs.FileMode) (*os.File, error) { return os.OpenFile(dst, flag, mode) })
}

// copyFile writes the file src to the one open makes, which it asks for with the flags that keep it from replacing a file.
func copyFile(src string, mode fs.FileMode, open func(flag int, mode fs.FileMode) (*os.File, error)) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := open(os.O_CREATE|os.O_EXCL|os.O_WRONLY, mode)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		_ = out.Close()
		return err
	}
	return out.Close()
}
