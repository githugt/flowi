// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// WorkspaceConnections lists the connections of the workspace itself (workspace.yaml): the ones every collection can use.
func (fa Settings) WorkspaceConnections() []model.Connection {
	w := fa.w

	w.mu.RLock()
	defer w.mu.RUnlock()
	return slices.Clone(w.model.Connections)
}

// SetWorkspaceConnections replaces the connections of the workspace, written to workspace.yaml, and carries the change
// into the requests that use them (see model.Connection): a changed address is rewritten at the start of theirs, and a
// deleted connection leaves their address as it is. A connection that cannot be used (see model.Connection.Problem) or a
// name given twice is refused (FLW-CONN-001) and nothing is saved. A request file with comments is FLW-WRITE-001 unless
// o.DropComments, and nothing is saved either.
func (fa Settings) SetWorkspaceConnections(conns []model.Connection, o SaveOptions) error {
	w := fa.w

	if err := checkConnections(conns); err != nil {
		return err
	}
	w.mu.RLock()
	old := slices.Clone(w.model.Connections)
	cols := slices.Clone(w.collections)
	w.mu.RUnlock()
	// A collection's own connection of the same name hides the workspace's, so its requests are not the workspace's.
	edits := map[model.ID][]model.Request{}
	for _, c := range cols {
		shadowed := func(name string) bool {
			return slices.ContainsFunc(c.Manifest.Connections, func(x model.Connection) bool { return x.Name == name })
		}
		edits[c.Manifest.ID] = rebasedRequests(c, old, conns, shadowed)
	}
	if err := w.checkRewritable(cols, edits, o); err != nil {
		return err
	}
	w.mu.Lock()
	next := w.model
	next.Connections = slices.Clone(conns)
	err := w.saveModel(next)
	w.mu.Unlock()
	if err != nil {
		return err
	}
	return w.saveRebased(edits, o)
}

// SetCollectionConnections replaces the connections of a collection, written to its flowi.yaml, and carries the change
// into the requests of that collection that use them; refused as Settings.SetWorkspaceConnections refuses them.
func (fa Settings) SetCollectionConnections(collection model.ID, conns []model.Connection, o SaveOptions) error {
	w := fa.w

	if err := checkConnections(conns); err != nil {
		return err
	}
	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	edits := map[model.ID][]model.Request{collection: rebasedRequests(c, c.Manifest.Connections, conns, func(string) bool { return false })}
	if err := w.checkRewritable([]model.Collection{c}, edits, o); err != nil {
		return err
	}
	if err := w.writeManifestConnections(collection, conns, o); err != nil {
		return err
	}
	return w.saveRebased(edits, o)
}

func (w *Workspace) writeManifestConnections(collection model.ID, conns []model.Connection, o SaveOptions) error {
	defer w.lockCollection(collection)()
	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	man := c.Manifest
	man.Connections = slices.Clone(conns)
	data, err := w.store.EncodeManifest(man)
	if err != nil {
		return fmt.Errorf("encoding %s: %w", man.File, err)
	}
	return w.writeAndReloadLocked(collection, man.File, data, o)
}

// rebasedRequests are the requests of c with their connection notes brought up to date: for each connection that was
// (old) and is now (now) or is gone, the versions that carry its name are rebased (model.RequestVersion.Rebased). Only the
// requests that change are returned. skip names the connections whose requests are left alone.
func rebasedRequests(c model.Collection, old, now []model.Connection, skip func(name string) bool) []model.Request {
	var out []model.Request
	for _, r := range c.Requests {
		next, changed := r, false
		next.Versions = slices.Clone(r.Versions)
		rebase := func(v model.RequestVersion) model.RequestVersion {
			for _, oc := range old {
				if skip(oc.Name) {
					continue
				}
				var nc *model.Connection
				if i := slices.IndexFunc(now, func(x model.Connection) bool { return x.Name == oc.Name }); i >= 0 {
					nc = &now[i]
				}
				var did bool
				if v, did = v.Rebased(oc, nc); did {
					changed = true
				}
			}
			return v
		}
		for i := range next.Versions {
			next.Versions[i] = rebase(next.Versions[i])
		}
		if r.Edit != nil {
			e := rebase(*r.Edit)
			next.Edit = &e
		}
		if changed {
			out = append(out, next)
		}
	}
	return out
}

// checkRewritable refuses, before anything is written, a request file that has comments (rewriting it would drop them)
// unless o.DropComments says that is fine.
func (w *Workspace) checkRewritable(cols []model.Collection, edits map[model.ID][]model.Request, o SaveOptions) error {
	if o.DropComments {
		return nil
	}
	for _, c := range cols {
		for _, r := range edits[c.Manifest.ID] {
			data, err := os.ReadFile(r.File)
			if err != nil {
				return fmt.Errorf("reading %s: %w", r.File, err)
			}
			if w.store.HasComments(data) {
				return diag.List{diag.New(diag.CodeWriteDropsComments, diag.Location{File: r.File}, map[string]string{"file": filepath.Base(r.File)})}.Err()
			}
		}
	}
	return nil
}

// saveRebased writes the requests of rebasedRequests. The connections are already saved: a failure here leaves a request
// with its old address and a name that no longer fits, which is not linked and sends where its file says.
func (w *Workspace) saveRebased(edits map[model.ID][]model.Request, o SaveOptions) error {
	for collection, reqs := range edits {
		for _, r := range reqs {
			if err := w.Requests().Save(RequestTarget{Collection: collection, Request: r.ID}, r, o); err != nil {
				return fmt.Errorf("updating %s: %w", r.Path, err)
			}
		}
	}
	return nil
}

func checkConnections(conns []model.Connection) error {
	var problems diag.List
	seen := map[string]bool{}
	for _, c := range conns {
		if p := c.Problem(); p != "" {
			problems = append(problems, diag.New(diag.CodeConnInvalid, diag.Location{}, map[string]string{"name": c.Name, "detail": p}))
		} else if seen[c.Name] {
			problems = append(problems, diag.New(diag.CodeConnInvalid, diag.Location{}, map[string]string{"name": c.Name, "detail": "there is already a connection with this name"}))
		}
		seen[c.Name] = true
	}
	if len(problems) > 0 {
		return problems.Err()
	}
	return nil
}
