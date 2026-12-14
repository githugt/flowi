// SPDX-License-Identifier: Apache-2.0

package replay

import (
	"encoding/json"
	"hash/fnv"
	"maps"
	"net/url"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/examplefile"
)

// maxSchemaFile bounds a schema file the replayer will read.
const maxSchemaFile = 8 << 20

// synthesizedFor lists the answers the response schemas of a route can make where it has none of its own: one per
// status that has a schema file (<request>.schemas/<version>-<status>.json) and no response of that status in have.
// A 2xx schema is used only when have holds no 2xx at all, so an example or a saved response stays the default
// answer and the schema fills in only what nobody wrote. Their bodies are made per call (see synthesizeBody).
func synthesizedFor(r route, have []response) []response {
	if r.req.File == "" {
		return nil
	}
	dir := strings.TrimSuffix(r.req.File, ".req.yaml") + ".schemas"
	entries, err := os.ReadDir(dir) // sorted by name
	if err != nil {
		return nil // no schemas is the normal case
	}
	has2xx := slices.ContainsFunc(have, func(x response) bool { return x.status/100 == 2 })
	var out []response
	for _, e := range entries {
		status, ok := schemaStatus(e.Name(), r.ver.Label)
		if !ok || e.IsDir() || slices.ContainsFunc(have, func(x response) bool { return x.status == status }) ||
			(status/100 == 2 && has2xx) {
			continue
		}
		schema, ok := readSchemaFile(filepath.Join(dir, e.Name()))
		if !ok {
			continue
		}
		out = append(out, response{name: "synthesized-" + strconv.Itoa(status), source: SourceSynthesized, status: status,
			kind: bodyJSON, synth: schema})
	}
	return out
}

// schemaStatus reads "<label>-<status>.json" and says the status when the file is one of version label.
func schemaStatus(file, label string) (int, bool) {
	base, ok := strings.CutSuffix(file, ".json")
	cut := strings.LastIndex(base, "-")
	if !ok || cut < 0 || base[:cut] != label {
		return 0, false
	}
	status, err := strconv.Atoi(base[cut+1:])
	return status, err == nil && checkStatus(status) == nil
}

func readSchemaFile(file string) (map[string]any, bool) {
	info, err := os.Stat(file)
	if err != nil || !info.Mode().IsRegular() || info.Size() > maxSchemaFile {
		return nil, false
	}
	data, err := os.ReadFile(file) //nolint:gosec // inside the collection
	if err != nil {
		return nil, false
	}
	var s map[string]any
	d := json.NewDecoder(strings.NewReader(string(data)))
	d.UseNumber()
	if d.Decode(&s) != nil || s == nil {
		return nil, false
	}
	return s, true
}

// synthesizeBody makes the JSON body of a synthesized response from its schema. The same call (method, path
// parameters, query and body) always gets the same body, so a test that records the answer can compare it later.
func synthesizeBody(schema map[string]any, call examplefile.CallData) []byte {
	g := &generator{rng: newRNG(seedOf(call))}
	out, err := json.Marshal(g.value(normalizeSchema(schema), 0))
	if err != nil {
		return []byte("null") // a value made of plain JSON types always encodes
	}
	return out
}

// seedOf hashes what identifies a call.
func seedOf(call examplefile.CallData) uint64 {
	h := fnv.New64a()
	write := func(parts ...string) {
		for _, p := range parts {
			_, _ = h.Write([]byte(p)) // a hash never fails to write
			_, _ = h.Write([]byte{0})
		}
	}
	write(call.Method)
	for _, k := range slices.Sorted(maps.Keys(call.Path)) {
		write(k, call.Path[k])
	}
	write(url.Values(call.Query).Encode()) // Encode sorts the keys
	_, _ = h.Write(call.Raw)               // a hash never fails to write
	return h.Sum64()
}
