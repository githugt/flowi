// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"cmp"
	"fmt"
	"path"
	"strconv"
	"strings"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

// TrashItemView is a request or flow in the trash.
type TrashItemView struct {
	ID   string `json:"id"`
	Kind string `json:"kind"` // request, flow, folder or collection
	Name string `json:"name"`
	Path string `json:"path"` // where it was in its collection, or in the Drafts
	At   string `json:"at"`   // when it was moved, local time
	// Deleted: it was deleted from a collection (Restore puts it back there), not swept from the Drafts.
	Deleted bool `json:"deleted"`
	// From is the collection a deleted item came from, "" for one swept from the Drafts. Lands is where Restore puts
	// it, and LandsNote says why when that is not From ("Shop is not open any more, so it goes to the Drafts").
	// Before: a row said what it was and when, not where it came from or where it would come back.
	From      string `json:"from"`
	Lands     string `json:"lands"`
	LandsNote string `json:"landsNote"`
	// Day is the group the row is listed under: Today or Earlier. Where is the collection and folder it was in.
	Day   string `json:"day"`
	Where string `json:"where"`
	// What is the kind, with how much a folder held ("folder · 4 requests").
	What string `json:"what"`
	// DaysLeft is how long until it is deleted for good, -1 when it stays until deleted by hand; Left is the same as
	// a share of the whole time, 0 to 100.
	DaysLeft int `json:"daysLeft"`
	Left     int `json:"left"`
}

// TrashView is the trash screen.
type TrashView struct {
	Items []TrashItemView `json:"items"`
	After string          `json:"after"` // how long a draft may sit unused before it is moved here, "" when never
	Purge string          `json:"purge"` // how long an item stays before it is deleted for good, "" when never
	Error string          `json:"error,omitempty"`
}

// TrashService is where old, unused try-out requests and flows of the Drafts go,
// until the user restores them or deletes them for good.
type TrashService struct{ app *App }

// State lists what the trash holds.
func (s *TrashService) State() TrashView { return s.view("") }

func (s *TrashService) view(problem string) TrashView {
	purge, now := s.purgeAfter(), time.Now()
	v := TrashView{Items: []TrashItemView{}, After: afterText(s.after()), Purge: afterText(purge), Error: problem}
	list, err := s.app.backend.ListTrash()
	if err != nil && v.Error == "" {
		v.Error = vm.ErrorText(err)
	}
	mounted := map[model.ID]string{}
	for _, c := range s.app.backend.Collections() {
		mounted[c.Manifest.ID] = c.Manifest.Name
	}
	for _, it := range list {
		row := trashRow(it, mounted)
		ageRow(&row, it.TrashedAt, purge, now)
		row.What = trashWhat(it)
		v.Items = append(v.Items, row)
	}
	return v
}

// trashRow is how the trash screen shows item it: where it came from and where Restore will put it, given the names of
// the collections that are open now.
func trashRow(it flowi.TrashedItem, mounted map[model.ID]string) TrashItemView {
	row := TrashItemView{ID: it.ID, Kind: it.Kind, Name: it.Name, Path: it.Path, At: it.TrashedAt.Local().Format("2006-01-02 15:04"), Deleted: it.Collection != ""}
	if it.Kind == flowi.TrashCollection {
		row.Lands = "Collections, as a draft"
		return row
	}
	row.From = it.CollectionName
	if open, ok := mounted[it.Collection]; ok {
		row.From = cmp.Or(row.From, open)
		row.Lands = open
		return row
	}
	row.Lands = "Drafts"
	if it.Collection != "" {
		row.LandsNote = fmt.Sprintf("%s is not open any more, so Restore puts it in the Drafts.", cmp.Or(row.From, "Its collection"))
	}
	return row
}

// trashWhat names what an item was, and for a folder how many requests or flows went with it. A file whose name
// starts with "_" holds the folder's own settings and is not counted.
func trashWhat(it flowi.TrashedItem) string {
	if it.Kind != flowi.TrashFolder {
		return it.Kind
	}
	n, noun := 0, "request"
	for _, f := range it.Files {
		if strings.HasPrefix(path.Base(f), "_") {
			continue
		}
		if strings.HasPrefix(f, "flows/") {
			noun = "flow"
		}
		n++
	}
	switch n {
	case 0:
		return it.Kind
	case 1:
		return it.Kind + " · 1 " + noun
	}
	return fmt.Sprintf("%s · %d %ss", it.Kind, n, noun)
}

// ageRow says where a row's item was, which day it is listed under, and how long it has before it is deleted for good.
func ageRow(row *TrashItemView, at time.Time, purge time.Duration, now time.Time) {
	row.Where = cmp.Or(row.From, "Drafts")
	if row.Kind == flowi.TrashCollection {
		row.Where = "Collections"
	} else if dir := path.Dir(row.Path); dir != "." && dir != "/" {
		row.Where += " › " + dir
	}
	y, m, d := now.Local().Date()
	row.Day = "Earlier"
	if ay, am, ad := at.Local().Date(); ay == y && am == m && ad == d {
		row.Day = "Today"
	}
	row.DaysLeft = -1
	if purge <= 0 {
		return
	}
	left := max(at.Add(purge).Sub(now), 0)
	row.DaysLeft = int((left + 24*time.Hour - 1) / (24 * time.Hour))
	row.Left = int(min(left*100/purge, 100))
}

