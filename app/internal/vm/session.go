// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"mime"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"sync"
	"time"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// welcomeMarker is the file whose presence says the first run is over.
const welcomeMarker = "welcome-shown.json"

// versionMarker holds the version whose release notes were last shown.
const versionMarker = "version-seen.json"

const (
	sessionDirMode  = 0o700
	sessionFileMode = 0o600 // histories hold response bodies
)

// SessionStore keeps what carries over between sessions as small JSON files
// in one directory: the open tabs, and (when the user wants it) the run log
// and the response history. Its methods block on the disk: call them through
// a Worker.
type SessionStore struct {
	dir string
	mu  sync.Mutex // the history's files and index change together
}

// NewSessionStore keeps the session in dir, created when first written.
func NewSessionStore(dir string) *SessionStore { return &SessionStore{dir: dir} }

// SaveTabs stores the node ids of the open tabs.
func (s *SessionStore) SaveTabs(ids []string) error { return s.write("tabs.json", ids) }

// LoadTabs reads the stored tabs; a missing file is an empty list, a damaged
// one an error and an empty list.
func (s *SessionStore) LoadTabs() ([]string, error) {
	var out []string
	return out, s.read("tabs.json", &out)
}

// TabGroup is a group of open tabs as it is kept: its look, and the rows of its tabs in tab order.
type TabGroup struct {
	ID        string   `json:"id"`
	Name      string   `json:"name"`
	Colour    string   `json:"colour"`
	Collapsed bool     `json:"collapsed"`
	Rows      []string `json:"rows"`
}

// SaveTabGroups stores the groups of the open tabs.
func (s *SessionStore) SaveTabGroups(groups []TabGroup) error {
	return s.write("tabgroups.json", groups)
}

// LoadTabGroups reads the stored groups; a missing file is no groups, a damaged one an error and no groups.
func (s *SessionStore) LoadTabGroups() ([]TabGroup, error) {
	var out []TabGroup
	return out, s.read("tabgroups.json", &out)
}

// WelcomeShown reports whether the welcome page was opened on an earlier run. A missing marker means it was not.
func (s *SessionStore) WelcomeShown() (bool, error) {
	_, err := os.Stat(filepath.Join(s.dir, welcomeMarker))
	if errors.Is(err, fs.ErrNotExist) {
		return false, nil
	}
	if err != nil {
		return false, fmt.Errorf("reading %s: %w", welcomeMarker, err)
	}
	return true, nil
}

// MarkWelcomeShown remembers that the welcome page was opened, so later runs open the home page instead.
func (s *SessionStore) MarkWelcomeShown() error { return s.write(welcomeMarker, true) }

// SeenVersion is the version of the build that last showed its release notes ("" before the first launch).
func (s *SessionStore) SeenVersion() (string, error) {
	var v string
	return v, s.read(versionMarker, &v)
}

// MarkVersionSeen remembers that the notes of version were shown.
func (s *SessionStore) MarkVersionSeen(version string) error { return s.write(versionMarker, version) }

// SaveLog stores the run log's lines.
func (s *SessionStore) SaveLog(lines []string) error { return s.write("log.json", lines) }

// LoadLog reads the stored run log lines.
func (s *SessionStore) LoadLog() ([]string, error) {
	var out []string
	return out, s.read("log.json", &out)
}

// DropHistory removes the stored run log and history (the setting that keeps
// them is off, so they should not linger).
func (s *SessionStore) DropHistory() error {
	var first error
	for _, name := range []string{"log.json", oldHistoryFile} {
		if err := os.Remove(filepath.Join(s.dir, name)); err != nil && !errors.Is(err, fs.ErrNotExist) && first == nil {
			first = fmt.Errorf("removing %s: %w", name, err)
		}
	}
	if err := s.ClearExchanges(); err != nil && first == nil {
		first = err
	}
	return first
}

func (s *SessionStore) read(name string, into any) error {
	data, err := os.ReadFile(filepath.Join(s.dir, name))
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("reading %s: %w", name, err)
	}
	if err := json.Unmarshal(data, into); err != nil {
		return fmt.Errorf("%s is damaged and was ignored: %w", name, err)
	}
	return nil
}

