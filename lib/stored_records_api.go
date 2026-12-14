// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"encoding/json"
	"os"
	"path/filepath"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/internal/names"
	"github.com/githugt/flowi/lib/model"
)

// maxStoredRecordBytes is the largest stored response Responses.Records reads. A bigger one is a download, not something
// to compare values with.
const maxStoredRecordBytes = 1 << 20

// Records reads every response the collection's requests have stored: the ones a send kept in the workspace data
// folder (by version and status) and the examples pinned next to the request files. Each is a whole record, so it holds
// the request as it was sent as well as what came back. A file that cannot be read is left out: stored responses are a
// cache nobody edits.
//
// The values in them can be secrets the server issued. They are for comparing in the program, and are not to be shown.
func (fa Responses) Records(collection model.ID) ([]engine.Record, error) {
	w := fa.w

	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return nil, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	var out []engine.Record
	read := func(file string, r model.Request) {
		if info, err := os.Stat(file); err != nil || info.Size() > maxStoredRecordBytes {
			return
		}
		data, err := os.ReadFile(file)
		if err != nil {
			return
		}
		var rec engine.Record
		if json.Unmarshal(data, &rec) != nil {
			return
		}
		if rec.RequestPath == "" {
			rec.RequestPath = r.Path
		}
		out = append(out, rec)
	}
	data := w.Collections().DataDir(c.Manifest.ID)
	for _, r := range c.Requests {
		versions, _ := os.ReadDir(filepath.Join(data, "responses", string(r.ID)))
		for _, v := range versions {
			if !v.IsDir() || !names.Valid(v.Name()) {
				continue
			}
			files, _ := os.ReadDir(filepath.Join(data, "responses", string(r.ID), v.Name()))
			for _, f := range files {
				if strings.HasSuffix(f.Name(), ".json") && !f.IsDir() {
					read(filepath.Join(data, "responses", string(r.ID), v.Name(), f.Name()), r)
				}
			}
		}
		examples, _ := os.ReadDir(strings.TrimSuffix(r.File, ".req.yaml") + ".examples")
		for _, f := range examples {
			if strings.HasSuffix(f.Name(), ".json") && !f.IsDir() && r.File != "" {
				read(filepath.Join(strings.TrimSuffix(r.File, ".req.yaml")+".examples", f.Name()), r)
			}
		}
	}
	return out, nil
}
