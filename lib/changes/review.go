// SPDX-License-Identifier: Apache-2.0

package changes

import (
	"cmp"
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/analysis"
	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/store"
)

// Loader reads the collection in a folder with the app's own parser. The review runs it on the folder as it is and on
// a temporary copy of the last commit, so both sides are read the same way.
type Loader func(root string) (model.Collection, diag.List, error)

// Schedule is a schedule of the workspace that runs a flow, with the flow already found. A schedule whose flow was not
// found is left out by the caller.
type Schedule struct {
	Name     string
	Cron     string
	Disabled bool
	Flow     model.ID
	// Collection is the collection the flow is in.
	Collection model.ID
}

// Reader is one file that reads a configured value ({{env.x}}, {{collection_var.x}}).
type Reader struct {
	Namespace string // "env" or "collection_var"
	Name      string
	Kind      string // "request", "flow" or "auth"
	Owner     string // the request's or flow's path, or the authentication's name
	Guarded   bool   // every read in the file tolerates a missing value
}

// Options are what a review needs from the rest of the library.
type Options struct {
	Git  Git
	Load Loader
	// Known is the collection as the caller already holds it. When nothing differs from the last commit the review
	// names the collection from it and does not read the folder again. Nil reads the folder with Load.
	// Before: the folder was parsed in full before the review knew whether anything had changed, which is the common
	// case, and the footer asks often.
	Known *model.Collection
	// Others are the workspace's other collections, so that a flow of another collection that runs a changed request is
	// found. Nil when there are none.
	Others []model.Collection
	// Contracts judges what a flow reads from a response; nil judges nothing (the extraction names are still checked).
	Contracts analysis.Contracts
	// Schedules are the workspace's schedules, resolved.
	Schedules []Schedule
	// Reads finds who reads {{env.x}} and {{collection_var.x}}; nil leaves those impacts out.
	Reads func(model.Collection) []Reader
}

// Review compares the collection in root with the last git commit. It returns ErrNotRepository when root is in no
// repository and ErrGitUnavailable when git cannot be run; both mean there is nothing to review.
func Review(ctx context.Context, root string, o Options) (Report, error) {
	status, err := o.Git.Status(ctx, root)
	if err != nil {
		return Report{}, err
	}
	changed := map[string]bool{}
	for _, f := range status.Files {
		if inCollection(f) {
			changed[f] = true
		}
	}
	if len(changed) == 0 && o.Known != nil {
		return Report{Collection: o.Known.Manifest.Name, Root: o.Known.Root, Unborn: status.Unborn}, nil
	}
	now, _, err := o.Load(root)
	if err != nil {
		return Report{}, fmt.Errorf("reading the collection: %w", err)
	}
	report := Report{Collection: now.Manifest.Name, Root: now.Root, Unborn: status.Unborn}
	if len(changed) == 0 {
		return report, nil
	}
	head, err := o.Git.Head(ctx, root, snapshotFile)
	if err != nil {
		return Report{}, err
	}
	before, err := loadHead(head, o.Load)
	if err != nil {
		return Report{}, err
	}
	b := builder{changed: changed, before: before, now: now, head: head, o: o}
	report.Items = b.items()
	b.addImpact(report.Items)
	b.addSecrets(report.Items)
	b.addNotebookSecrets(report.Items)
	finish(report.Items)
	return report, nil
}

// inCollection reports whether a changed file is one the app keeps in a collection: flowi.yaml, or a file under one of
// the folders it writes to. Source code beside a collection that sits at the top of a repository is not.
func inCollection(rel string) bool {
	top, _, nested := strings.Cut(rel, "/")
	if !nested {
		return rel == "flowi.yaml"
	}
	return slices.Contains([]string{"requests", "flows", "environments", "blueprints", "auths", "overlays", "descriptions", "notebooks"}, top)
}

// snapshotFile reports whether a committed file is needed to read the collection as it was: the saved examples are
// not, and they can be many and large.
func snapshotFile(rel string) bool {
	if !inCollection(rel) {
		return false
	}
	return !slices.ContainsFunc(strings.Split(rel, "/"), func(s string) bool { return strings.HasSuffix(s, ".examples") || strings.HasSuffix(s, ".schemas") })
}

