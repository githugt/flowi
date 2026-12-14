// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"os"
	"sync"
	"time"
)

// schemaMemo remembers which body shapes were already taken into a stored schema file, so a send whose response has
// a shape the schema already holds does not infer and merge it again. Each send of a big response did that, and it
// was a fifth of what the send allocated.
//
// An entry is good only while the file is the one it was made for: a schema edited by hand, rewritten by a spec
// import or deleted has another stamp, and everything learned for it is forgotten.
type schemaMemo struct {
	mu   sync.Mutex
	seen map[string]schemaShapes // by schema file
}

type schemaShapes struct {
	stamp  fileStamp
	shapes map[uint64]struct{}
}

type fileStamp struct {
	size int64
	mod  time.Time
}

const (
	maxMemoFiles  = 512 // schema files remembered
	maxMemoShapes = 16  // shapes per file; a body of many shapes is learned again rather than kept
)

func stampOf(file string) (fileStamp, bool) {
	info, err := os.Stat(file)
	if err != nil {
		return fileStamp{}, false
	}
	return fileStamp{info.Size(), info.ModTime()}, true
}

// has says the schema file, as it is now, already took in a body of this shape.
func (m *schemaMemo) has(file string, shape uint64) bool {
	stamp, ok := stampOf(file)
	if !ok {
		return false
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	e, found := m.seen[file]
	if !found || e.stamp != stamp {
		return false
	}
	_, known := e.shapes[shape]
	return known
}

// add notes that the schema file, as it is now (after learning), holds this shape.
func (m *schemaMemo) add(file string, shape uint64) {
	stamp, ok := stampOf(file)
	if !ok {
		return
	}
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.seen == nil || len(m.seen) >= maxMemoFiles {
		m.seen = map[string]schemaShapes{}
	}
	e := m.seen[file]
	if e.stamp != stamp || e.shapes == nil || len(e.shapes) >= maxMemoShapes {
		e = schemaShapes{stamp: stamp, shapes: map[uint64]struct{}{}}
	}
	e.shapes[shape] = struct{}{}
	m.seen[file] = e
}
