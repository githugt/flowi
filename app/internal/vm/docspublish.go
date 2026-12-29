// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"errors"
	"fmt"
	"path/filepath"
	"slices"
	"sort"
	"strings"
)

// DocsFolderDefault is the folder a site is offered for: inside the collection, so it is committed with it or ignored
// with it, as the team likes.
const DocsFolderDefault = "docs-site"

// DocsFilesShown is how many pages of one folder of the site the list names; the rest are counted. A collection of a
// thousand requests must not make a list a thousand rows long.
const DocsFilesShown = 200

// DocsTarget is what is on disk where a site would be written.
type DocsTarget struct {
	Exists bool
	IsDir  bool
	// Entries is how many files and folders the folder holds.
	Entries int
	// Has says which of the site's pages are already there (by their slash-separated path): those are replaced.
	Has map[string]bool
}

// DocsPlace is the folder a person asked for, resolved against the collection's own folder.
type DocsPlace struct {
	// Dir is the absolute folder the site would be written to.
	Dir string
	// Inside says the folder is within the collection's folder.
	Inside bool
	// Root says it is the collection's folder itself.
	Root bool
}

// DocsPlaceOf resolves the folder the person typed: empty means the default, a relative path is inside the collection's
// folder, an absolute one is where it says. It reads no disk.
func DocsPlaceOf(root, typed string) (DocsPlace, error) {
	typed = strings.TrimSpace(typed)
	if typed == "" {
		typed = DocsFolderDefault
	}
	dir := typed
	if !filepath.IsAbs(dir) {
		if root == "" {
			return DocsPlace{}, errors.New("this collection has no folder to write a relative path in: type the whole path of a folder")
		}
		dir = filepath.Join(root, dir)
	}
	dir = filepath.Clean(dir)
	if root == "" {
		return DocsPlace{Dir: dir}, nil
	}
	rel, err := filepath.Rel(filepath.Clean(root), dir)
	if err != nil {
		return DocsPlace{Dir: dir}, nil //nolint:nilerr // a path that has no relation to the root is outside it
	}
	return DocsPlace{Dir: dir, Inside: rel == "." || (rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))), Root: rel == "."}, nil
}

// DocsRefusal says why the site cannot be written to the place, "" when it can. Writing replaces the pages of the same
// path and leaves every other file alone, so what is refused is the folder where that would be a surprise: a file, the
// collection's own folder (its requests/ and notebooks/ folders hold the collection), and a folder outside the
// collection that holds other things and no site of ours.
func DocsRefusal(p DocsPlace, t DocsTarget) string {
	switch {
	case p.Root:
		return "That is the collection's own folder. Choose a folder inside it, such as " + DocsFolderDefault + "."
	case t.Exists && !t.IsDir:
		return "That is a file, not a folder."
	case !p.Inside && t.Exists && t.Entries > 0 && !t.Has["index.html"]:
		return "That folder is outside the collection and not empty. Choose an empty folder or one in the collection."
	}
	return ""
}

// DocsGroup is a folder of the site, or the pages at its top, as the list shows them.
type DocsGroup struct {
	// Name is the folder with a trailing slash; "" for the pages at the top.
	Name string `json:"name"`
	// Note is the page count of a folder; "" for the pages at the top, which say what they are themselves.
	Note  string     `json:"note"`
	Pages int        `json:"pages"`
	Files []DocsFile `json:"files"`
	// More is how many pages of the group are not named in Files.
	More int `json:"more"`
}

// DocsFile is one page of the site.
type DocsFile struct {
	Path string `json:"path"`
	// Replaces says a page of the same path is already in the folder.
	Replaces bool `json:"replaces"`
	// Note says what the page is, for the pages that are not one of a kind.
	Note string `json:"note"`
}

// DocsListing is the list of what would be written.
type DocsListing struct {
	Total    int `json:"total"`
	Replaces int `json:"replaces"`
	// Summary is the count in words: "54 files", with how many replace pages already in the folder.
	Summary string      `json:"summary"`
	Groups  []DocsGroup `json:"groups"`
}

// DocsList groups the paths of a site by the folder they are in, the top first, then the folders in the order the
// library writes them, and marks the ones that are already on disk.
func DocsList(paths []string, t DocsTarget) DocsListing {
	l := DocsListing{Groups: []DocsGroup{}}
	at := map[string]int{}
	sorted := slices.Clone(paths)
	sort.Strings(sorted)
	for _, p := range sorted {
		name := ""
		if i := strings.IndexByte(p, '/'); i >= 0 {
			name = p[:i+1]
		}
		i, ok := at[name]
		if !ok {
			i = len(l.Groups)
			at[name] = i
			l.Groups = append(l.Groups, DocsGroup{Name: name, Files: []DocsFile{}})
		}
		g := &l.Groups[i]
		g.Pages++
		l.Total++
		replaces := t.Has[p]
		if replaces {
			l.Replaces++
		}
		if len(g.Files) < DocsFilesShown {
			g.Files = append(g.Files, DocsFile{Path: p, Replaces: replaces, Note: docsFileNote(p)})
		} else {
			g.More++
		}
	}
	// The pages at the top come first, then the folders by name.
	sort.SliceStable(l.Groups, func(i, j int) bool { return l.Groups[i].Name == "" && l.Groups[j].Name != "" })
	for i := range l.Groups {
		if g := &l.Groups[i]; g.Name != "" {
			g.Note = plural(g.Pages, "page")
		}
	}
	l.Summary = plural(l.Total, "file")
	if l.Replaces > 0 {
		l.Summary += fmt.Sprintf(", %d of them replacing what is in the folder", l.Replaces)
	}
	return l
}

func docsFileNote(p string) string {
	if p == "index.html" {
		return "collection overview"
	}
	return ""
}

// DocsDone says what was written, in a sentence for the end of the dialog.
func DocsDone(files int, dir string) string {
	return fmt.Sprintf("%s written to %s.", plural(files, "file"), dir)
}

// DocsNothing is said when no kind of page is chosen.
const DocsNothing = "Choose at least one of requests, flows and notebooks."