// loadHead writes the committed files to a temporary folder and reads the collection there. A repository that holds no
// collection yet gives an empty one.
func loadHead(head map[string][]byte, load Loader) (model.Collection, error) {
	if _, ok := head["flowi.yaml"]; !ok {
		return model.Collection{}, nil
	}
	dir, err := os.MkdirTemp("", "flowi-changes-")
	if err != nil {
		return model.Collection{}, fmt.Errorf("making a folder for the last commit: %w", err)
	}
	defer os.RemoveAll(dir)
	for rel, data := range head {
		if !filepath.IsLocal(filepath.FromSlash(rel)) {
			continue // git does not make such a path; a file outside the folder is never written
		}
		target := filepath.Join(dir, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(target), 0o700); err != nil {
			return model.Collection{}, fmt.Errorf("copying %s: %w", rel, err)
		}
		if err := os.WriteFile(target, data, 0o600); err != nil {
			return model.Collection{}, fmt.Errorf("copying %s: %w", rel, err)
		}
	}
	c, _, err := load(dir)
	if errors.Is(err, store.ErrNotCollection) {
		return model.Collection{}, nil
	}
	if err != nil {
		return model.Collection{}, fmt.Errorf("reading the last commit: %w", err)
	}
	return c, nil
}

// entity is one thing a collection holds, with the file it is in.
type entity struct {
	kind  Kind
	key   string // what matches the old and the new one: the id, or the name or folder when it has none
	id    model.ID
	name  string
	rel   string
	value any
}

func relOf(c model.Collection, file string) string {
	if file == "" {
		return ""
	}
	rel, err := filepath.Rel(c.Root, file)
	if err != nil {
		return filepath.ToSlash(file)
	}
	return filepath.ToSlash(rel)
}

// entitiesOf lists everything the app reads from a collection.
func entitiesOf(c model.Collection) []entity {
	var out []entity
	if c.Manifest.ID != "" { // an empty collection (the repository has none yet) has no settings to compare
		out = append(out, entity{kind: KindCollection, key: "flowi.yaml", name: "Collection settings", rel: "flowi.yaml", value: c.Manifest})
	}
	for _, r := range c.Requests {
		out = append(out, entity{kind: KindRequest, key: string(r.ID), id: r.ID, name: r.Path, rel: relOf(c, r.File), value: r})
	}
	for _, f := range c.Flows {
		out = append(out, entity{kind: KindFlow, key: string(f.ID), id: f.ID, name: f.Path, rel: relOf(c, f.File), value: f})
	}
	for _, e := range c.Environments {
		out = append(out, entity{kind: KindEnvironment, key: string(e.ID), id: e.ID, name: e.Name, rel: relOf(c, e.File), value: e})
	}
	for _, a := range c.Auths {
		out = append(out, entity{kind: KindAuth, key: string(a.ID), id: a.ID, name: a.Name, rel: relOf(c, a.File), value: a})
	}
	for _, f := range c.Folders {
		out = append(out, entity{kind: KindFolder, key: f.Dir, name: f.Dir, rel: relOf(c, f.File), value: f})
	}
	for _, b := range c.Blueprints {
		out = append(out, entity{kind: KindBlueprint, key: string(b.ID), id: b.ID, name: b.Path, rel: relOf(c, b.File), value: b})
	}
	for _, o := range c.Overlays {
		out = append(out, entity{kind: KindOverlay, key: o.Name, name: o.Name, rel: relOf(c, o.File), value: o})
	}
	return out
}

type builder struct {
	changed map[string]bool
	before  model.Collection
	now     model.Collection
	head    map[string][]byte
	o       Options
	// seen are the files an item already accounts for.
	seen map[string]bool
}

// items makes one item for each entity that differs, each broken file, and each other changed file.
func (b *builder) items() []Item {
	b.seen = map[string]bool{}
	broken := brokenByFile(b.now)
	oldBy := map[string]entity{}
	for _, e := range entitiesOf(b.before) {
		oldBy[string(e.kind)+"\x00"+e.key] = e
	}
	var out []Item
	matched := map[string]bool{}
	for _, e := range entitiesOf(b.now) {
		k := string(e.kind) + "\x00" + e.key
		old, had := oldBy[k]
		matched[k] = true
		if !b.touched(e.rel) && (!had || !b.touched(old.rel)) {
			continue
		}
		if it, ok := b.itemOf(old, had, e); ok {
			out = append(out, it)
		}
	}
	for k, old := range oldBy {
		if matched[k] || !b.touched(old.rel) {
			continue
		}
		out = append(out, b.deletedItem(old, broken))
	}
	out = append(out, b.brokenItems(broken)...)
	return append(out, b.otherItems()...)
}

