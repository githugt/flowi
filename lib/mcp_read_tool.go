// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"encoding/json"

	"github.com/githugt/flowi/lib/mcp"
)

// readTool is flowi_read: it reads a part of a payload another tool kept under a handle. It is always on, because any tool
// may hand out a handle, and it is how a large response is read without filling the context.
func (m *mcpTools) readTool() mcp.Tool {
	return mcp.Tool{Name: "flowi_read", Title: "Read part of a large result", ReadOnly: true, Idempotent: true, Handler: m.read,
		InputSchema: mcpObj(map[string]any{
			"handle":  mcpStr("handle a tool returned (b_…)"),
			"path":    mcpStr("JSON Pointer (/items/0/id) or JSONPath ($.items[?@.ok==false].id), for JSON"),
			"offset":  mcpInt("first item or line"),
			"limit":   mcpInt("items or lines to return"),
			"grep":    mcpStr("keep lines containing this text, case-insensitive"),
			"context": mcpInt("lines around each grep match (default 0)"),
		}, "handle"),
		Description: "Read a part of a large result that another tool kept under a handle: a JSON path, a page of items or lines, or the lines matching a word. Answers within the output budget and says how to get the rest."}
}

func (m *mcpTools) read(_ context.Context, raw json.RawMessage) (mcp.Result, error) {
	var a struct {
		Handle, Path, Grep     string
		Offset, Limit, Context int
	}
	if f := decodeArgs(raw, &a); f != nil {
		return mcp.Result{}, f
	}
	blob, f := m.blobs.Get(a.Handle)
	if f != nil {
		return mcp.Result{}, f
	}
	s, f := blob.Read(mcp.ReadOptions{Path: a.Path, Offset: a.Offset, Limit: a.Limit, Grep: a.Grep, Context: a.Context}, m.max*3/4)
	if f != nil {
		return mcp.Result{}, f
	}
	data, err := json.Marshal(s)
	if err != nil {
		return mcp.Result{}, err
	}
	return mcp.Result{Text: m.mask.String(string(data))}, nil
}
