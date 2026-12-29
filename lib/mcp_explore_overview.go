// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"encoding/json"
	"path"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
)

// Limits of the overview: it is the first call of a session, so it stays small however large the collection is.
const (
	overviewFolders  = 10 // top-level folders listed
	overviewChildren = 4  // sub-folders listed under each
	overviewTags     = 10
)

type overviewCounts struct {
	Requests     int `json:"requests"`
	Flows        int `json:"flows"`
	Folders      int `json:"folders"`
	Notebooks    int `json:"notebooks"`
	Environments int `json:"environments"`
}

type overviewValidation struct {
	Errors   int `json:"errors"`
	Warnings int `json:"warnings"`
}

// overviewFolder is a folder with how many requests or flows are in it, those in its sub-folders included.
type overviewFolder struct {
	Kind  string           `json:"kind,omitempty"` // request or flow, on the top level only
	Path  string           `json:"path"`
	Items int              `json:"n"`
	Sub   []overviewFolder `json:"sub,omitempty"`
}

type overviewOut struct {
	Collection  string             `json:"collection"`
	Counts      overviewCounts     `json:"counts"`
	DefaultEnv  string             `json:"default_env,omitempty"`
	AllowedEnvs []string           `json:"allowed_envs"`
	Validation  overviewValidation `json:"validation"`
	Folders     []overviewFolder   `json:"folders,omitempty"`
	More        int                `json:"folders_omitted,omitempty"`
	Loose       map[string]int     `json:"top_level_items,omitempty"`
	Tags        []string           `json:"tags,omitempty"`
	TagsOmitted int                `json:"tags_omitted,omitempty"`
	Statuses    map[string]int     `json:"statuses,omitempty"`
	Broken      int                `json:"unreadable_files,omitempty"`
	Next        []string           `json:"next"`
}

func (m *mcpTools) overview(_ context.Context, raw json.RawMessage) (mcp.Result, error) {
	if f := decodeArgs(raw, &struct{}{}); f != nil {
		return mcp.Result{}, f
	}
	c, f := m.scope.pinned()
	if f != nil {
		return mcp.Result{}, f
	}
	def := m.scope.defaultEnv(c)
	out := overviewOut{
		Collection: c.Manifest.Name, DefaultEnv: def, AllowedEnvs: m.scope.allowedEnvs(c, def), Broken: len(c.Broken),
		Counts:     overviewCounts{Requests: len(c.Requests), Flows: len(c.Flows), Environments: len(m.scope.knownEnvs(c))},
		Validation: m.overviewValidation(c),
	}
	if out.AllowedEnvs == nil {
		out.AllowedEnvs = []string{}
	}
	if nb, err := m.w.Notebooks().List(c.Manifest.ID); err == nil {
		out.Counts.Notebooks = len(nb)
	}
	out.Counts.Folders = countFolders(c)
	out.Folders, out.More, out.Loose = overviewTree(c)
	out.Tags, out.TagsOmitted = overviewTagList(c)
	out.Statuses = overviewStatuses(c)
	out.Next = m.overviewNext(out)
	return m.result("overview of "+c.Manifest.Name, out)
}

// overviewValidation counts the problems in the pinned collection's own files, by severity.
func (m *mcpTools) overviewValidation(c model.Collection) overviewValidation {
	var v overviewValidation
	for _, d := range m.w.Maintenance().Validate() {
		if d.File == "" || !within(c.Root, d.File) {
			continue
		}
		switch d.Severity {
		case diag.SeverityError:
			v.Errors++
		case diag.SeverityWarning:
			v.Warnings++
		}
	}
	return v
}

// overviewNext names the tools to use next, only the ones that are on.
func (m *mcpTools) overviewNext(o overviewOut) []string {
	var next []string
	add := func(tool, hint string) {
		if m.has(tool) {
			next = append(next, tool+" "+hint)
		}
	}
	add("flowi_find", "{text} to search requests and flows")
	add("flowi_get", "{ref} to read one")
	add("flowi_history", "{ref} for recent runs and what failed")
	if o.Validation.Errors > 0 {
		add("flowi_validate", "to list the problems")
	}
	add("flowi_send", "{request} or flowi_run_flow {flow} to run")
	return next
}