// write replaces the file whole (a temporary file, then a rename), so a
// crash leaves the old content rather than half of the new.
func (s *SessionStore) write(name string, v any) error {
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Errorf("encoding %s: %w", name, err)
	}
	path := filepath.Join(s.dir, name)
	if err := os.MkdirAll(filepath.Dir(path), sessionDirMode); err != nil {
		return fmt.Errorf("creating %s: %w", filepath.Dir(path), err)
	}
	tmp, err := os.CreateTemp(filepath.Dir(path), filepath.Base(name)+".*")
	if err != nil {
		return fmt.Errorf("writing %s: %w", name, err)
	}
	defer func() { _ = os.Remove(tmp.Name()) }() // gone already after a successful rename
	if err := tmp.Chmod(sessionFileMode); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("writing %s: %w", name, err)
	}
	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("writing %s: %w", name, err)
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("writing %s: %w", name, err)
	}
	return os.Rename(tmp.Name(), path)
}

// StoredExchange is an Exchange as kept on disk: the record is already
// masked of secrets by the library.
type StoredExchange struct {
	Key        string         `json:"-"` // the file it is kept in; not part of the file
	ID         int            `json:"id"`
	At         time.Time      `json:"at"`
	Title      string         `json:"title"`
	Collection model.ID       `json:"collection"`
	Request    model.ID       `json:"request"`
	Version    string         `json:"version"`
	RunID      string         `json:"run_id"`
	Status     engine.Status  `json:"status"`
	Record     *engine.Record `json:"record,omitempty"`
}

// StoredOf is an exchange as it is kept on disk.
func StoredOf(ex Exchange) StoredExchange {
	return StoredExchange{Key: ex.Key, ID: ex.ID, At: ex.At, Title: ex.Title, Collection: ex.Target.Collection, Request: ex.Target.Request,
		Version: ex.Version, RunID: ex.Result.RunID, Status: ex.Result.Status, Record: ex.Result.Record}
}

const (
	maxStoredBody      = 256 << 10 // a response body over this is not stored
	maxStoredBodyBytes = 64 << 20  // the bodies of the whole history together
)

// budgetBodies leaves out the content of response bodies the stored history should not carry: any over one, and
// the oldest ones once the newer ones use up budget. Items are newest first. The record is copied before it is
// changed, so the history in memory keeps its bodies; metadata, size and digest stay, and Dropped says why.
//
// Before: the history was limited by count alone, so 50 responses of 1 MiB were rewritten into history.json on
// every send.
func budgetBodies(items []StoredExchange, budget, one int) {
	used := 0
	for i := range items {
		rec := items[i].Record
		if rec == nil {
			continue
		}
		n := len(rec.Body.Text) + len(rec.Body.Base64)
		why := ""
		switch {
		case n > one:
			why = fmt.Sprintf("over %d KiB", one>>10)
		case used+n > budget:
			why = "history over its size limit"
		}
		if why == "" {
			used += n
			continue
		}
		cp := *rec
		cp.Body = cp.Body.WithoutTree()
		cp.Body.Text, cp.Body.Base64, cp.Body.Dropped = "", "", why
		items[i].Record = &cp
	}
}

// withoutParsedJSON is rec without the parsed copy of a JSON body that its text already holds. The record is copied
// before it is changed, so the history in memory keeps its parsed tree.
//
// Before: Body.JSON was written next to Body.Text and was not counted in the budget, so a JSON body took about twice
// the room in history.json that the budget allowed for it.
func withoutParsedJSON(rec *engine.Record) *engine.Record {
	if rec == nil {
		return rec
	}
	cp := *rec
	if cp.Body.Text != "" {
		cp.Body = cp.Body.WithoutTree() // a received body's tree is lazy: asking whether it has one would parse it
	}
	if b := cp.Request.Body; b != nil && b.Text != "" {
		nb := b.WithoutTree()
		cp.Request.Body = &nb
	}
	return &cp
}

