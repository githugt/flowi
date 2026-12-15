// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/nodes"
	"github.com/githugt/flowi/lib/internal/sites"
	"github.com/githugt/flowi/lib/internal/yamlpath"
	"github.com/githugt/flowi/lib/model"
)

// checkConnections reports request steps that misuse a connection kept open:
// open and over together, close without over, listen without open, a request that is not an async
// request, and an over that no step of the same flow opens (a warning: a flow
// that calls this one may have opened it). A close step naming a connection no step of its flow opens is the
// same warning.
func checkConnections(ix *index, c model.Collection, all []sites.Located[model.Node]) diag.List {
	var out diag.List
	opened := openedByFlow(all)
	for _, n := range all {
		call := n.Value.Request
		if call == nil || (call.Open == "" && call.Over == "" && !call.Close && !call.Listen) {
			continue
		}
		at := func(key string) diag.Location { return diag.Location{File: n.File, Path: yamlpath.Key(n.Path, key)} }
		fail := func(key, detail string) {
			out = append(out, diag.New(diag.CodeAsyncConn, at(key), map[string]string{"detail": detail}))
		}
		switch {
		case call.Open != "" && call.Over != "":
			fail("over", "a step either opens a connection (open) or runs over one (over), not both")
		case call.Close && call.Over == "":
			fail("close", "close ends the connection that over names; this step has no over")
		case call.Listen && call.Open == "":
			fail("listen", "listen keeps a connection open and listening; this step has no open to name it")
		}
		if call.Open == nodes.CloseAll {
			fail("open", `"all" is what a close step uses for every connection, so no connection can be named that`)
		}
		if !requestIsAsync(ix, c, call) {
			fail(connectionKey(call), "only an async request (WebSocket, SSE, MQTT 5 or NATS) can be kept open between steps")
		}
		if call.Over != "" && !opened[n.File][call.Over] {
			out = append(out, diag.New(diag.CodeAsyncConnName, at("over"), map[string]string{"name": call.Over}))
		}
	}
	return append(out, closeProblems(all, opened)...)
}

// closeProblems warns of a close step that names a connection no step of its flow opens.
func closeProblems(all []sites.Located[model.Node], opened map[string]map[string]bool) diag.List {
	var out diag.List
	for _, n := range all {
		if n.Value.Type != "close" {
			continue
		}
		raw, _ := paramValue(n.Value, "connections")
		for _, name := range literalNames(raw) {
			if name != nodes.CloseAll && !opened[n.File][name] {
				out = append(out, diag.New(diag.CodeAsyncConnName, diag.Location{File: n.File, Path: yamlpath.Key(n.Path, "connections")}, map[string]string{"name": name}))
			}
		}
	}
	return out
}

func paramValue(n model.Node, key string) (any, bool) {
	for _, f := range n.Params {
		if f.Key == key {
			return f.Value, true
		}
	}
	return nil, false
}

// literalNames are the connection names a close step's value spells out: a string holds names separated by commas,
// a list one each. A name written as a template is left out, since only the run knows it.
func literalNames(raw any) []string {
	var parts []string
	switch v := raw.(type) {
	case string:
		parts = strings.Split(v, ",")
	case []any:
		for _, item := range v {
			if text, ok := item.(string); ok {
				parts = append(parts, strings.Split(text, ",")...)
			}
		}
	}
	var out []string
	for _, p := range parts {
		if name := strings.TrimSpace(p); name != "" && !strings.Contains(name, "{{") {
			out = append(out, name)
		}
	}
	return out
}

func connectionKey(call *model.RequestCall) string {
	if call.Over != "" {
		return "over"
	}
	if call.Open != "" {
		return "open"
	}
	return "close"
}

// openedByFlow lists, for each file, the connection names its steps open.
func openedByFlow(all []sites.Located[model.Node]) map[string]map[string]bool {
	out := map[string]map[string]bool{}
	for _, n := range all {
		if call := n.Value.Request; call != nil && call.Open != "" {
			if out[n.File] == nil {
				out[n.File] = map[string]bool{}
			}
			out[n.File][call.Open] = true
		}
	}
	return out
}

// requestIsAsync reports whether every version of the request a step calls
// is an async request; a request that cannot be found is left to checkRef.
func requestIsAsync(ix *index, from model.Collection, call *model.RequestCall) bool {
	target, code, _ := ix.targetCollection(from, call.Request.Collection)
	if code != "" {
		return true
	}
	r, ok := ix.requests[entityKey{target, call.Request.ID}]
	if !ok {
		return true
	}
	for _, v := range r.Versions {
		if v.Async == nil {
			return false
		}
	}
	return true
}
