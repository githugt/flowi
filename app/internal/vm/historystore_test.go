// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

func stored(id int, body string) vm.StoredExchange {
	return vm.StoredExchange{ID: id, At: time.Unix(int64(1000+id), 0), Title: fmt.Sprint("ex ", id), Record: &engine.Record{Status: 200, Body: engine.Body{Text: body}}}
}

func historyFiles(t *testing.T, dir string) []string {
	t.Helper()
	files, err := os.ReadDir(filepath.Join(dir, "history"))
	if err != nil {
		t.Fatal(err)
	}
	var names []string
	for _, f := range files {
		names = append(names, f.Name())
	}
	return names
}

// Before: every send wrote all of history.json again.
func TestSessionStore_AppendExchange_Given_a_stored_history_When_one_is_added_Then_the_other_files_are_not_written(t *testing.T) {
	dir := t.TempDir()
	s := vm.NewSessionStore(dir)
	for i := 1; i <= 5; i++ {
		_ = s.AppendExchange(stored(i, strings.Repeat("x", 50<<10)))
	}
	before := map[string]time.Time{}
	for _, n := range historyFiles(t, dir) {
		path := filepath.Join(dir, "history", n)
		// backdate the file: a rewrite then shows as a later time however coarse the file clock is
		old := time.Now().Add(-time.Hour)
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatal(err)
		}
		info, _ := os.Stat(path)
		before[n] = info.ModTime()
	}

	_ = s.AppendExchange(stored(6, "new"))

	for n, was := range before {
		if n == "index.json" {
			continue
		}
		info, _ := os.Stat(filepath.Join(dir, "history", n))
		if !info.ModTime().Equal(was) {
			t.Errorf("%s was written again", n)
		}
	}
	items, err := s.LoadHistory()
	if err != nil || len(items) != 6 || items[0].ID != 6 || items[5].ID != 1 {
		t.Fatalf("err %v, items %d", err, len(items))
	}
}

func TestSessionStore_AppendExchange_Given_more_than_the_limit_Then_the_oldest_files_are_removed(t *testing.T) {
	dir := t.TempDir()
	s := vm.NewSessionStore(dir)

	for i := 1; i <= vm.MaxStoredHistory+5; i++ {
		_ = s.AppendExchange(stored(i, "b"))
	}

	items, _ := s.LoadHistory()
	if len(items) != vm.MaxStoredHistory || items[len(items)-1].ID != 6 || len(historyFiles(t, dir)) != vm.MaxStoredHistory+1 { // and the index
		t.Fatalf("items %d, files %d", len(items), len(historyFiles(t, dir)))
	}
}

func TestSessionStore_RemoveExchanges_and_ClearExchanges_should_forget_the_stored_files(t *testing.T) {
	dir := t.TempDir()
	s := vm.NewSessionStore(dir)
	for i := 1; i <= 3; i++ {
		_ = s.AppendExchange(stored(i, "b"))
	}
	items, _ := s.LoadHistory()

	rmErr := s.RemoveExchanges(items[1].Key)
	left, _ := s.LoadHistory()
	clearErr := s.ClearExchanges()
	none, _ := s.LoadHistory()

	if rmErr != nil || len(left) != 2 || left[0].ID != 3 || left[1].ID != 1 || clearErr != nil || len(none) != 0 {
		t.Fatalf("rm %v left %+v clear %v none %d", rmErr, left, clearErr, len(none))
	}
}

// Before: history.json was the only layout; a person's old file must come across once.
func TestSessionStore_LoadHistory_Given_an_old_history_json_Then_it_is_moved_into_the_folder_once(t *testing.T) {
	dir := t.TempDir()
	old := []vm.StoredExchange{stored(3, "c"), stored(2, "b"), stored(1, "a")} // newest first, as it was written
	data, _ := json.Marshal(old)
	if err := os.WriteFile(filepath.Join(dir, "history.json"), data, 0o600); err != nil {
		t.Fatal(err)
	}
	s := vm.NewSessionStore(dir)

	items, err := s.LoadHistory()
	again, _ := vm.NewSessionStore(dir).LoadHistory()

	_, stillThere := os.Stat(filepath.Join(dir, "history.json"))
	if err != nil || len(items) != 3 || items[0].ID != 3 || items[2].Record.Body.Text != "a" || len(again) != 3 || stillThere == nil {
		t.Fatalf("err %v, items %+v, again %d, old file %v", err, items, len(again), stillThere)
	}
}

