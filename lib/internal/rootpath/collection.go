// SPDX-License-Identifier: Apache-2.0

package rootpath

import (
	"errors"
	"os"
	"path/filepath"

	"github.com/githugt/flowi/lib/diag"
)

// manifest is the file that makes a folder a collection.
const manifest = "flowi.yaml"

// Writable refuses (FLW-WRITE-009) to write file when it is in a collection and a link takes it out of that collection.
// A collection is often cloned from someone else, and a link in it can point anywhere on the machine. A file that is in
// no collection passes.
func Writable(file string) error { return confine(file, file) }

// Removable is Writable for removing or renaming the entry itself: a link in the collection may go, whatever it points
// to; nothing that is reached through a linked folder may.
func Removable(entry string) error { return confine(entry, filepath.Dir(entry)) }

// confine checks that target, the part of file that a change would touch, is inside the collection file is in.
func confine(file, target string) error {
	abs, err := filepath.Abs(file)
	if err != nil {
		return err
	}
	root := collectionAbove(abs)
	if root == "" {
		return nil
	}
	if target, err = filepath.Abs(target); err != nil {
		return err
	}
	_, err = Resolve(root, target)
	if !errors.Is(err, ErrOutside) {
		return err
	}
	name, relErr := filepath.Rel(root, abs)
	if relErr != nil {
		name = filepath.Base(abs)
	}
	return diag.List{diag.New(diag.CodeWriteLinkedOutside, diag.Location{File: file}, map[string]string{"file": filepath.ToSlash(name)})}.Err()
}

// collectionAbove is the outermost folder above file that holds a manifest, going by the path as written, or "". The
// outermost, so that a link to another collection does not make that one the collection the file is in.
func collectionAbove(file string) string {
	root := ""
	for dir := filepath.Dir(file); ; dir = filepath.Dir(dir) {
		if info, err := os.Stat(filepath.Join(dir, manifest)); err == nil && !info.IsDir() {
			root = dir
		}
		if filepath.Dir(dir) == dir {
			return root
		}
	}
}