// folderDirs is a request or flow path's folder dirs, outermost first: "a/b/c" is in "a" and "a/b".
func folderDirs(p string) []string {
	var dirs []string
	for d := path.Dir(p); d != "." && d != "/"; d = path.Dir(d) {
		dirs = append(dirs, d)
	}
	slices.Reverse(dirs)
	return dirs
}

// countFolders counts the folders of the requests and of the flows: those with a _folder.yaml, and those only a path
// implies.
func countFolders(c model.Collection) int {
	seen := map[string]bool{}
	for _, f := range c.Folders {
		seen[f.Dir] = true
	}
	for _, r := range c.Requests {
		for _, d := range folderDirs(r.Path) {
			seen["requests/"+d] = true
		}
	}
	for _, fl := range c.Flows {
		for _, d := range folderDirs(fl.Path) {
			seen["flows/"+d] = true
		}
	}
	delete(seen, "requests")
	delete(seen, "flows")
	return len(seen)
}

// overviewTree is the top-level folders of the requests and of the flows with their sub-folders, the biggest first and
// capped; items that sit in no folder are counted apart.
func overviewTree(c model.Collection) (folders []overviewFolder, omitted int, loose map[string]int) {
	loose = map[string]int{}
	var all []overviewFolder
	for _, set := range []struct {
		kind  string
		paths []string
	}{{exploreRequest, exploreRequestPaths(c)}, {exploreFlow, exploreFlowPaths(c)}} {
		tops := map[string]*overviewFolder{}
		subs := map[string]map[string]int{}
		for _, p := range set.paths {
			dirs := folderDirs(p)
			if len(dirs) == 0 {
				loose[set.kind+"s"]++
				continue
			}
			top := dirs[0]
			if tops[top] == nil {
				tops[top] = &overviewFolder{Kind: set.kind, Path: top}
				subs[top] = map[string]int{}
			}
			tops[top].Items++
			if len(dirs) > 1 {
				subs[top][dirs[1]]++
			}
		}
		for top, f := range tops {
			f.Sub = overviewSubs(subs[top])
			all = append(all, *f)
		}
	}
	slices.SortFunc(all, func(a, b overviewFolder) int {
		if a.Items != b.Items {
			return b.Items - a.Items
		}
		return strings.Compare(a.Kind+a.Path, b.Kind+b.Path)
	})
	if len(all) > overviewFolders {
		omitted, all = len(all)-overviewFolders, all[:overviewFolders]
	}
	if len(loose) == 0 {
		loose = nil
	}
	return all, omitted, loose
}

func overviewSubs(counts map[string]int) []overviewFolder {
	var subs []overviewFolder
	for p, n := range counts {
		subs = append(subs, overviewFolder{Path: p, Items: n})
	}
	slices.SortFunc(subs, func(a, b overviewFolder) int {
		if a.Items != b.Items {
			return b.Items - a.Items
		}
		return strings.Compare(a.Path, b.Path)
	})
	if len(subs) > overviewChildren {
		subs = subs[:overviewChildren]
	}
	return subs
}

func exploreRequestPaths(c model.Collection) []string {
	out := make([]string, len(c.Requests))
	for i, r := range c.Requests {
		out[i] = r.Path
	}
	return out
}

func exploreFlowPaths(c model.Collection) []string {
	out := make([]string, len(c.Flows))
	for i, f := range c.Flows {
		out[i] = f.Path
	}
	return out
}

// overviewTagList is the tags in use, the most used first, and how many were left out.
func overviewTagList(c model.Collection) (tags []string, omitted int) {
	use := c.TagsInUse()
	for i, u := range use {
		if i == overviewTags {
			return tags, len(use) - overviewTags
		}
		tags = append(tags, u.Tag)
	}
	return tags, 0
}

// overviewStatuses counts the requests and flows by the status they have, a folder's included.
func overviewStatuses(c model.Collection) map[string]int {
	out := map[string]int{}
	for _, r := range c.Requests {
		if s := c.RequestStatus(r).Name; s != "" {
			out[s]++
		}
	}
	for _, f := range c.Flows {
		if s := c.FlowStatus(f).Name; s != "" {
			out[s]++
		}
	}
	if len(out) == 0 {
		return nil
	}
	return out
}
