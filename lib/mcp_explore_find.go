// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"encoding/json"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
)

// Ranks of a match, best first: the model reads the top of the list, so the path comes before the name before the URL.
const (
	rankPathExact = iota
	rankPathPrefix
	rankName
	rankPath
	rankOperation
	rankURL
	rankNone
)

// findItem is one result of flowi_find, as compact as a line can be.
type findItem struct {
	Kind     string   `json:"kind"`
	Path     string   `json:"path,omitempty"`
	Name     string   `json:"name,omitempty"`
	Method   string   `json:"method,omitempty"`
	URL      string   `json:"url,omitempty"`
	Versions int      `json:"versions,omitempty"`
	Tags     []string `json:"tags,omitempty"`
	Status   string   `json:"status,omitempty"`
	Count    int      `json:"count,omitempty"` // items in a folder, blocks in a notebook
	Allowed  *bool    `json:"allowed,omitempty"`
}

// candidate is an item with the text it can be found by and what a filter looks at.
type candidate struct {
	item      findItem
	path      string
	name      string
	url       string
	operation string
	methods   []string
	tags      []string
	status    string
	// typed says the item can carry tags, a status and a method: environments and notebooks cannot, so a filter on them
	// leaves them out.
	typed bool
}

type findArgs struct {
	Kind, Text, Tag, Status, Method, Cursor string
	Limit                                   int
}

func (m *mcpTools) find(_ context.Context, raw json.RawMessage) (mcp.Result, error) {
	var a findArgs
	if f := decodeArgs(raw, &a); f != nil {
		return mcp.Result{}, f
	}
	c, f := m.scope.pinned()
	if f != nil {
		return mcp.Result{}, f
	}
	all := m.candidates(c, a.Kind)
	hits := matching(all, a)
	if len(hits) == 0 && a.Cursor == "" {
		return mcp.Result{}, m.nothingFound(c, all, a)
	}
	from, to, next, f := page(len(hits), exploreLimit(a.Limit), a.Cursor)
	if f != nil {
		return mcp.Result{}, f
	}
	items := make([]findItem, 0, to-from)
	for _, h := range hits[from:to] {
		items = append(items, h.item)
	}
	out := map[string]any{"items": items}
	nextPage(out, "flowi_find", len(hits), to, next)
	return m.result("search of "+c.Manifest.Name, out)
}

// candidates are the things of the pinned collection the search may return, of the kind asked for (any when empty).
func (m *mcpTools) candidates(c model.Collection, kind string) []candidate {
	var out []candidate
	if kind == "" || kind == exploreRequest {
		out = append(out, requestCandidates(c)...)
	}
	if kind == "" || kind == exploreFlow {
		out = append(out, flowCandidates(c)...)
	}
	if kind == "" || kind == exploreNotebook {
		out = append(out, m.notebookCandidates(c)...)
	}
	if kind == "" || kind == exploreFolder {
		out = append(out, folderCandidates(c)...)
	}
	if kind == "" || kind == exploreEnvironment {
		out = append(out, m.environmentCandidates(c)...)
	}
	return out
}

func requestCandidates(c model.Collection) []candidate {
	out := make([]candidate, 0, len(c.Requests))
	for _, r := range c.Requests {
		v := exploreVersion(r)
		method, target := requestEndpoint(v)
		cd := candidate{path: r.Path, name: r.Name, url: target, operation: r.Operation, typed: true,
			tags: c.RequestTags(r), status: c.RequestStatus(r).Name}
		for _, ver := range r.Versions {
			vm, _ := requestEndpoint(ver)
			cd.methods = append(cd.methods, strings.ToUpper(vm))
		}
		cd.item = findItem{Kind: exploreRequest, Path: r.Path, Name: shownName(r.Name, r.Path), Method: method, URL: exploreClipText(target, 140),
			Tags: cd.tags, Status: cd.status}
		if len(r.Versions) > 1 {
			cd.item.Versions = len(r.Versions)
		}
		out = append(out, cd)
	}
	return out
}

func flowCandidates(c model.Collection) []candidate {
	out := make([]candidate, 0, len(c.Flows))
	for _, f := range c.Flows {
		cd := candidate{path: f.Path, name: f.Name, typed: true, tags: c.FlowTags(f), status: c.FlowStatus(f).Name}
		cd.item = findItem{Kind: exploreFlow, Path: f.Path, Name: shownName(f.Name, f.Path), Tags: cd.tags, Status: cd.status}
		out = append(out, cd)
	}
	return out
}

