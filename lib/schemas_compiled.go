// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"encoding/json"
	"os"
	"sync"

	"github.com/githugt/flowi/lib/schemainfer"
)

// compiledSchemas keeps the stored schemas that checks use compiled, so a send does not read, decode and compile a
// schema file for each response it checks. Before: every send did, for the request body and the response alike.
//
// Like schemaMemo, an entry is good only while the file has the stamp it was made for; a schema edited, rewritten
// by an import or deleted is read and compiled again. Owned by the Workspace: nothing is shared between workspaces.
type compiledSchemas struct {
	mu      sync.Mutex
	entries map[string]compiledSchema // by schema file
}

type compiledSchema struct {
	stamp    fileStamp
	compiled *schemainfer.Compiled // nil: the file holds no usable schema, which is remembered too
	spec     bool                  // the schema came from an OpenAPI description or was written by hand, not learned
}

const maxCompiledSchemas = 256 // schema files kept compiled; past that the cache starts over

// get returns the compiled schema of file. ok is false when there is no usable one: no file, a file that is not a
// schema, or one that does not compile (such a schema checks nothing).
func (m *compiledSchemas) get(file string) (compiled *schemainfer.Compiled, ok bool) {
	e, ok := m.entry(file)
	return e.compiled, ok
}

// getSpec is get for a schema that a description or a person wrote: a schema Flowi learned from earlier responses
// says what was seen, not what is promised, so it is not found.
func (m *compiledSchemas) getSpec(file string) (compiled *schemainfer.Compiled, ok bool) {
	e, ok := m.entry(file)
	if !ok || !e.spec {
		return nil, false
	}
	return e.compiled, true
}

func (m *compiledSchemas) entry(file string) (compiledSchema, bool) {
	stamp, found := stampOf(file)
	if !found {
		return compiledSchema{}, false
	}
	m.mu.Lock()
	e, hit := m.entries[file]
	m.mu.Unlock()
	if hit && e.stamp == stamp {
		return e, e.compiled != nil
	}
	// The stamp was taken before the read: a file changed in between has a newer stamp, so it is read again next time.
	compiled, spec := compileFile(file)
	e = compiledSchema{stamp: stamp, compiled: compiled, spec: spec}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.entries == nil || len(m.entries) >= maxCompiledSchemas {
		m.entries = map[string]compiledSchema{}
	}
	m.entries[file] = e
	return e, compiled != nil
}

func compileFile(file string) (compiled *schemainfer.Compiled, spec bool) {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil, false
	}
	var s schemainfer.Schema
	if json.Unmarshal(data, &s) != nil || s == nil {
		return nil, false
	}
	compiled, err = schemainfer.Compile(s)
	if err != nil {
		return nil, false
	}
	src, _ := s["x-flowi-source"].(string)
	return compiled, SchemaSource(src) == SchemaOpenAPI || SchemaSource(src) == SchemaUser
}

// specSchemaFor is the compiled schema of the response with status of version of the request kept in requestFile,
// when a description or a person wrote it.
func (w *Workspace) specSchemaFor(requestFile, version string, status int) (*schemainfer.Compiled, bool) {
	file, err := schemaFile(requestFile, version, SchemaPart{Kind: "response", Status: status})
	if err != nil {
		return nil, false
	}
	return w.compiled.getSpec(file)
}

// compiledSchemaFor is the compiled stored schema of part of version of request t.
func (w *Workspace) compiledSchemaFor(t RequestTarget, version string, part SchemaPart) (*schemainfer.Compiled, bool) {
	_, r, err := w.requestFor(t)
	if err != nil {
		return nil, false
	}
	file, err := schemaFile(r.File, version, part)
	if err != nil {
		return nil, false
	}
	return w.compiled.get(file)
}
