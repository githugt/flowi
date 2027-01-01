// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
)

// capturesFolder is where recorded messages are saved, inside the collection.
const capturesFolder = "captures"

// capturesListed is how many files of the captures folder the list reads: a folder with more is not a place for
// recordings.
const capturesListed = 500

// The states of a file a request reads.
const (
	fileFound   = "found"
	fileMissing = "missing"
	fileOutside = "outside" // not inside the collection, which Flowi refuses to read
)

// PageFile is one file (or folder) that requests of the collection read, and whether it is there.
type PageFile struct {
	Path     string   `json:"path"`
	Kind     string   `json:"kind"` // body, upload, proto, import, data or capture (a recording no request reads)
	State    string   `json:"state"`
	Requests []string `json:"requests"`
	// Capture says the file is a capture file (the CSV a recording is saved as), so its messages can be sent on.
	Capture bool `json:"capture"`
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
			state := fileStateOf(c.Root, path)
			out.Files = append(out.Files, PageFile{Path: path, Kind: kind, State: state, Requests: []string{}, Capture: kind == "data" && state == fileFound && isCapture(c.Root, path)})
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
	addCaptures(&out, c.Root)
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

// isCapture says whether the file at path, relative to root, is a capture file.
func isCapture(root, rel string) bool {
	return root != "" && flowi.IsCaptureFile(filepath.Join(root, filepath.Clean(filepath.FromSlash(rel))))
}

// addCaptures lists the capture files of the collection's captures folder that no request reads yet, so yesterday's
// recording can be sent again without a request having to name it.
func addCaptures(out *PageFiles, root string) {
	if root == "" {
		return
	}
	folder := filepath.Join(root, capturesFolder)
	known := map[string]bool{}
	for _, f := range out.Files {
		known[path.Clean(filepath.ToSlash(f.Path))] = true
	}
	listed := 0
	_ = filepath.WalkDir(folder, func(file string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.EqualFold(filepath.Ext(file), ".csv") {
			return nil
		}
		if listed++; listed > capturesListed {
			return fs.SkipAll
		}
		rel, err := filepath.Rel(root, file)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if !known[rel] && flowi.IsCaptureFile(file) {
			out.Files = append(out.Files, PageFile{Path: rel, Kind: "capture", State: fileFound, Requests: []string{}, Capture: true})
		}
		return nil
	})
}