func (m *mcpTools) notebookCandidates(c model.Collection) []candidate {
	list, err := m.w.Notebooks().List(c.Manifest.ID)
	if err != nil {
		return nil
	}
	out := make([]candidate, 0, len(list))
	for _, n := range list {
		out = append(out, candidate{path: n.Name, name: n.Name, item: findItem{Kind: exploreNotebook, Path: n.Name, Count: n.Blocks}})
	}
	return out
}

// folderCandidates are the folders of the requests and of the flows, with how many items each holds (sub-folders
// included). Their path says which they are: "requests/auth", as a _folder.yaml's is.
func folderCandidates(c model.Collection) []candidate {
	counts := map[string]int{}
	for _, f := range c.Folders {
		counts[f.Dir] += 0
	}
	for _, r := range c.Requests {
		for _, d := range folderDirs(r.Path) {
			counts["requests/"+d]++
		}
	}
	for _, f := range c.Flows {
		for _, d := range folderDirs(f.Path) {
			counts["flows/"+d]++
		}
	}
	delete(counts, "requests")
	delete(counts, "flows")
	out := make([]candidate, 0, len(counts))
	for dir, n := range counts {
		tags, status := c.FolderTags(dir), c.FolderStatus(dir).Name
		out = append(out, candidate{path: dir, name: dir, typed: true, tags: tags, status: status,
			item: findItem{Kind: exploreFolder, Path: dir, Count: n, Tags: tags, Status: status}})
	}
	return out
}

// environmentCandidates are the environments the collection knows, by name. The allowed ones are the only ones a send or
// a run may use: the others say so.
func (m *mcpTools) environmentCandidates(c model.Collection) []candidate {
	allowed := m.scope.allowedEnvs(c, m.scope.defaultEnv(c))
	var out []candidate
	for _, name := range m.scope.knownEnvs(c) {
		item := findItem{Kind: exploreEnvironment, Name: name}
		if !slices.Contains(allowed, name) {
			no := false
			item.Allowed = &no
		}
		out = append(out, candidate{path: name, name: name, item: item})
	}
	return out
}

// shownName is the name an item shows, none when it only repeats the path.
func shownName(name, path string) string {
	if name == path {
		return ""
	}
	return name
}

// matching filters candidates by the arguments, and orders what is left: the best match first, then by kind and path.
func matching(all []candidate, a findArgs) []candidate {
	words := strings.Fields(strings.ToLower(a.Text))
	filtered := a.Tag != "" || a.Status != "" || a.Method != ""
	type ranked struct {
		c    candidate
		rank int
	}
	var hits []ranked
	for _, cd := range all {
		if filtered && !cd.typed {
			continue
		}
		if a.Tag != "" && !slices.ContainsFunc(cd.tags, func(t string) bool { return strings.EqualFold(t, a.Tag) }) {
			continue
		}
		if a.Status != "" && !strings.EqualFold(cd.status, a.Status) {
			continue
		}
		if a.Method != "" && !slices.Contains(cd.methods, strings.ToUpper(a.Method)) {
			continue
		}
		rank := rankOf(cd, words)
		if rank == rankNone {
			continue
		}
		hits = append(hits, ranked{cd, rank})
	}
	slices.SortStableFunc(hits, func(x, y ranked) int {
		if x.rank != y.rank {
			return x.rank - y.rank
		}
		if kx, ky := kindOrder(x.c.item.Kind), kindOrder(y.c.item.Kind); kx != ky {
			return kx - ky
		}
		return strings.Compare(x.c.path, y.c.path)
	})
	out := make([]candidate, len(hits))
	for i, h := range hits {
		out[i] = h.c
	}
	return out
}

func kindOrder(kind string) int {
	return slices.Index([]string{exploreRequest, exploreFlow, exploreNotebook, exploreFolder, exploreEnvironment}, kind)
}

// rankOf is how well the words match a candidate: the worst of the best match of each word, so that "auth login" finds
// auth/login with a path match. No words match everything equally.
func rankOf(cd candidate, words []string) int {
	worst := rankPathExact
	for _, w := range words {
		best := wordRank(cd, w)
		if best == rankNone {
			return rankNone
		}
		worst = max(worst, best)
	}
	return worst
}