func (b *builder) touched(rel string) bool { return rel != "" && b.changed[rel] }

// brokenByFile maps the dir-relative file of each unreadable request or flow to what is wrong with it.
func brokenByFile(c model.Collection) map[string]model.BrokenFile {
	out := map[string]model.BrokenFile{}
	for _, f := range c.Broken {
		out[relOf(c, f.File)] = f
	}
	return out
}

func (b *builder) itemOf(old entity, had bool, now entity) (Item, bool) {
	b.seen[now.rel] = true
	it := Item{Kind: now.kind, ID: now.id, Name: now.name, File: now.rel, State: Added}
	if !had {
		it.Changes = addedChanges(now)
		it.Summary = addedSummary(now)
		return it, true
	}
	b.seen[old.rel] = true
	it.State = Modified
	if old.rel != now.rel {
		it.State, it.OldFile = Renamed, old.rel
		it.Changes = append(it.Changes, Change{Section: "file", Label: "Moved", Before: old.rel, After: now.rel})
	}
	it.Changes = append(it.Changes, changesOf(old, now)...)
	sortChanges(it.Changes)
	if len(it.Changes) == 0 {
		if it.State == Modified && !b.differs(now.rel) {
			return it, false // git lists it (a touched time, a mode) but its content is the commit's
		}
		it.FormatOnly = true
		it.Summary = "Only comments or formatting changed"
		return it, true
	}
	it.Summary = summarise(it.Changes)
	return it, true
}

// differs reports whether the file on disk is not byte for byte what the last commit has.
func (b *builder) differs(rel string) bool {
	old, ok := b.head[rel]
	if !ok {
		return true
	}
	data, err := os.ReadFile(filepath.Join(b.now.Root, filepath.FromSlash(rel)))
	return err != nil || string(data) != string(old)
}

// changesOf compares two versions of an entity of the same kind.
func changesOf(old, now entity) []Change {
	switch now.kind {
	case KindRequest:
		return diffRequest(old.value.(model.Request), now.value.(model.Request))
	case KindFlow:
		return diffFlow(old.value.(model.Flow), now.value.(model.Flow))
	case KindEnvironment:
		return diffEnvironment(old.value.(model.Environment), now.value.(model.Environment))
	case KindAuth:
		return diffAuthFile(old.value.(model.NamedAuth), now.value.(model.NamedAuth))
	case KindCollection:
		return diffManifest(old.value.(model.Manifest), now.value.(model.Manifest))
	}
	return diffGeneric(string(now.kind), old.value, now.value)
}

func diffManifest(a, b model.Manifest) []Change {
	var out []Change
	if a.Name != b.Name {
		out = append(out, Change{Section: "settings", Label: "Name changed", Before: a.Name, After: b.Name})
	}
	if a.Description != b.Description {
		out = append(out, Change{Section: "settings", Label: "Description changed"})
	}
	out = append(out, diffKeyValues("variables", "Collection variable", false, a.Variables, b.Variables)...)
	a.Variables, b.Variables, a.Name, b.Name, a.Description, b.Description = nil, nil, "", "", "", ""
	return append(out, diffGeneric("Settings", a, b)...)
}

// addedChanges says what a new item holds, in one change, so the screen shows what is about to be committed.
func addedChanges(e entity) []Change {
	switch v := e.value.(type) {
	case model.Request:
		return []Change{{Section: "request", Label: "New request", After: requestLines(v)}}
	case model.Environment:
		lines := make([]string, 0, len(v.Vars))
		for _, x := range v.Vars {
			lines = append(lines, varLine(x))
		}
		return []Change{{Section: "variables", Label: "New environment", After: limitLines(lines)}}
	case model.Flow:
		return []Change{{Section: "steps", Label: "New flow", After: fmt.Sprintf("%d steps", len(v.Nodes))}}
	case model.NamedAuth:
		return []Change{{Section: "auth", Label: "New authentication", After: authLine(&v.Auth)}}
	}
	return nil
}

