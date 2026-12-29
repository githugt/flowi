// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/internal/names"
	"github.com/githugt/flowi/lib/internal/nodes"
)

// dataDirs are the directories nodes may write to.
func dataDirs() []string { return []string{"saved", "digests"} }

// WriteFile writes a save/digest file under the flow collection's data
// directory: <dir>/<flow-id>/<name>. Every segment of name must be a plain
// file name, so collection content can never write elsewhere.
func (rt *nodeRuntime) WriteFile(dir, name string, data []byte, appendTo bool) (string, error) {
	file, err := rt.dataFile(dir, name)
	if err != nil {
		return "", err
	}
	if err := writeData(file, data, appendTo); err != nil {
		return "", err
	}
	rt.r.addSaved([]string{file}, nil)
	return file, nil
}

// dataFile is the path of a file of the run's data directory: a checked directory, then the flow's id, then the name.
func (rt *nodeRuntime) dataFile(dir, name string) (string, error) {
	segments := strings.Split(name, "/")
	for _, s := range append([]string{dir}, segments...) {
		if !names.Valid(s) {
			return "", fmt.Errorf("%w: %q", nodes.ErrFileName, name)
		}
	}
	if !slices.Contains(dataDirs(), dir) {
		return "", fmt.Errorf("%w: directory %q", nodes.ErrFileName, dir)
	}
	flowID := "inline"
	if fl := rt.f.fs.flow; fl != nil {
		flowID = string(fl.ID)
	}
	parts := append([]string{rt.r.deps.DataDir(rt.f.fs.collection.Manifest.ID), dir, flowID}, segments...)
	return filepath.Join(parts...), nil
}

// ReadFile reads a file WriteFile wrote, under the same rules for names. A file that is not there yet is no data and no
// error: a step that resumes from one starts from the beginning.
func (rt *nodeRuntime) ReadFile(dir, name string) ([]byte, error) {
	file, err := rt.dataFile(dir, name)
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(file)
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	return data, err
}

func writeData(file string, data []byte, appendTo bool) error {
	if !appendTo {
		return writeFileAtomic(file, data, dataFileMode)
	}
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		return fmt.Errorf("creating %s: %w", filepath.Dir(file), err)
	}
	f, err := os.OpenFile(file, os.O_APPEND|os.O_CREATE|os.O_WRONLY, dataFileMode)
	if err != nil {
		return fmt.Errorf("opening %s: %w", file, err)
	}
	_, err = f.Write(data)
	if closeErr := f.Close(); err == nil {
		err = closeErr
	}
	if err != nil {
		return fmt.Errorf("appending to %s: %w", file, err)
	}
	return nil
}