func wordRank(cd candidate, w string) int {
	path, name := strings.ToLower(cd.path), strings.ToLower(cd.name)
	switch {
	case path == w:
		return rankPathExact
	case strings.HasPrefix(path, w) || strings.HasSuffix(path, "/"+w) || strings.HasPrefix(path[strings.LastIndexByte(path, '/')+1:], w):
		return rankPathPrefix
	case strings.Contains(name, w):
		return rankName
	case strings.Contains(path, w):
		return rankPath
	case cd.operation != "" && strings.Contains(strings.ToLower(cd.operation), w):
		return rankOperation
	case strings.Contains(strings.ToLower(cd.url), w):
		return rankURL
	}
	return rankNone
}

// nothingFound is what an empty search answers: the names closest to the text, and the facets that do exist, so the next
// call can be right.
func (m *mcpTools) nothingFound(c model.Collection, all []candidate, a findArgs) *mcp.Failure {
	var labels []string
	byLabel := map[string]string{}
	for _, cd := range all {
		for _, l := range []string{cd.path, cd.name} {
			if _, dup := byLabel[l]; l != "" && !dup {
				byLabel[l] = cd.path
				labels = append(labels, l)
			}
		}
	}
	var near []string
	for _, l := range mcp.Closest(strings.TrimSpace(a.Text), labels, 5) {
		if p := byLabel[l]; !slices.Contains(near, p) {
			near = append(near, p)
		}
	}
	facets := m.facets(c)
	f := mcp.Fail(mcp.CodeNotFound, "nothing in %s matches %s; what exists: %s", c.Manifest.Name, describeSearch(a), describeFacets(facets)).Suggesting(near...)
	f = f.With("facets", facets)
	f = m.next(f, "flowi_overview", map[string]any{}, "folders, tags and statuses that exist")
	if a.Text != "" && (a.Tag != "" || a.Status != "" || a.Method != "" || a.Kind != "") {
		f = m.next(f, "flowi_find", map[string]any{"text": a.Text}, "the same words without the filters")
	}
	return f
}

func describeSearch(a findArgs) string {
	var parts []string
	if a.Text != "" {
		parts = append(parts, "text "+quoteWord(a.Text))
	}
	for _, kv := range [][2]string{{"kind", a.Kind}, {"tag", a.Tag}, {"status", a.Status}, {"method", a.Method}} {
		if kv[1] != "" {
			parts = append(parts, kv[0]+" "+quoteWord(kv[1]))
		}
	}
	if len(parts) == 0 {
		return "anything"
	}
	return strings.Join(parts, ", ")
}

func quoteWord(s string) string { return `"` + s + `"` }

// facets are the values a filter of flowi_find can take in this collection.
func (m *mcpTools) facets(c model.Collection) map[string]any {
	methods := map[string]bool{}
	for _, r := range c.Requests {
		for _, v := range r.Versions {
			method, _ := requestEndpoint(v)
			if method != "" {
				methods[strings.ToUpper(method)] = true
			}
		}
	}
	tags, _ := overviewTagList(c)
	out := map[string]any{"kinds": []string{exploreRequest, exploreFlow, exploreEnvironment, exploreFolder, exploreNotebook}}
	if len(tags) > 0 {
		out["tags"] = tags
	}
	if s := overviewStatuses(c); len(s) > 0 {
		names := make([]string, 0, len(s))
		for n := range s {
			names = append(names, n)
		}
		slices.Sort(names)
		out["statuses"] = names
	}
	if len(methods) > 0 {
		list := make([]string, 0, len(methods))
		for mth := range methods {
			list = append(list, mth)
		}
		slices.Sort(list)
		out["methods"] = list
	}
	return out
}

// describeFacets words the facets as one line: "tags smoke, auth; statuses review; methods GET, POST".
func describeFacets(facets map[string]any) string {
	var parts []string
	for _, k := range []string{"kinds", "tags", "statuses", "methods"} {
		if list, ok := facets[k].([]string); ok && len(list) > 0 {
			parts = append(parts, k+" "+strings.Join(list, ", "))
		}
	}
	return strings.Join(parts, "; ")
}