func requestLines(r model.Request) string {
	lines := make([]string, 0, len(r.Versions))
	for _, v := range r.Versions {
		line := versionLine(v)
		if len(r.Versions) > 1 {
			line = "version " + v.Label + ": " + line
		}
		lines = append(lines, line)
	}
	return limitLines(lines)
}

// maxLines bounds a list of lines shown as one value.
const maxLines = 30

func limitLines(lines []string) string {
	if len(lines) > maxLines {
		lines = append(lines[:maxLines], fmt.Sprintf("… and %d more", len(lines)-maxLines))
	}
	return strings.Join(lines, "\n")
}

func addedSummary(e entity) string {
	switch e.kind {
	case KindRequest:
		return "New request"
	case KindFlow:
		return "New flow"
	case KindEnvironment:
		return "New environment"
	case KindAuth:
		return "New authentication"
	}
	return "New " + string(e.kind)
}

func (b *builder) deletedItem(old entity, broken map[string]model.BrokenFile) Item {
	b.seen[old.rel] = true
	it := Item{Kind: old.kind, ID: old.id, Name: old.name, File: old.rel, State: Deleted, Summary: strings.ToUpper(string(old.kind)[:1]) + string(old.kind)[1:] + " deleted"}
	if f, ok := broken[old.rel]; ok {
		// The file is still there, but no longer reads: that is a change that broke it, not a deletion.
		it.State, it.Summary, it.Problem = Modified, "The file can no longer be read", f.Message
	}
	return it
}

// brokenItems reports the changed files that did not read at all (git's conflict markers, a syntax error) and that no
// entity accounts for.
func (b *builder) brokenItems(broken map[string]model.BrokenFile) []Item {
	var out []Item
	for rel, f := range broken {
		if !b.touched(rel) || b.seen[rel] {
			continue
		}
		b.seen[rel] = true
		kind := KindRequest
		if f.Kind == "flow" {
			kind = KindFlow
		}
		out = append(out, Item{Kind: kind, Name: f.Path, File: rel, State: b.stateOfFile(rel), Summary: "The file cannot be read", Problem: f.Message})
	}
	return out
}

func (b *builder) stateOfFile(rel string) State {
	_, inHead := b.head[rel]
	if _, err := os.Stat(filepath.Join(b.now.Root, filepath.FromSlash(rel))); err != nil {
		return Deleted
	}
	if inHead {
		return Modified
	}
	return Added
}

// otherItems lists the changed files in the collection's folders that no item accounts for: a layout, a saved example,
// a description, a notebook. They are listed so the screen accounts for everything git sees there.
func (b *builder) otherItems() []Item {
	var out []Item
	for rel := range b.changed {
		if b.seen[rel] {
			continue
		}
		out = append(out, Item{Kind: KindFile, Name: path.Base(rel), File: rel, State: b.stateOfFile(rel), Summary: fileNote(rel)})
	}
	return out
}

// fileNote says what a changed file is that is not an item.
func fileNote(rel string) string {
	switch {
	case strings.Contains(rel, ".examples/"):
		return "A saved response. Responses can hold tokens: look before you commit it."
	case strings.HasSuffix(rel, ".layout.yaml"):
		return "Where the steps sit on the canvas"
	case strings.HasPrefix(rel, "descriptions/"):
		return "A kept API description"
	case isNotebook(rel):
		return "A notebook"
	}
	return "A file of the collection"
}

// finish puts items in the order a review reads them: by kind, then by name; a file that cannot be read is first.
func finish(items []Item) {
	rank := map[Kind]int{KindCollection: 0, KindEnvironment: 1, KindAuth: 2, KindRequest: 3, KindFlow: 4, KindFolder: 5, KindBlueprint: 6, KindOverlay: 7, KindFile: 8}
	slices.SortStableFunc(items, func(a, c Item) int {
		return cmp.Or(cmp.Compare(rank[a.Kind], rank[c.Kind]), cmp.Compare(a.Name, c.Name), cmp.Compare(a.File, c.File))
	})
	for i := range items {
		slices.SortStableFunc(items[i].Impact, func(a, c Impact) int { return a.Level.Rank() - c.Level.Rank() })
	}
}
