// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/k6gen"
	"github.com/githugt/flowi/lib/model"
)

// K6Export is a k6 script and what it leaves out.
type K6Export struct {
	// Script is the JavaScript for `k6 run`.
	Script string
	// Unsupported says, one line per gap, what is not in the script or is not written as it was: a step type k6 has no
	// counterpart for, a template with a function in it, an auth scheme. Each is also a comment in the script.
	Unsupported []string
	// EnvVars are the environment variables the script reads, sorted: give each to k6 with -e NAME=value. A secret
	// is SECRET_<name>; its value is never written into the script.
	EnvVars []string
}

// K6 writes flow t as a k6 load-test script: its request steps (URL, query, headers, body), the values they
// extract carried to the steps that read them, flow inputs and variables as environment variables, waits, and simple
// status checks. It is a handoff to k6, not a load mode: steps k6 cannot say simply become comments.
func (fa Exports) K6(t FlowTarget) (K6Export, error) {
	w := fa.w

	c, f, err := w.flowFor(t)
	if err != nil {
		return K6Export{}, err
	}
	return k6Result(k6gen.Generate(k6gen.Source{Title: "the flow " + f.Label(), Collection: c, Flow: &f})), nil
}

// K6Draft is K6 for a flow of collection that need not have a file, such as a list of requests put together to run.
// Every request it sends must be of that collection.
func (fa Exports) K6Draft(collection model.ID, draft model.Flow) (K6Export, error) {
	w := fa.w

	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return K6Export{}, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	return k6Result(k6gen.Generate(k6gen.Source{Title: "the run list " + draft.Label(), Collection: c, Flow: &draft})), nil
}

// K6Requests writes the requests under folder of the collection (or the one request whose path is folder) as a k6
// script that sends each once, in path order. A value an earlier request extracts is carried to a later request that
// reads a variable of that name. A folder with no request is FLW-REQ-001.
func (fa Exports) K6Requests(collection model.ID, folder string) (K6Export, error) {
	w := fa.w

	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return K6Export{}, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	folder = strings.Trim(folder, "/")
	var reqs []model.Request
	for _, r := range c.Requests {
		if folder == "" || r.Path == folder || strings.HasPrefix(r.Path, folder+"/") {
			reqs = append(reqs, r)
		}
	}
	if len(reqs) == 0 {
		return K6Export{}, diagErr(diag.CodeRequestNotFound, map[string]string{"ref": folder})
	}
	slices.SortFunc(reqs, func(a, b model.Request) int { return strings.Compare(a.Path, b.Path) })
	title := "the requests of " + c.Manifest.Name
	if folder != "" {
		title = "the requests under " + folder
	}
	return k6Result(k6gen.Generate(k6gen.Source{Title: title, Collection: c, Requests: reqs})), nil
}

func k6Result(r k6gen.Result) K6Export {
	return K6Export{Script: r.Script, Unsupported: r.Unsupported, EnvVars: r.EnvVars}
}
