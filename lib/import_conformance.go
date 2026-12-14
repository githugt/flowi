// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"maps"
	"path/filepath"
	"slices"

	"github.com/githugt/flowi/lib/internal/respdocs"
)

// markOpenAPISchema is a response schema of an imported description, marked as coming from it
// (x-flowi-source: openapi).
//
// Before: the import wrote the schema bare, so Flowi took it for one it had learned itself: a later response that
// differed widened it, and a run could never say a response broke the description.
func markOpenAPISchema(schema any) any {
	m, ok := schema.(map[string]any)
	if !ok {
		return schema // a boolean schema has nowhere to carry the mark
	}
	marked := maps.Clone(m)
	marked["x-flowi-source"] = string(SchemaOpenAPI)
	return marked
}

// planResponseDocs plans <version>-responses.json for each version the description documents the responses of.
func planResponseDocs(dir string, docs map[string]respdocs.Docs, files map[string][]byte) error {
	for _, version := range slices.Sorted(maps.Keys(docs)) {
		data, err := respdocs.Encode(docs[version])
		if err != nil {
			return err
		}
		files[filepath.Join(dir, respdocs.FileName(version))] = data
	}
	return nil
}