// reparseJSON puts back the parsed tree of a JSON body that was stored as text only. History files of older versions
// carry the tree; they are left as they are.
func reparseJSON(rec *engine.Record) {
	if rec == nil {
		return
	}
	restoreJSON(&rec.Body, rec.Body.ContentType)
	if b := rec.Request.Body; b != nil {
		restoreJSON(b, b.ContentType)
	}
}

func restoreJSON(b *engine.Body, contentType string) {
	if b.Parsed() != nil || b.Text == "" || b.ParseErr != "" || b.Dropped != "" {
		return
	}
	media, _, err := mime.ParseMediaType(contentType)
	if err != nil || (media != "application/json" && !strings.HasSuffix(media, "+json")) {
		return
	}
	dec := json.NewDecoder(strings.NewReader(b.Text))
	dec.UseNumber()
	var v any
	if dec.Decode(&v) != nil {
		return
	}
	if _, err := dec.Token(); !errors.Is(err, io.EOF) {
		return
	}
	b.JSON = v
}

// Restore adds stored exchanges, newest first, behind what the history
// holds (they are older), at most MaxStoredHistory in all. They get new ids
// after the ones already used, so none collides with an exchange sent while
// the session was being read.
func (h *History) Restore(stored []StoredExchange) {
	room := max(MaxStoredHistory-len(h.items), 0)
	stored = stored[:min(len(stored), room)]
	restored := make([]Exchange, len(stored))
	for i := len(stored) - 1; i >= 0; i-- { // oldest first, so ids grow with age
		st := stored[i]
		reparseJSON(st.Record)
		h.nextID++
		restored[i] = Exchange{ID: h.nextID, At: st.At, Title: st.Title, Target: flowi.RequestTarget{Collection: st.Collection, Request: st.Request},
			Version: st.Version, Result: engine.SendResult{RunID: st.RunID, Status: st.Status, Record: st.Record}, Key: st.Key}
	}
	h.items = append(h.items, restored...)
	h.changed()
}

// Restore puts lines from an earlier session in front of the log.
func (l *RunLog) Restore(lines []string) {
	l.lines = slices.Concat(lines, l.lines)
	l.at = slices.Concat(make([]time.Time, len(lines)), l.at)
	l.refs = slices.Concat(make([]LogRef, len(lines)), l.refs)
	l.total += len(lines)
	l.epoch++
	if over := len(l.lines) - maxLogLines; over > 0 {
		l.lines, l.at, l.refs = l.lines[over:], l.at[over:], l.refs[over:]
	}
	for _, f := range l.onChange {
		f()
	}
}

// MaxStoredHistory bounds the exchanges kept in the history, in memory and on
// disk: they carry response bodies, and every session would otherwise add to
// what the last one left.
const MaxStoredHistory = 50

// SessionWriter writes session files in the background, one at a time and
// only the newest of the writes queued under a name: a stale snapshot can
// never be renamed over a newer one, and a burst of changes is one write.
// Wait returns once the queue is empty (call it when quitting).
type SessionWriter struct {
	onError func(error)
	mu      sync.Mutex
	pending map[string]func() error
	running bool
	done    sync.WaitGroup
}

// NewSessionWriter returns a writer that hands failures to onError, which
// is called from the writer's goroutine.
func NewSessionWriter(onError func(error)) *SessionWriter {
	return &SessionWriter{onError: onError, pending: map[string]func() error{}}
}

// Queue replaces any write still waiting under name with write.
func (s *SessionWriter) Queue(name string, write func() error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.pending[name] = write
	if !s.running {
		s.running = true
		s.done.Add(1)
		go s.drain()
	}
}

// drain runs the queued writes until none is left. It is started by Queue
// and ends by itself, so Wait cannot hang.
func (s *SessionWriter) drain() {
	defer s.done.Done()
	for {
		write := s.next()
		if write == nil {
			return
		}
		if err := write(); err != nil {
			s.onError(err)
		}
	}
}

func (s *SessionWriter) next() func() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	for name, write := range s.pending {
		delete(s.pending, name)
		return write
	}
	s.running = false
	return nil
}

// Wait blocks until every queued write has finished.
func (s *SessionWriter) Wait() { s.done.Wait() }