// after is how long a draft may sit unused: ui.drafts_trash_after, 0 for never.
func (s *TrashService) after() time.Duration { return s.duration("ui.drafts_trash_after") }

// purgeAfter is how long an item stays in the trash: ui.trash_purge_after, 0 for until it is deleted by hand.
func (s *TrashService) purgeAfter() time.Duration { return s.duration("ui.trash_purge_after") }

func (s *TrashService) duration(name string) time.Duration {
	if v, ok := s.app.backend.Settings("").Get(name); ok {
		d, _ := v.Value.(time.Duration)
		return d
	}
	return 0
}

// over is the limit of the drafts: whether ui.drafts_trash_over_enabled is on, and ui.drafts_trash_over.
func (s *TrashService) over() (on bool, limit int) {
	r := s.app.backend.Settings("")
	if v, ok := r.Get("ui.drafts_trash_over_enabled"); ok {
		on, _ = v.Value.(bool)
	}
	if v, ok := r.Get("ui.drafts_trash_over"); ok {
		n, _ := v.Value.(int64)
		limit = int(n)
	}
	return on, limit
}

func afterText(d time.Duration) string {
	switch {
	case d <= 0:
		return ""
	case d == 24*time.Hour:
		return "1 day"
	case d%(24*time.Hour) == 0:
		return strconv.Itoa(int(d/(24*time.Hour))) + " days"
	}
	return d.String()
}

// Sweep applies the three automatic rules of the trash and returns how many drafts it moved there; the tree and the
// trash update. open lists the tree rows of the tabs: a draft open in a tab is never moved.
//
//  1. ui.drafts_trash_after: drafts of Scratch not changed for that long (off when 0s).
//  2. ui.drafts_trash_over_enabled with ui.drafts_trash_over: the oldest drafts beyond that many (off by default).
//  3. ui.trash_purge_after: items that have been in the trash that long are deleted for good (30 days by default).
//
// A draft that was put back from the trash is left alone by 1 and 2 until it is changed.
func (s *TrashService) Sweep(open []string) int {
	inUse := map[string]bool{}
	for _, row := range open {
		parts := strings.Split(row, ":")
		if len(parts) == 3 {
			inUse[parts[0]+":"+parts[2]] = true
		}
	}
	isOpen := func(kind string, id model.ID) bool {
		prefix := map[string]string{flowi.TrashRequest: "r", flowi.TrashFlow: "f"}[kind]
		return inUse[prefix+":"+string(id)]
	}
	moved := 0
	var err error
	if d := s.after(); d > 0 {
		var items []flowi.TrashedItem
		items, err = s.app.backend.TrashStaleDrafts(d, isOpen)
		moved += len(items)
	}
	if on, limit := s.over(); on && err == nil {
		var items []flowi.TrashedItem
		items, err = s.app.backend.TrashExcessDrafts(limit, isOpen)
		moved += len(items)
	}
	purged := 0
	if err == nil {
		purged, err = s.app.backend.PurgeTrashOlderThan(s.purgeAfter())
	}
	if moved > 0 {
		s.app.actor.Do(s.app.workspace.Load)
	}
	switch {
	case err != nil:
		s.app.emit("trash", s.view(vm.ErrorText(err)))
	case moved > 0 || purged > 0:
		s.app.emit("trash", s.view(""))
	}
	return moved
}

// Restore puts an item back (where a delete took it from, or into the Drafts) and returns the path it got.
func (s *TrashService) Restore(id string) (string, error) {
	path, err := s.app.backend.RestoreFromTrash(id)
	s.changed()
	return path, err
}

// Delete removes one item for good.
func (s *TrashService) Delete(id string) string {
	return s.act(s.app.backend.DeleteFromTrash(id))
}

// Empty removes everything in the trash for good.
func (s *TrashService) Empty() string {
	return s.act(s.app.backend.EmptyTrash())
}

func (s *TrashService) act(err error) string {
	s.changed()
	if err != nil {
		return vm.ErrorText(err)
	}
	return ""
}

// changed shows the trash and the tree again, and the notebooks: a notebook put back (or deleted for good) changes their
// list, which the tree does not show.
//
// Before: a notebook put back from the Trash stayed out of the sidebar's Notebooks section until the window was reloaded.
func (s *TrashService) changed() {
	s.app.actor.Do(s.app.workspace.Load)
	if s.app.notebooks != nil {
		s.app.Notebooks().changed()
	}
	s.app.emit("trash", s.view(""))
}
