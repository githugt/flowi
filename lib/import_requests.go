// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"cmp"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/respdocs"
	"github.com/githugt/flowi/lib/model"
)

func (w *Workspace) planRequest(c model.Collection, req model.Request, schemas map[string]map[string]any, docs map[string]respdocs.Docs, ids map[model.ID]model.ID, files map[string][]byte, diags *diag.List) error {
	file, err := w.planRequestFile(c, req, ids, files, diags)
	if err != nil {
		return err
	}
	dir := strings.TrimSuffix(file, ".req.yaml") + ".schemas"
	for version, byStatus := range schemas {
		for status, schema := range byStatus {
			data, err := json.MarshalIndent(markOpenAPISchema(schema), "", "  ")
			if err != nil {
				return fmt.Errorf("encoding the %s %s schema of %s: %w", version, status, req.Path, err)
			}
			files[filepath.Join(dir, version+"-"+status+".json")] = append(data, '\n')
		}
	}
	if err := planResponseDocs(dir, docs, files); err != nil {
		return err
	}
	return planStaleSchemas(dir, files)
}

// planRequestFile plans requests/<path>.req.yaml and returns the file. A
// request replacing an existing file keeps its id (recorded in ids); a
// request without an id gets a fresh one. It also keeps the existing
// file's dirty-edit slot.
func (w *Workspace) planRequestFile(c model.Collection, req model.Request, ids map[model.ID]model.ID, files map[string][]byte, diags *diag.List) (string, error) {
	if detail := requestPathProblem(req.Path); detail != "" {
		return "", diagErr(diag.CodeWriteRequestPath, map[string]string{"path": req.Path, "detail": detail})
	}
	req.File = filepath.Join(c.Root, "requests", filepath.FromSlash(req.Path)+".req.yaml")
	if req.ID == "" {
		req.ID = w.newID()
	}
	if i := slices.IndexFunc(c.Requests, func(x model.Request) bool { return x.File == req.File }); i >= 0 && !sameRequest(c.Requests[i], req) {
		// A different request is already at this path (two operations that share a name, or one of yours): the import
		// goes beside it, not over it and not nowhere.
		was := req.Path
		req.Path = freeRequestPath(c, req.Path, files)
		req.File = filepath.Join(c.Root, "requests", filepath.FromSlash(req.Path)+".req.yaml")
		if diags != nil {
			*diags = append(*diags, diag.New(diag.CodeImportRenamed, diag.Location{File: req.File}, map[string]string{"path": was, "name": req.Path}))
		}
	}
	if i := slices.IndexFunc(c.Requests, func(x model.Request) bool { return x.File == req.File }); i >= 0 {
		ids[req.ID], req.ID = c.Requests[i].ID, c.Requests[i].ID
		req.Edit, req.EditBase, req.EditOverlay = c.Requests[i].Edit, c.Requests[i].EditBase, c.Requests[i].EditOverlay // the user's dirty edit survives a re-import
	}
	data, err := w.store.EncodeRequest(req)
	if err != nil {
		return "", fmt.Errorf("encoding %s: %w", req.File, err)
	}
	files[req.File] = data
	return req.File, nil
}

// sameRequest says whether an imported request is the one already at its path, as a re-import of the same document
// would meet it. An operation with an id is the same when the id is; one without is the same when it calls the same
// thing (method and URL, gRPC method, or protocol, server and channel). With nothing to tell them apart by, it is the
// same, so a re-import stays a re-import.
func sameRequest(have, got model.Request) bool {
	if have.Operation != "" || got.Operation != "" {
		return have.Operation == got.Operation
	}
	if len(have.Versions) == 0 || len(got.Versions) == 0 {
		return true
	}
	return requestTarget(have.Versions[0]) == requestTarget(got.Versions[0])
}

// requestTarget is what a request version calls, as one string; "" when it says nothing.
func requestTarget(v model.RequestVersion) string {
	switch {
	case v.Async != nil:
		return strings.Join([]string{"async", v.Async.Protocol, v.Async.Server, v.Async.Channel}, " ")
	case v.GRPC != nil:
		return strings.Join([]string{"grpc", v.GRPC.Server, v.GRPC.Method}, " ")
	case v.URL != "":
		return strings.ToUpper(v.Method) + " " + v.URL
	}
	return ""
}

// freeRequestPath is path with -2, -3 … after it until no request of the collection and no file already planned has it.
func freeRequestPath(c model.Collection, path string, files map[string][]byte) string {
	for n := 2; ; n++ {
		candidate := path + "-" + strconv.Itoa(n)
		file := filepath.Join(c.Root, "requests", filepath.FromSlash(candidate)+".req.yaml")
		taken := slices.ContainsFunc(c.Requests, func(x model.Request) bool { return x.File == file })
		if _, planned := files[file]; !taken && !planned {
			return candidate
		}
	}
}

// planStaleSchemas plans the removal of schema files in dir the import
// does not write: the document no longer has those responses, and a
// stale schema would keep judging consumers.
func planStaleSchemas(dir string, files map[string][]byte) error {
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading %s: %w", dir, err)
	}
	for _, e := range entries {
		file := filepath.Join(dir, e.Name())
		if _, planned := files[file]; !planned && !e.IsDir() && strings.HasSuffix(e.Name(), ".json") {
			files[file] = nil
		}
	}
	return nil
}

// planFlows encodes flows (Path relative to flows/), pointing their
// request and subflow refs at kept ids and keeping existing flows' ids.
func (w *Workspace) planFlows(c model.Collection, flows []model.Flow, ids map[model.ID]model.ID, files map[string][]byte) error {
	for i := range flows {
		if detail := requestPathProblem(flows[i].Path); detail != "" {
			return diagErr(diag.CodeWriteRequestPath, map[string]string{"path": flows[i].Path, "detail": detail})
		}
		flows[i].File = filepath.Join(c.Root, "flows", filepath.FromSlash(flows[i].Path)+flowSuffix)
		if flows[i].ID == "" {
			flows[i].ID = w.newID()
		}
		if j := slices.IndexFunc(c.Flows, func(x model.Flow) bool { return x.File == flows[i].File }); j >= 0 {
			ids[flows[i].ID], flows[i].ID = c.Flows[j].ID, c.Flows[j].ID
		}
	}
	for _, f := range flows {
		f.Nodes = keptRefs(f.Nodes, ids)
		data, err := w.store.EncodeFlow(c, f)
		if err != nil {
			return fmt.Errorf("encoding %s: %w", f.File, err)
		}
		files[f.File] = data
	}
	return nil
}

// keptRefs returns nodes with refs to re-imported entities moved to the
// ids those entities keep.
func keptRefs(nodes []model.Node, ids map[model.ID]model.ID) []model.Node {
	out := slices.Clone(nodes)
	for i, n := range out {
		if n.Request != nil {
			call := *n.Request
			call.Request.ID = cmp.Or(ids[call.Request.ID], call.Request.ID)
			out[i].Request = &call
		}
		if n.Subflow != nil {
			call := *n.Subflow
			call.Flow.ID = cmp.Or(ids[call.Flow.ID], call.Flow.ID)
			out[i].Subflow = &call
		}
	}
	return out
}
