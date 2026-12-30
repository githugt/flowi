// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"sync"
	"time"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/report"
)

// What the tools remember of the sends they made. A standalone send leaves no file unless it is saved, and a
// read-only server never saves, so flowi_explain and flowi_diff would have nothing to look at: the sends of this
// session are kept in memory instead, masked as the engine hands them over, and gone when the server stops.
const (
	dbgSendsPerRequest = 10      // the newest sends kept for one request
	dbgRequestsKept    = 50      // how many requests are remembered; the least recently sent go first
	dbgBodyKept        = 1 << 20 // a response body over this is kept as its size and hash only
	dbgSavedKept       = 10      // saved responses read from the data folder for one request
	dbgRunsKept        = 20      // saved runs read for one flow
)

// dbgSend is one send: the one made through a tool in this session, or a response kept in the data folder.
type dbgSend struct {
	At      time.Time
	Env     string
	Saved   bool   // read from the data folder, not made in this session
	Status  string // the engine's status; "" for a saved response, which does not say
	Record  *engine.Record
	Checks  []engine.CheckEval
	Diags   diag.List
	Request model.ID
	Path    string
}

// dbgHistory holds the sends of the session, newest first, by request. It is safe for use by several calls.
type dbgHistory struct {
	mu    sync.Mutex
	sends map[model.ID][]dbgSend
	order []model.ID // by most recent send, oldest first
}

func newDbgHistory() *dbgHistory { return &dbgHistory{sends: map[model.ID][]dbgSend{}} }

// add keeps a finished send of the request id (path is its name) and drops what is over the limits.
func (h *dbgHistory) add(id model.ID, path, env string, at time.Time, res engine.SendResult) {
	e := dbgSend{At: at, Env: env, Status: string(res.Status), Record: dbgTrimRecord(res.Record), Checks: res.Checks, Diags: res.Diags, Request: id, Path: path}
	h.mu.Lock()
	defer h.mu.Unlock()
	h.sends[id] = append([]dbgSend{e}, h.sends[id]...)
	if len(h.sends[id]) > dbgSendsPerRequest {
		h.sends[id] = h.sends[id][:dbgSendsPerRequest]
	}
	h.order = append(slices.DeleteFunc(h.order, func(x model.ID) bool { return x == id }), id)
	for len(h.order) > dbgRequestsKept {
		delete(h.sends, h.order[0])
		h.order = h.order[1:]
	}
}

// session returns the sends made in this session for the request id, newest first.
func (h *dbgHistory) session(id model.ID) []dbgSend {
	h.mu.Lock()
	defer h.mu.Unlock()
	return slices.Clone(h.sends[id])
}

// dbgTrimRecord copies rec for keeping: a body over dbgBodyKept stays as its size and hash, so a download does not
// sit in memory for the whole session.
func dbgTrimRecord(rec *engine.Record) *engine.Record {
	if rec == nil {
		return nil
	}
	out := *rec
	if rec.Body.Size > dbgBodyKept || len(rec.Body.Text)+len(rec.Body.Base64) > dbgBodyKept {
		out.Body = engine.Body{SHA256: rec.Body.SHA256, Size: rec.Body.Size, ContentType: rec.Body.ContentType, Dropped: "over 1 MiB, not kept"}
	}
	return &out
}

// sendHistory is what is known of the sends of request t, newest first: the ones of this session, then the responses
// saved in the data folder that none of them is. Index 0 is the newest, and it is what a history list numbers from.
func (d *dbgKit) sendHistory(t RequestTarget, path string) []dbgSend {
	out := d.h.session(t.Request)
	have := map[string]bool{}
	for _, s := range out {
		if s.Record != nil {
			have[s.Record.ID] = true
		}
	}
	stored, err := d.m.w.Responses().Stored(t)
	if err != nil {
		return out
	}
	saved := slices.DeleteFunc(stored, func(s StoredResponse) bool { return s.Kind != StoredSaved })
	slices.SortStableFunc(saved, func(a, b StoredResponse) int { return b.At.Compare(a.At) })
	for _, s := range saved {
		if len(out) >= dbgSendsPerRequest+dbgSavedKept {
			break
		}
		rec, err := d.m.w.Responses().Record(t, s.Version, s.Name)
		if err != nil || have[rec.ID] || !d.visible(rec.Env) {
			continue
		}
		have[rec.ID] = true // last.json repeats the file of the status it was kept as
		out = append(out, dbgSend{At: s.At, Env: rec.Env, Saved: true, Record: dbgTrimRecord(&rec), Request: t.Request, Path: path})
	}
	return out
}

