// SPDX-License-Identifier: Apache-2.0

package ostrash

import (
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"
)

// move follows the freedesktop.org trash specification for the user's own trash: the folder goes to
// $XDG_DATA_HOME/Trash/files with a .trashinfo file in Trash/info that says where it came from, which is what a file
// manager reads to put it back.
func move(path string) error {
	root := trashRoot()
	if root == "" {
		return ErrUnavailable
	}
	files, info := filepath.Join(root, "files"), filepath.Join(root, "info")
	for _, d := range []string{files, info} {
		if err := os.MkdirAll(d, 0o700); err != nil {
			return fmt.Errorf("%w: %v", ErrUnavailable, err)
		}
	}
	base := filepath.Base(path)
	name := uniqueIn(files, base)
	// The .trashinfo is made first, as the specification says, and claims the name; it goes again if the move fails.
	infoFile := filepath.Join(info, name+".trashinfo")
	for {
		f, err := os.OpenFile(infoFile, os.O_CREATE|os.O_EXCL|os.O_WRONLY, 0o600)
		if err == nil {
			_, werr := fmt.Fprintf(f, "[Trash Info]\nPath=%s\nDeletionDate=%s\n", encodePath(path), time.Now().Format("2006-01-02T15:04:05"))
			if cerr := f.Close(); werr == nil {
				werr = cerr
			}
			if werr != nil {
				_ = os.Remove(infoFile)
				return werr
			}
			break
		}
		if !os.IsExist(err) {
			return fmt.Errorf("%w: %v", ErrUnavailable, err)
		}
		name = uniqueIn(files, base+" "+fmt.Sprint(time.Now().UnixNano()%1000))
		infoFile = filepath.Join(info, name+".trashinfo")
	}
	if err := relocate(path, filepath.Join(files, name)); err != nil {
		_ = os.Remove(infoFile)
		return err
	}
	return nil
}

func trashRoot() string {
	if x := os.Getenv("XDG_DATA_HOME"); x != "" && filepath.IsAbs(x) {
		return filepath.Join(x, "Trash")
	}
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return ""
	}
	return filepath.Join(home, ".local", "share", "Trash")
}

// encodePath writes an absolute path the way a .trashinfo wants it: percent-encoded, with the slashes left.
func encodePath(p string) string {
	parts := strings.Split(p, "/")
	for i, s := range parts {
		parts[i] = url.PathEscape(s)
	}
	return strings.Join(parts, "/")
}
