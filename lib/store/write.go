// SPDX-License-Identifier: Apache-2.0

package store

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"

	"github.com/githugt/flowi/lib/arazzo"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/flowioverlay"
	"github.com/githugt/flowi/lib/internal/rootpath"
	"github.com/githugt/flowi/lib/model"
)

const newFileMode fs.FileMode = 0o644

// ErrChangedOnDisk is wrapped by Apply when a change's Old no longer matches the file on disk.
var ErrChangedOnDisk = errors.New("the file changed on disk")

// Apply writes the changes as one unit. A change with Old set is a
// compare-and-swap: when the file on disk no longer holds exactly Old, nothing
// is written and the error wraps ErrChangedOnDisk (Old nil skips the check).
// Every new content is written to a temporary file in the target's directory
// and synced first; only then do the renames run, so a failing write leaves
// every target untouched, and a failing rename puts back the files already
// replaced. Existing files keep their permissions; new files get 0644.
//
// Before: changes were written one after the other, a failure half way left
// some files new and some old, and Old was never compared, so a concurrent
// edit was overwritten.
func Apply(changes []FileChange) error {
	staged, err := stageChanges(changes)
	if err != nil {
		return err
	}
	defer staged.discard()
	return staged.commit()
}

// stagedChange is a change whose content sits in a temporary file next to its target.
type stagedChange struct {
	file     string
	tmp      string
	previous []byte // what the target held, nil when it did not exist
	mode     fs.FileMode
}

type stagedChanges []stagedChange

func stageChanges(changes []FileChange) (stagedChanges, error) {
	var staged stagedChanges
	for _, ch := range changes {
		st, err := stageChange(ch)
		if err != nil {
			staged.discard()
			return nil, err
		}
		staged = append(staged, st)
	}
	return staged, nil
}

func stageChange(ch FileChange) (stagedChange, error) {
	st := stagedChange{file: ch.File, mode: newFileMode}
	if err := rootpath.Writable(ch.File); err != nil {
		return st, err
	}
	current, err := os.ReadFile(ch.File)
	switch {
	case err == nil:
		st.previous = current
		info, statErr := os.Stat(ch.File)
		if statErr != nil {
			return st, fmt.Errorf("checking %s: %w", ch.File, statErr)
		}
		st.mode = info.Mode().Perm()
	case !errors.Is(err, fs.ErrNotExist):
		return st, fmt.Errorf("checking %s: %w", ch.File, err)
	}
	if ch.Old != nil && !bytes.Equal(ch.Old, st.previous) {
		return st, fmt.Errorf("replacing %s: %w", ch.File, ErrChangedOnDisk)
	}
	tmp, err := writeTemp(ch.File, ch.New, st.mode)
	if err != nil {
		return st, err
	}
	st.tmp = tmp
	return st, nil
}

// writeTemp writes data to a synced temporary file in file's directory and returns its name.
func writeTemp(file string, data []byte, mode fs.FileMode) (string, error) {
	dir := filepath.Dir(file)
	if err := os.MkdirAll(dir, 0o755); err != nil { //nolint:gosec // collection directories live in user repos and are normally world-readable
		return "", fmt.Errorf("creating %s: %w", dir, err)
	}
	tmp, err := os.CreateTemp(dir, ".flowi-*")
	if err != nil {
		return "", fmt.Errorf("creating temporary file for %s: %w", file, err)
	}
	if err := writeSyncClose(tmp, data, mode); err != nil {
		_ = os.Remove(tmp.Name()) // the write already failed; a leftover temp file is the only harm
		return "", fmt.Errorf("writing %s: %w", file, err)
	}
	return tmp.Name(), nil
}

// commit renames every temporary file over its target, and restores the targets already replaced when one fails.
func (s stagedChanges) commit() error {
	for i, st := range s {
		if err := os.Rename(st.tmp, st.file); err != nil {
			rollbackErr := s[:i].restore()
			return errors.Join(fmt.Errorf("replacing %s: %w", st.file, err), rollbackErr)
		}
		s[i].tmp = "" // renamed: nothing left to discard
	}
	for _, st := range s {
		syncDir(filepath.Dir(st.file))
	}
	return nil
}

// restore puts back what the replaced targets held before, newest first.
func (s stagedChanges) restore() error {
	var errs []error
	for i := len(s) - 1; i >= 0; i-- {
		st := s[i]
		if st.previous == nil {
			if err := os.Remove(st.file); err != nil && !errors.Is(err, fs.ErrNotExist) {
				errs = append(errs, fmt.Errorf("rolling back %s: %w", st.file, err))
			}
			continue
		}
		tmp, err := writeTemp(st.file, st.previous, st.mode)
		if err == nil {
			err = os.Rename(tmp, st.file)
		}
		if err != nil {
			errs = append(errs, fmt.Errorf("rolling back %s: %w", st.file, err))
		}
	}
	return errors.Join(errs...)
}