// dbgDoc is a run report as the tools read it: what a saved run file holds, with the durations the report writes as
// milliseconds. A report is written by the engine and read only here and by the tools that compare runs.
type dbgDoc struct {
	ID         string               `json:"id"`
	Status     string               `json:"status"`
	Env        string               `json:"env"`
	Started    time.Time            `json:"started"`
	DurationMS int64                `json:"duration_ms"`
	Nodes      []dbgNode            `json:"nodes"`
	Warnings   []report.Diagnostic  `json:"warnings"`
	Versions   []report.VersionUse  `json:"versions"`
	Outputs    []report.OutputValue `json:"outputs"`
	Vars       map[string]any       `json:"vars"`
}

type dbgNode struct {
	Path        string              `json:"path"`
	ID          string              `json:"id"`
	Type        string              `json:"type"`
	Status      string              `json:"status"`
	Handled     bool                `json:"handled"`
	Reason      string              `json:"reason"`
	DurationMS  int64               `json:"duration_ms"`
	Outputs     map[string]any      `json:"outputs"`
	Diagnostics []report.Diagnostic `json:"diagnostics"`
	Checks      []report.Check      `json:"checks"`
	Attempts    []struct {
		Status int    `json:"status"`
		Error  string `json:"error"`
	} `json:"attempts"`
	Lanes []dbgLane `json:"lanes"`
}

type dbgLane struct {
	Nodes []dbgNode `json:"nodes"`
}

// dbgDocOf reads a report that is in memory the way a saved one is read.
func dbgDocOf(r report.Run) (dbgDoc, error) {
	data, err := json.Marshal(r)
	if err != nil {
		return dbgDoc{}, fmt.Errorf("encoding the report: %w", err)
	}
	var d dbgDoc
	if err := json.Unmarshal(data, &d); err != nil {
		return dbgDoc{}, fmt.Errorf("reading the report: %w", err)
	}
	return d, nil
}

// runHistory lists the saved runs of flow t that are runs of the flow itself, newest first.
func (d *dbgKit) runHistory(t FlowTarget) []RunSummary {
	all := d.m.w.Runs().List(t, dbgRunsKept)
	return slices.DeleteFunc(all, func(s RunSummary) bool { return !s.Counted() || !d.visible(s.Env) })
}

// visible says whether what was kept from environment env may be read: the server's allowlist, as for a send.
func (d *dbgKit) visible(env string) bool {
	c, f := d.m.scope.pinned()
	return f == nil && d.m.scope.envVisible(c, env)
}

// loadRun reads a saved run's report.
func (d *dbgKit) loadRun(s RunSummary) (dbgDoc, error) {
	data, err := os.ReadFile(s.File) //nolint:gosec // the file was listed by Runs.List from the run folder of the flow
	if err != nil {
		return dbgDoc{}, fmt.Errorf("reading run %s: %w", s.ID, err)
	}
	var doc dbgDoc
	if err := json.Unmarshal(data, &doc); err != nil {
		return dbgDoc{}, fmt.Errorf("reading run %s: %w", s.ID, err)
	}
	return doc, nil
}

// steps lists every node of the run, containers before what they hold, in the order they ran.
func (doc dbgDoc) steps() []dbgNode {
	var out []dbgNode
	var walk func(nodes []dbgNode)
	walk = func(nodes []dbgNode) {
		for _, n := range nodes {
			out = append(out, n)
			for _, l := range n.Lanes {
				walk(l.Nodes)
			}
		}
	}
	walk(doc.Nodes)
	return out
}

// firstFailure is the first step that failed for its own reason: not a container that failed because a step in it
// did, and not a failure the flow's on_error let go on from.
func (doc dbgDoc) firstFailure() (dbgNode, bool) {
	for _, n := range doc.steps() {
		if n.Handled || (n.Status != "failed" && n.Status != "error") {
			continue
		}
		if slices.ContainsFunc(n.Lanes, func(l dbgLane) bool { return slices.ContainsFunc(l.Nodes, dbgFailed) }) {
			continue
		}
		return n, true
	}
	return dbgNode{}, false
}

func dbgFailed(n dbgNode) bool { return !n.Handled && (n.Status == "failed" || n.Status == "error") }
