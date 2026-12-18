// SPDX-License-Identifier: Apache-2.0

package engine

import (
	"path"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// Hook levels, outermost first.
const (
	levelCollection = "collection"
	levelFolder     = "folder"
	levelRequest    = "request"
	levelVersion    = "version"
)

// HookRef is one hook step and where it was declared.
type HookRef struct {
	Level string // collection | folder | request | version
	// File is the file the step is written in: the collection's flowi.yaml, a folder's _folder.yaml or the request's own file.
	File string
	Step model.HookStep
}

// Label names the step for events and logs: the hook flow's path, or
// "inline".
func (h HookRef) Label() string {
	if h.Step.Flow != nil {
		return h.Step.Flow.Path
	}
	return "inline"
}

// HookChain is every hook step for one request version, in run order:
// Pre outermost first (collection → folders → request → version), Post
// the exact reverse, and Message (run for each message a message request
// keeps) outermost first like Pre.
type HookChain struct {
	Pre, Post, Message []HookRef
}

// ChainFor collects the hooks that apply to version v of request r in
// collection c. Folder hooks come from every _folder.yaml on the way down
// to the request's folder.
func ChainFor(c model.Collection, r model.Request, v model.RequestVersion) HookChain {
	levels := []levelHooks{{levelCollection, c.Manifest.File, c.Manifest.Hooks}}
	for _, f := range ancestorFolders(c.Folders, r) {
		levels = append(levels, levelHooks{levelFolder, f.File, f.Hooks})
	}
	levels = append(levels, levelHooks{levelRequest, r.File, r.Hooks}, levelHooks{levelVersion, r.File, v.Hooks})

	var chain HookChain
	for _, l := range levels {
		chain.Pre = append(chain.Pre, refs(l, l.hooks.Pre)...)
		chain.Message = append(chain.Message, refs(l, l.hooks.Message)...)
	}
	for _, l := range slices.Backward(levels) {
		chain.Post = append(chain.Post, refs(l, l.hooks.Post)...)
	}
	return chain
}

type levelHooks struct {
	level string
	file  string
	hooks model.Hooks
}

func refs(l levelHooks, steps []model.HookStep) []HookRef {
	out := make([]HookRef, len(steps))
	for i, s := range steps {
		out[i] = HookRef{Level: l.level, File: l.file, Step: s}
	}
	return out
}

// ancestorFolders returns the folders containing the request, outermost
// first. Folder dirs are collection-relative ("requests/auth"); request
// paths are relative to requests/ ("auth/login").
func ancestorFolders(folders []model.Folder, r model.Request) []model.Folder {
	dir := path.Join("requests", path.Dir(r.Path))
	var out []model.Folder
	for _, f := range folders {
		if dir == f.Dir || strings.HasPrefix(dir, f.Dir+"/") {
			out = append(out, f)
		}
	}
	slices.SortFunc(out, func(a, b model.Folder) int { return len(a.Dir) - len(b.Dir) })
	return out
}

// Filter applies a node's or send's hook control: all (default), none, or
// skip pre and/or post.
func (c HookChain) Filter(ctl model.HookControl) HookChain {
	if ctl.Mode == "none" {
		return HookChain{}
	}
	out := c
	if slices.Contains(ctl.Skip, "pre") {
		out.Pre = nil
	}
	if slices.Contains(ctl.Skip, "post") {
		out.Post = nil
	}
	if slices.Contains(ctl.Skip, "message") {
		out.Message = nil
	}
	return out
}

// hookKey identifies the hook flow a flow scope runs; an inline step has none ("") and is only bounded by
// hooks.max_depth.
func hookKey(fs *flowScope) string {
	if fs.flow == nil {
		return ""
	}
	return string(fs.flow.ID)
}

// without drops the hook flows that are already running above, which would only run themselves again.
func (c HookChain) without(active []string) HookChain {
	if len(active) == 0 {
		return c
	}
	keep := func(refs []HookRef) []HookRef {
		return slices.DeleteFunc(slices.Clone(refs), func(h HookRef) bool {
			return h.Step.Flow != nil && slices.Contains(active, string(h.Step.Flow.ID))
		})
	}
	return HookChain{Pre: keep(c.Pre), Post: keep(c.Post), Message: keep(c.Message)}
}

// activeWith is active and the hook flow key, when there is one.
func activeWith(active []string, key string) []string {
	if key == "" {
		return active
	}
	return append(slices.Clone(active), key)
}
