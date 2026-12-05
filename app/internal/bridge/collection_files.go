// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"os"
	"path/filepath"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/model"
)

// The states of a file a request reads.
const (
	fileFound   = "found"
	fileMissing = "missing"
	fileOutside = "outside" // not inside the collection, which Flowi refuses to read
)

// PageFile is one file (or folder) that requests of the collection read, and whether it is there.
type PageFile struct {
	Path     string   `json:"path"`
	Kind     string   `json:"kind"` // body, upload, proto, import or data
	State    string   `json:"state"`
	Requests []string `json:"requests"`
}

// PageFiles is what the requests read from disk. Unchecked counts the paths that are built from a variable, which
// cannot be known until the request is sent.
type PageFiles struct {
	Files     []PageFile `json:"files"`
	Unchecked int        `json:"unchecked"`
}

// filesOf lists the files the requests of a collection read, each once, with the requests that read it. A file that is
// not there, or that sits outside the collection (the engine refuses to read it), comes first.
//
// Before: the Uses tab proposed "reaches outside itself", but the engine already refuses a file outside the
// collection, so the useful question is whether the files the requests name are there.
func filesOf(c model.Collection) PageFiles {
	out := PageFiles{Files: []PageFile{}}
	at := map[string]int{}
	add := func(kind, path, request string) {
		if path == "" {
			return
		}
		if strings.Contains(path, "{{") {
			out.Unchecked++
			return
		}
		key := kind + "\x00" + path
		i, ok := at[key]
		if !ok {
			i = len(out.Files)
			at[key] = i
			out.Files = append(out.Files, PageFile{Path: path, Kind: kind, State: fileStateOf(c.Root, path), Requests: []string{}})
		}
		if !slices.Contains(out.Files[i].Requests, request) {
			out.Files[i].Requests = append(out.Files[i].Requests, request)
		}
	}
	for _, r := range c.Requests {
		for _, v := range r.Versions {
			add("body", v.Body.File, r.Path)
			for _, f := range v.Body.Multipart {
				if m, ok := f.Value.(map[string]any); ok {
					file, _ := m["file"].(string)
					add("upload", file, r.Path)
				}
			}
			if g := v.GRPC; g != nil {
				for _, p := range g.Proto {
					add("proto", p, r.Path)
				}
				for _, p := range g.Import {
					add("import", p, r.Path)
				}
				add("body", g.Body.File, r.Path)
			}
			if d := v.File; d != nil {
				add("data", d.Path, r.Path)
			}
		}
	}
	rank := map[string]int{fileMissing: 0, fileOutside: 1, fileFound: 2}
	slices.SortStableFunc(out.Files, func(a, b PageFile) int {
		if rank[a.State] != rank[b.State] {
			return rank[a.State] - rank[b.State]
		}
		return strings.Compare(a.Path, b.Path)
	})
	for i := range out.Files {
		slices.Sort(out.Files[i].Requests)
	}
	return out
}

// fileStateOf says whether a path named by a request is there, relative to the collection's folder. A collection with
// no folder on disk (one only in memory) has nothing to check, so its files count as found.
func fileStateOf(root, path string) string {
	if root == "" {
		return fileFound
	}
	// Before: "/etc/rows.csv" is not absolute on Windows (no drive), so it was looked for inside the folder and called
	// missing there; a rooted path or one with a drive letter is outside on every system.
	if filepath.IsAbs(path) || filepath.VolumeName(path) != "" || strings.HasPrefix(path, "/") || strings.HasPrefix(path, `\`) {
		return fileOutside
	}
	clean := filepath.Clean(filepath.FromSlash(path))
	if clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		return fileOutside
	}
	if _, err := os.Stat(filepath.Join(root, clean)); err != nil {
		return fileMissing
	}
	return fileFound
}
