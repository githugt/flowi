// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"
)

// The response history is kept as one file per exchange in the "history" folder of the session, and a small index of
// them, newest first. A send writes its own file and the index; it does not write the others again.
//
// Before: history.json held every exchange, and the whole file (up to 50 responses of 256 KiB, more with messages) was
// written again on every send.
const (
	historyFolder  = "history"
	historyIndex   = historyFolder + "/index.json"
	oldHistoryFile = "history.json" // what versions before the folder wrote
)

// historyEntry is one exchange in the index.
type historyEntry struct {
	Key   string `json:"key"`
	Bytes int    `json:"bytes"` // the body it stores, which the size limit counts; 0 when it stores none
}

// historyIndexFile is the index: the exchanges that are stored, newest first.
type historyIndexFile struct {
	Entries []historyEntry `json:"entries"`
}

// exchangeKey names an exchange's file: the time it was added, so that the names sort by age, and its number.
func exchangeKey(at time.Time, id int) string {
	ns := int64(0)
	if !at.IsZero() {
		ns = max(at.UnixNano(), 0)
	}
	return fmt.Sprintf("%019d-%06d", ns, id)
}

func exchangeFile(key string) string { return historyFolder + "/" + key + ".json" }

// AppendExchange stores one exchange, as the newest. The stored history then holds at most MaxStoredHistory exchanges
// (the oldest files are removed) and at most maxStoredBodyBytes of response bodies in all (a body over maxStoredBody is
// not stored, and the oldest bodies go once the newer ones use up the budget); the metadata, size and digest of a body
// that is left out stay, and Dropped says why.
func (s *SessionStore) AppendExchange(st StoredExchange) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.appendLocked(st)
}

func (s *SessionStore) appendLocked(st StoredExchange) error {
	entry, err := s.writeExchange(st)
	if err != nil {
		return err
	}
	idx, _ := s.readIndexLocked() // a damaged index is rebuilt from the files
	idx.Entries = slices.DeleteFunc(idx.Entries, func(e historyEntry) bool { return e.Key == entry.Key })
	idx.Entries = append(idx.Entries, entry)
	return s.commitLocked(idx)
}

// writeExchange writes the file of one exchange, with its body kept to the limits.
func (s *SessionStore) writeExchange(st StoredExchange) (historyEntry, error) {
	if st.Key == "" {
		st.Key = exchangeKey(st.At, st.ID)
	}
	one := []StoredExchange{st}
	budgetBodies(one, maxStoredBodyBytes, maxStoredBody)
	one[0].Record = withoutParsedJSON(one[0].Record)
	if err := s.write(exchangeFile(st.Key), one[0]); err != nil {
		return historyEntry{}, err
	}
	return historyEntry{Key: st.Key, Bytes: storedBodyBytes(one[0])}, nil
}

// commitLocked writes the index: the newest MaxStoredHistory exchanges, within the size limit. The files of those left
// out are removed.
func (s *SessionStore) commitLocked(idx historyIndexFile) error {
	slices.SortFunc(idx.Entries, func(a, b historyEntry) int { return strings.Compare(b.Key, a.Key) }) // newest first
	var first error
	for _, old := range idx.Entries[min(len(idx.Entries), MaxStoredHistory):] {
		if err := s.removeExchangeFile(old.Key); err != nil && first == nil {
			first = err
		}
	}
	idx.Entries = idx.Entries[:min(len(idx.Entries), MaxStoredHistory)]
	if err := s.keepWithinBudget(&idx); err != nil && first == nil {
		first = err
	}
	if err := s.write(historyIndex, idx); err != nil {
		return err
	}
	return first
}

func storedBodyBytes(st StoredExchange) int {
	if st.Record == nil {
		return 0
	}
	return len(st.Record.Body.Text) + len(st.Record.Body.Base64)
}

// keepWithinBudget takes the bodies out of the oldest stored exchanges once the newer ones use up the budget.
func (s *SessionStore) keepWithinBudget(idx *historyIndexFile) error {
	used := 0
	var first error
	for i, e := range idx.Entries { // newest first
		if used+e.Bytes <= maxStoredBodyBytes || e.Bytes == 0 {
			used += e.Bytes
			continue
		}
		var st StoredExchange
		if err := s.read(exchangeFile(e.Key), &st); err != nil {
			if first == nil {
				first = err
			}
			continue
		}
		items := []StoredExchange{st}
		budgetBodies(items, 0, maxStoredBody) // nothing is left of the budget
		if err := s.write(exchangeFile(e.Key), items[0]); err != nil && first == nil {
			first = err
		}
		idx.Entries[i].Bytes = 0
	}
	return first
}

// RemoveExchanges removes stored exchanges by their keys; one that is not stored changes nothing.
func (s *SessionStore) RemoveExchanges(keys ...string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	idx, _ := s.readIndexLocked()
	var first error
	for _, key := range keys {
		if err := s.removeExchangeFile(key); err != nil && first == nil {
			first = err
		}
	}
	idx.Entries = slices.DeleteFunc(idx.Entries, func(e historyEntry) bool { return slices.Contains(keys, e.Key) })
	if err := s.write(historyIndex, idx); err != nil {
		return err
	}
	return first
}

