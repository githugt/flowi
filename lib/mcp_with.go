// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"fmt"
	"maps"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/internal/notebook"
	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
)

// checkWith refuses a `with` value that the request does not read, or that would override what the environment says.
// The engine lets `with` win over an environment variable of the same name, so without this a model could send a request
// whose URL is {{base_url}} to any address by passing base_url, and the allowed environments would mean nothing.
func (m *mcpTools) checkWith(c model.Collection, r model.Request, version, env string, with map[string]string) *mcp.Failure {
	if len(with) == 0 {
		return nil
	}
	v := reachVersion(r)
	if i := slices.IndexFunc(r.Versions, func(rv model.RequestVersion) bool { return rv.Label == version }); version != "" && i >= 0 {
		v = r.Versions[i]
	}
	reads := map[string]bool{}
	var names []string
	for _, in := range analysis.RequestInputs(r.File, v) {
		if !reads[in.Name] {
			reads[in.Name] = true
			names = append(names, in.Name)
		}
	}
	fromEnv := map[string]bool{}
	for _, e := range m.dbgEnvChain(c, env) {
		for _, ev := range e.Vars {
			fromEnv[ev.Name] = true
		}
	}
	for _, key := range slices.Sorted(maps.Keys(with)) {
		switch {
		case fromEnv[key]:
			return mcp.Fail(mcp.CodeOutOfScope, "with.%s would replace the environment's own value of %s: values of the environment are the person's to change, not a call's", key, key).
				Suggesting(slices.DeleteFunc(slices.Clone(names), func(n string) bool { return fromEnv[n] })...)
		case !reads[key]:
			f := mcp.Fail(mcp.CodeInvalidArguments, "%s does not read %q, so it would be ignored (or used to change what the request sends); it reads: %s", r.Path, key, strings.Join(names, ", "))
			return f.Suggesting(mcp.Closest(key, names, 3)...)
		}
	}
	return nil
}

// checkBlockWith runs checkWith for the request blocks of a notebook that are about to run.
func (m *mcpTools) checkBlockWith(c model.Collection, cells []notebook.Cell, only []int, env string, cellOf map[int]int) *mcp.Failure {
	for _, cell := range cells {
		b := cell.Block
		if b == nil || b.Request == "" || (only != nil && !slices.Contains(only, b.Index)) {
			continue
		}
		target, f := m.request(c, b.Request)
		if f != nil {
			continue // the run reports a block that names no request, with its own wording
		}
		_, r, err := m.w.requestFor(target)
		if err != nil {
			continue
		}
		blockEnv := b.Env
		if blockEnv == "" {
			blockEnv = env
		}
		if f := m.checkWith(c, r, b.Version, blockEnv, b.With); f != nil {
			f.Message = fmt.Sprintf("cell %d: %s", cellOf[b.Index], f.Message)
			return f
		}
	}
	return nil
}