func (s stagedChanges) discard() {
	for _, st := range s {
		if st.tmp != "" {
			_ = os.Remove(st.tmp) // best effort: the content was never renamed into place
		}
	}
}

// syncDir makes the renames in dir durable. Not every platform can sync a directory, so a failure is ignored.
func syncDir(dir string) {
	d, err := os.Open(dir) //nolint:gosec // a directory of the collection being written
	if err != nil {
		return
	}
	_ = d.Sync()
	_ = d.Close()
}

func writeSyncClose(f *os.File, data []byte, mode fs.FileMode) error {
	_, writeErr := f.Write(data)
	var syncErr error
	if writeErr == nil {
		syncErr = f.Sync()
	}
	closeErr := f.Close()
	if err := errors.Join(writeErr, syncErr, closeErr); err != nil {
		return err
	}
	return os.Chmod(f.Name(), mode)
}

func fileBase(file string) string { return filepath.Base(file) }

// EncodeRequest is the canonical file content of r.
// A file that is stored with CRLF line endings keeps them.
func (s *Store) EncodeRequest(r model.Request) ([]byte, error) {
	data, err := s.codec.EncodeRequest(r)
	if err != nil {
		return nil, err
	}
	old, _ := s.source(r.File)
	return inLineEndingOf(old, data), nil
}

// EncodeEdit is the content of the file that keeps r's working copy (nil when r has none), and DecodeEdit reads it
// back: the edit, the label of the version it started from and the overlay it was made with.
func (s *Store) EncodeEdit(r model.Request) ([]byte, error) { return s.codec.EncodeEdit(r) }

// DecodeEdit reads a file EncodeEdit wrote.
func (s *Store) DecodeEdit(file string, data []byte) (*model.RequestVersion, string, string, diag.List) {
	return s.codec.DecodeEdit(file, data)
}

// DecodeEnvironment reads the content of an environment file.
func (s *Store) DecodeEnvironment(file string, data []byte) (model.Environment, diag.List) {
	return s.codec.DecodeEnvironment(file, data)
}

// EncodeEnvironment is the canonical file content of e. A name equal to
// the file stem is left out, as Load derives it.
func (s *Store) EncodeEnvironment(e model.Environment) ([]byte, error) {
	return s.codec.EncodeEnvironment(withoutDefaultName(e))
}

// HasComments reports whether file content has comments, which the
// canonical encoding does not keep.
func (s *Store) HasComments(data []byte) bool { return s.codec.HasComments(data) }

// EncodeFlow is the canonical file content of f: an Arazzo document whose
// steps name c's requests by operationId (see EncodeFlow in package arazzo).
func (s *Store) EncodeFlow(c model.Collection, f model.Flow) ([]byte, error) {
	data, _, err := arazzo.EncodeFlow(f, s.flowOptions(c, f.Path))
	if err != nil {
		return nil, err
	}
	old, _ := s.source(f.File)
	return inLineEndingOf(old, data), nil
}

// EncodeFlowBody is the flow's own data in canonical form: the text kept in
// the Arazzo file's x-flowi-flow, and what the editor's code view shows.
func (s *Store) EncodeFlowBody(f model.Flow) ([]byte, error) { return s.codec.EncodeFlow(f) }

// DecodeFlowBody reads the text EncodeFlowBody wrote; diagnostics are
// positioned in data.
func (s *Store) DecodeFlowBody(file, path string, data []byte) (model.Flow, diag.List) {
	return s.codec.DecodeFlow(file, path, data)
}

// DecodeFlowSnippet reads steps copied from a flow, as DecodeFlowBody does, but lets a request or flow reference have a
// path and no id (a portable copy); diagnostics are positioned in data.
func (s *Store) DecodeFlowSnippet(file, path string, data []byte) (model.Flow, diag.List) {
	return s.codec.DecodeFlowSnippet(file, path, data)
}

// DecodeBlueprint reads the text of a blueprint file; diagnostics are
// positioned in data.
func (s *Store) DecodeBlueprint(file, path string, data []byte) (model.Blueprint, diag.List) {
	return s.codec.DecodeBlueprint(file, path, data)
}

// EncodeBlueprint is the canonical file content of b.
func (s *Store) EncodeBlueprint(b model.Blueprint) ([]byte, error) { return s.codec.EncodeBlueprint(b) }

// EncodeAuth is the canonical file content of a named authentication.
func (s *Store) EncodeAuth(a model.NamedAuth) ([]byte, error) { return s.codec.EncodeAuth(a) }

// EncodeFolder is the canonical _folder.yaml for f.
func (s *Store) EncodeFolder(f model.Folder) ([]byte, error) { return s.codec.EncodeFolder(f) }

// EncodeOverlay encodes a flowi overlay as its file.
func (s *Store) EncodeOverlay(o model.Overlay) ([]byte, error) { return flowioverlay.Encode(o) }

// EncodeManifest encodes a collection's flowi.yaml.
func (s *Store) EncodeManifest(m model.Manifest) ([]byte, error) { return s.codec.EncodeManifest(m) }
