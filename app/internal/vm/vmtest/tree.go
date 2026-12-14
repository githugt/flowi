// SPDX-License-Identifier: AGPL-3.0-or-later

package vmtest

import (
	"fmt"
	"slices"
	"strconv"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// The calls of vm.TreeBackend, over the state in Backend.

// NewFolder records the call and adds the folder to the fake's collection.
func (f *Backend) NewFolder(collection model.ID, tree, path string) error {
	f.record("NewFolder " + tree + "/" + path)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	if f.NewErr != nil {
		return f.NewErr
	}
	for i := range f.Cols {
		if f.Cols[i].Manifest.ID == collection {
			f.Cols[i].Folders = append(f.Cols[i].Folders, model.Folder{Dir: tree + "/" + path})
		}
	}
	return nil
}

// SetFolderOrder records the call and keeps the order in the fake's folder.
func (f *Backend) SetFolderOrder(collection model.ID, tree, dir string, order []string, _ bool) error {
	f.record("SetFolderOrder " + strings.Trim(tree+"/"+dir, "/") + " " + strings.Join(order, ","))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	rel := strings.Trim(tree+"/"+dir, "/")
	for i := range f.Cols {
		if f.Cols[i].Manifest.ID != collection {
			continue
		}
		at := slices.IndexFunc(f.Cols[i].Folders, func(fo model.Folder) bool { return fo.Dir == rel })
		if at < 0 {
			f.Cols[i].Folders = append(f.Cols[i].Folders, model.Folder{Dir: rel})
			at = len(f.Cols[i].Folders) - 1
		}
		f.Cols[i].Folders[at].Order = slices.Clone(order)
	}
	return nil
}

// SetFlowLabels records the call and keeps the tags and status in the fake's flow.
func (f *Backend) SetFlowLabels(t flowi.FlowTarget, tags []string, status string, _ bool) error {
	f.record("SetFlowLabels " + string(t.Flow) + " " + strings.Join(tags, ",") + " " + status)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	for ci := range f.Cols {
		if f.Cols[ci].Manifest.ID != t.Collection {
			continue
		}
		if err := labelError(f.Cols[ci], status); err != nil {
			return err
		}
		for fi := range f.Cols[ci].Flows {
			if f.Cols[ci].Flows[fi].ID == t.Flow {
				f.Cols[ci].Flows[fi].Tags, f.Cols[ci].Flows[fi].Status = model.CleanTags(tags), status
			}
		}
	}
	return nil
}

// SetFolderLabels records the call and keeps the tags and status in the fake's folder, adding it when it is not there.
func (f *Backend) SetFolderLabels(collection model.ID, tree, dir string, tags []string, status string, _ bool) error {
	f.record("SetFolderLabels " + tree + "/" + dir + " " + strings.Join(tags, ",") + " " + status)
	f.Mu.Lock()
	defer f.Mu.Unlock()
	rel := tree + "/" + dir
	for i := range f.Cols {
		if f.Cols[i].Manifest.ID != collection {
			continue
		}
		if err := labelError(f.Cols[i], status); err != nil {
			return err
		}
		at := slices.IndexFunc(f.Cols[i].Folders, func(fo model.Folder) bool { return fo.Dir == rel })
		if at < 0 {
			f.Cols[i].Folders = append(f.Cols[i].Folders, model.Folder{Dir: rel})
			at = len(f.Cols[i].Folders) - 1
		}
		f.Cols[i].Folders[at].Tags, f.Cols[i].Folders[at].Status = model.CleanTags(tags), status
	}
	return nil
}

// SaveStatuses records the call and keeps the statuses in the fake's manifest, refusing what the library refuses.
func (f *Backend) SaveStatuses(collection model.ID, statuses []model.Status, _ bool) error {
	f.record("SaveStatuses " + strconv.Itoa(len(statuses)))
	f.Mu.Lock()
	defer f.Mu.Unlock()
	seen := map[string]bool{}
	for _, s := range statuses {
		err := model.CheckStatus(s)
		if err == nil && seen[s.Name] {
			err = fmt.Errorf("it is defined twice")
		}
		if err != nil {
			return diag.List{diag.New(diag.CodeStatusInvalid, diag.Location{}, map[string]string{"name": s.Name, "detail": err.Error()})}.Err()
		}
		seen[s.Name] = true
	}
	for i := range f.Cols {
		if f.Cols[i].Manifest.ID == collection {
			f.Cols[i].Manifest.Statuses = slices.Clone(statuses)
		}
	}
	return nil
}

// MoveFolder records the call.
func (f *Backend) MoveFolder(_ model.ID, tree, from, to string) error {
	f.record("MoveFolder " + tree + "/" + from + " -> " + to)
	return f.NewErr
}

// DeleteFolderToTrash records the call and keeps a trash item for the folder, as the real backend does.
func (f *Backend) DeleteFolderToTrash(c model.ID, tree, path string) (flowi.TrashedItem, error) {
	f.record("DeleteFolderToTrash " + tree + "/" + path)
	if f.NewErr != nil {
		return flowi.TrashedItem{}, f.NewErr
	}
	item := flowi.TrashedItem{ID: "trash-folder-" + tree + "-" + path, Kind: flowi.TrashFolder, Name: path, Path: path, Tree: tree, Collection: c}
	f.Mu.Lock()
	defer f.Mu.Unlock()
	f.Trash = append(f.Trash, item)
	return item, nil
}