func TestSessionStore_LoadHistory_Given_a_damaged_old_file_Then_it_is_reported_and_left_alone(t *testing.T) {
	dir := t.TempDir()
	_ = os.WriteFile(filepath.Join(dir, "history.json"), []byte("{no"), 0o600)

	items, err := vm.NewSessionStore(dir).LoadHistory()

	if _, statErr := os.Stat(filepath.Join(dir, "history.json")); err == nil || len(items) != 0 || statErr != nil {
		t.Fatalf("err %v items %d stat %v", err, len(items), statErr)
	}
}

func TestSessionStore_LoadHistory_Given_a_lost_index_or_a_damaged_file_Then_the_rest_still_loads(t *testing.T) {
	dir := t.TempDir()
	s := vm.NewSessionStore(dir)
	for i := 1; i <= 3; i++ {
		_ = s.AppendExchange(stored(i, "b"))
	}
	items, _ := s.LoadHistory()
	_ = os.Remove(filepath.Join(dir, "history", "index.json"))
	_ = os.WriteFile(filepath.Join(dir, "history", items[1].Key+".json"), []byte("{no"), 0o600)

	got, err := vm.NewSessionStore(dir).LoadHistory()

	if err == nil || len(got) != 2 || got[0].ID != 3 || got[1].ID != 1 {
		t.Fatalf("err %v got %+v", err, got)
	}
}

func TestSessionStore_DropHistory_should_remove_the_folder_too(t *testing.T) {
	dir := t.TempDir()
	s := vm.NewSessionStore(dir)
	_ = s.AppendExchange(stored(1, "b"))

	err := s.DropHistory()

	if _, statErr := os.Stat(filepath.Join(dir, "history")); err != nil || statErr == nil {
		t.Fatalf("err %v stat %v", err, statErr)
	}
}

func TestHistoryJournal_Given_changes_queued_in_order_When_flushed_Then_they_apply_in_that_order(t *testing.T) {
	s := vm.NewSessionStore(t.TempDir())
	j := vm.NewHistoryJournal(s)
	h := vm.NewHistory()
	h.OnStore(func(ex vm.Exchange) { j.Add(vm.StoredOf(ex)) })
	h.OnForget(j.Remove, j.Clear)
	rec := &engine.Record{Status: 200}
	a := h.Add(flowi.RequestTarget{}, "1", engine.SendResult{Record: rec}, nil)
	b := h.Add(flowi.RequestTarget{}, "1", engine.SendResult{Record: rec}, nil)
	h.Remove(a.ID)

	err := j.Flush()
	items, _ := s.LoadHistory()

	if err != nil || len(items) != 1 || items[0].Key != b.Key {
		t.Fatalf("err %v items %+v, want only %s", err, items, b.Key)
	}
	h.Clear()
	_ = j.Flush()
	if left, _ := s.LoadHistory(); len(left) != 0 {
		t.Fatalf("after Clear %d are stored", len(left))
	}
}

func TestHistory_Restore_should_keep_the_stored_key_so_a_removal_reaches_the_file(t *testing.T) {
	s := vm.NewSessionStore(t.TempDir())
	_ = s.AppendExchange(stored(1, "b"))
	items, _ := s.LoadHistory()
	h := vm.NewHistory()
	h.Restore(items)
	var gone []string
	h.OnForget(func(keys []string) { gone = keys }, nil)

	h.Remove(h.Items()[0].ID)

	if len(gone) != 1 || gone[0] != items[0].Key {
		t.Fatalf("forgot %v, want %s", gone, items[0].Key)
	}
}

// Before: the exchanges each request keeps were never dropped, so many requests grew the history past its limit.
func TestHistory_Given_many_requests_with_two_kept_each_When_over_twice_the_item_limit_Then_the_older_kept_go_and_the_newest_stay(t *testing.T) {
	h := vm.NewHistory()
	for range 2 {
		for i := range 600 {
			h.Add(flowi.RequestTarget{Request: model.ID("R" + fmt.Sprint(i))}, "1", engine.SendResult{}, nil)
		}
	}

	items := h.Items()

	newest := map[string]bool{}
	for _, ex := range items {
		newest[string(ex.Target.Request)] = true
	}
	if len(items) > 1000 || len(newest) != 600 {
		t.Fatalf("%d exchanges of %d requests; want at most 1000 and every request still there", len(items), len(newest))
	}
}
