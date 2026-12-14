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
}

const maxCompiledSchemas = 256 // schema files kept compiled; past that the cache starts over

// get returns the compiled schema of file. ok is false when there is no usable one: no file, a file that is not a
// schema, or one that does not compile (such a schema checks nothing).
func (m *compiledSchemas) get(file string) (compiled *schemainfer.Compiled, ok bool) {
	stamp, found := stampOf(file)
	if !found {
		return nil, false
	}
	m.mu.Lock()
	e, hit := m.entries[file]
	m.mu.Unlock()
	if hit && e.stamp == stamp {
		return e.compiled, e.compiled != nil
	}
	// The stamp was taken before the read: a file changed in between has a newer stamp, so it is read again next time.
	compiled = compileFile(file)
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.entries == nil || len(m.entries) >= maxCompiledSchemas {
		m.entries = map[string]compiledSchema{}
	}
	m.entries[file] = compiledSchema{stamp: stamp, compiled: compiled}
	return compiled, compiled != nil
}

func compileFile(file string) *schemainfer.Compiled {
	data, err := os.ReadFile(file)
	if err != nil {
		return nil
	}
	var s schemainfer.Schema
	if json.Unmarshal(data, &s) != nil || s == nil {
		return nil
	}
	compiled, err := schemainfer.Compile(s)
	if err != nil {
		return nil
	}
	return compiled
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