// ClearExchanges removes the whole stored history, and the file of older versions.
func (s *SessionStore) ClearExchanges() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.RemoveAll(filepath.Join(s.dir, historyFolder)); err != nil {
		return fmt.Errorf("removing %s: %w", historyFolder, err)
	}
	return nil
}

func (s *SessionStore) removeExchangeFile(key string) error {
	if err := os.Remove(filepath.Join(s.dir, exchangeFile(key))); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("removing %s: %w", exchangeFile(key), err)
	}
	return nil
}

// LoadHistory reads the stored response history, newest first. A file of an older version (history.json) is moved into
// the new layout first. A stored exchange that cannot be read is left out and reported; the others are returned.
func (s *SessionStore) LoadHistory() ([]StoredExchange, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := s.migrateHistory(); err != nil {
		return nil, err
	}
	idx, indexErr := s.readIndexLocked()
	var out []StoredExchange
	var errs []error
	if indexErr != nil {
		errs = append(errs, indexErr)
	}
	for _, e := range idx.Entries {
		var st StoredExchange
		if err := s.read(exchangeFile(e.Key), &st); err != nil {
			errs = append(errs, err)
			continue
		}
		st.Key = e.Key
		out = append(out, st)
	}
	return out, errors.Join(errs...)
}

// readIndexLocked reads the index. A missing index is rebuilt from the files that are there (nothing stored is an empty
// index); a damaged one is too, and the damage is reported with the rebuilt index.
func (s *SessionStore) readIndexLocked() (historyIndexFile, error) {
	var idx historyIndexFile
	err := s.read(historyIndex, &idx)
	if err == nil && idx.Entries != nil {
		return idx, nil
	}
	rebuilt := s.scanHistory()
	if err == nil && len(rebuilt.Entries) == 0 {
		return idx, nil
	}
	return rebuilt, err
}

// scanHistory lists the exchange files that are in the folder, newest first, with their sizes standing for their bodies.
func (s *SessionStore) scanHistory() historyIndexFile {
	var idx historyIndexFile
	files, err := os.ReadDir(filepath.Join(s.dir, historyFolder))
	if err != nil {
		return idx
	}
	for _, f := range files {
		key, ok := strings.CutSuffix(f.Name(), ".json")
		if !ok || f.IsDir() || key == "index" {
			continue
		}
		info, err := f.Info()
		if err != nil {
			continue
		}
		idx.Entries = append(idx.Entries, historyEntry{Key: key, Bytes: int(info.Size())})
	}
	slices.SortFunc(idx.Entries, func(a, b historyEntry) int { return strings.Compare(b.Key, a.Key) })
	return idx
}

// migrateHistory moves the history.json of an older version into the folder, once: each exchange becomes a file of its
// own (the oldest first, so the index comes out newest first), and the old file is removed. A damaged old file is
// reported and left alone.
func (s *SessionStore) migrateHistory() error {
	path := filepath.Join(s.dir, oldHistoryFile)
	if _, err := os.Stat(path); err != nil {
		return nil // nothing to move
	}
	if _, err := os.Stat(filepath.Join(s.dir, historyIndex)); err == nil {
		_ = os.Remove(path) // moved before, and the removal did not finish
		return nil
	}
	var old []StoredExchange
	if err := s.read(oldHistoryFile, &old); err != nil {
		return err
	}
	idx := historyIndexFile{Entries: []historyEntry{}}
	for _, st := range old {
		entry, err := s.writeExchange(st)
		if err != nil {
			return fmt.Errorf("moving %s: %w", oldHistoryFile, err)
		}
		idx.Entries = append(idx.Entries, entry)
	}
	if err := s.commitLocked(idx); err != nil { // the index comes last: until it is there, the move starts again
		return fmt.Errorf("moving %s: %w", oldHistoryFile, err)
	}
	if err := os.Remove(path); err != nil {
		return fmt.Errorf("removing %s: %w", oldHistoryFile, err)
	}
	return nil
}

// HistoryJournal collects the changes to the stored history that the session writer applies, in the order they were
// made. The writer keeps only the newest write queued under a name, so the changes are held here and any queued write
// applies all of them.
type HistoryJournal struct {
	store *SessionStore
	mu    sync.Mutex
	ops   []func() error
}

// NewHistoryJournal returns a journal over store.
func NewHistoryJournal(store *SessionStore) *HistoryJournal { return &HistoryJournal{store: store} }

func (j *HistoryJournal) push(op func() error) {
	j.mu.Lock()
	defer j.mu.Unlock()
	j.ops = append(j.ops, op)
}

// Add notes that an exchange is to be stored.
func (j *HistoryJournal) Add(st StoredExchange) {
	j.push(func() error { return j.store.AppendExchange(st) })
}

// Remove notes that stored exchanges are to be removed.
func (j *HistoryJournal) Remove(keys []string) {
	j.push(func() error { return j.store.RemoveExchanges(keys...) })
}

// Clear notes that the whole stored history is to be removed.
func (j *HistoryJournal) Clear() { j.push(j.store.ClearExchanges) }

// Flush applies the changes noted so far, in order, and returns the first error; the rest are still tried.
func (j *HistoryJournal) Flush() error {
	j.mu.Lock()
	ops := j.ops
	j.ops = nil
	j.mu.Unlock()
	var first error
	for _, op := range ops {
		if err := op(); err != nil && first == nil {
			first = err
		}
	}
	return first
}
