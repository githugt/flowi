// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/validate"
)

// FlowPreview is what a flow that has no file yet would be once Flows.New and Flows.Save wrote it: its text, the file it
// would go in, and what validation says about it.
type FlowPreview struct {
	// Path is the flow's path as it would be kept ("reach-get-order") and Name the name Flows.New would give it. Flows.Save
	// keeps the name f carries, so a caller that wants one sets it (the preview shows f as it is).
	Path, Name string
	// File is where it would be written, relative to the collection.
	File string
	// Text is the flow's own data and the Arazzo document, as Flows.Source shows them.
	Text FlowText
	// Problems are what validation reports for the flow's own file with the draft in the collection.
	Problems diag.List
}

// PreviewNew shows f, a flow that has no file yet, as Flows.New and Flows.Save would write it at path in collection,
// and checks it, without writing anything. The path follows the rules of Flows.New (FLW-WRITE-002, and a flow that exists
// already is refused the same way), so the caller learns before creating that the name is taken. The flow's id is made
// up for the preview: the one written is new again.
//
// Before: a flow built by a program could be seen only after it was created, so there was no way to show a person what
// would be written, or to say it had problems, before a file was made.
func (fa Flows) PreviewNew(collection model.ID, path string, f model.Flow) (FlowPreview, error) {
	w := fa.w

	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return FlowPreview{}, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	path, name := pathForName(path)
	if detail := requestPathProblem(path); detail != "" {
		return FlowPreview{}, diagErr(diag.CodeWriteRequestPath, map[string]string{"path": path, "detail": detail})
	}
	file := filepath.Join(c.Root, "flows", filepath.FromSlash(path)+flowSuffix)
	if _, err := os.Stat(file); err == nil {
		return FlowPreview{}, diagErr(diag.CodeWriteRequestPath, map[string]string{"path": path, "detail": "it already exists"})
	} else if !errors.Is(err, fs.ErrNotExist) {
		return FlowPreview{}, fmt.Errorf("checking %s: %w", file, err)
	}
	f.ID, f.Path, f.File = w.newID(), path, file
	body, err := w.store.EncodeFlowBody(f)
	if err != nil {
		return FlowPreview{}, fmt.Errorf("encoding %s: %w", path, err)
	}
	doc, err := w.store.EncodeFlow(c, f)
	if err != nil {
		return FlowPreview{}, fmt.Errorf("encoding %s: %w", file, err)
	}
	c.Flows = append(slices.Clone(c.Flows), f)
	w.mu.RLock()
	defer w.mu.RUnlock()
	all := validate.Validate(validate.Target{Collections: withCollection(w.collections, c), AllowDatasetWrites: w.allowDatasetWrites(), DatasetReadOnly: w.datasetReadOnly()})
	problems := w.positioned(slices.DeleteFunc(all, func(d diag.Diagnostic) bool { return d.File != file }))
	rel, relErr := filepath.Rel(c.Root, file)
	if relErr != nil {
		rel = file // a path outside the collection is not expected; the full one still says where
	}
	return FlowPreview{Path: path, Name: name, File: filepath.ToSlash(rel), Text: FlowText{Flow: string(body), File: string(doc)}, Problems: problems}, nil
}
