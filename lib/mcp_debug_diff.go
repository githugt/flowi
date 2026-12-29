// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/schemainfer"
)

// Limits of a diff: it lists what differs, never all of a large payload.
const (
	dbgDiffLimit  = 20  // differences listed when the call gives no limit
	dbgDiffMax    = 100 // the most a call may ask for
	dbgDiffKeep   = 500 // differences collected before only counting
	dbgValueWidth = 120 // a value is cut here; a longer one keeps both sides under a handle
	dbgHandles    = 5   // handles made for long values in one diff
)

// dbgItem is one difference: before and after are the values as short text.
type dbgItem struct {
	Path   string `json:"path"`
	Kind   string `json:"kind"` // changed, added or removed
	Before string `json:"before,omitempty"`
	After  string `json:"after,omitempty"`
	Note   string `json:"note,omitempty"`
	Handle string `json:"handle,omitempty"`
}

// dbgDiffer collects differences. Meta items (status, timing) are always listed; the rest are cut at the limit.
type dbgDiffer struct {
	m        *mcpTools
	label    string
	meta     []dbgItem
	items    []dbgItem
	counts   map[string]int
	redacted int
	handles  int
}

func newDbgDiffer(m *mcpTools, label string) *dbgDiffer {
	return &dbgDiffer{m: m, label: label, counts: map[string]int{}}
}

// dbgText shows a value as short text: a string as it is, anything else as JSON.
func dbgText(v any) string {
	if s, ok := v.(string); ok {
		return s
	}
	data, err := json.Marshal(v)
	if err != nil {
		return fmt.Sprint(v)
	}
	return string(data)
}

func dbgTypeName(v any) string {
	switch v.(type) {
	case nil:
		return "null"
	case string:
		return "string"
	case bool:
		return "boolean"
	case float64, int, int64:
		return "number"
	case []any:
		return "array"
	}
	return "object"
}

// add records one difference. key is the last part of the path: a credential-named field is shown as redacted.
func (df *dbgDiffer) add(path, key, kind string, before, after any) {
	it := dbgItem{Path: path, Kind: kind}
	b, a := dbgText(before), dbgText(after)
	if key != "" && importers.SensitiveHeader(key) {
		df.redacted++
		b, a = importers.Redacted, importers.Redacted
	}
	switch kind {
	case "added":
		it.After = a
	case "removed":
		it.Before = b
	default:
		it.Before, it.After = b, a
	}
	if kind == "changed" && dbgTypeName(before) != dbgTypeName(after) {
		it.Note = "type " + dbgTypeName(before) + " to " + dbgTypeName(after)
	}
	df.keep(&it, before, after)
}

// keep cuts long values, and keeps both sides of a long one under a handle for the first few.
func (df *dbgDiffer) keep(it *dbgItem, before, after any) {
	df.counts[it.Kind]++
	long := len([]rune(it.Before)) > dbgValueWidth || len([]rune(it.After)) > dbgValueWidth
	if long && df.handles < dbgHandles && it.Before != importers.Redacted {
		pair, err := json.Marshal(map[string]any{"before": before, "after": after})
		if err == nil {
			if h, ok := df.m.blobs.Put("difference at "+it.Path+" of "+df.label, "application/json", []byte(df.m.mask.String(string(pair)))); ok {
				it.Handle = h
				df.handles++
			}
		}
	}
	it.Before, it.After = dbgClip(it.Before, dbgValueWidth), dbgClip(it.After, dbgValueWidth)
	if len(df.items) < dbgDiffKeep {
		df.items = append(df.items, *it)
	}
}

// json compares two decoded JSON values at path.
func (df *dbgDiffer) json(path string, a, b any) {
	switch x := a.(type) {
	case map[string]any:
		if y, ok := b.(map[string]any); ok {
			df.object(path, x, y)
			return
		}
	case []any:
		if y, ok := b.([]any); ok {
			df.array(path, x, y)
			return
		}
	}
	if !dbgSame(a, b) {
		df.add(path, dbgLastKey(path), "changed", a, b)
	}
}

func dbgSame(a, b any) bool {
	x, _ := json.Marshal(a)
	y, _ := json.Marshal(b)
	return string(x) == string(y)
}

func dbgLastKey(path string) string {
	if i := strings.LastIndexAny(path, ".]"); i >= 0 {
		return strings.Trim(path[i+1:], "[]")
	}
	return path
}

func (df *dbgDiffer) object(path string, a, b map[string]any) {
	keys := make([]string, 0, len(a)+len(b))
	for k := range a {
		keys = append(keys, k)
	}
	for k := range b {
		if _, ok := a[k]; !ok {
			keys = append(keys, k)
		}
	}
	slices.Sort(keys)
	for _, k := range keys {
		av, inA := a[k]
		bv, inB := b[k]
		p := path + "." + k
		switch {
		case inA && inB:
			df.json(p, av, bv)
		case inA:
			df.add(p, k, "removed", av, nil)
		default:
			df.add(p, k, "added", nil, bv)
		}
	}
}

func (df *dbgDiffer) array(path string, a, b []any) {
	for i := range max(len(a), len(b)) {
		p := path + "[" + strconv.Itoa(i) + "]"
		switch {
		case i >= len(a):
			df.add(p, "", "added", nil, b[i])
		case i >= len(b):
			df.add(p, "", "removed", a[i], nil)
		default:
			df.json(p, a[i], b[i])
		}
	}
}

// body compares two bodies: JSON field by field, anything else as text.
func (df *dbgDiffer) body(a, b engine.Body) {
	pa, pb := a.Parsed(), b.Parsed()
	if pa != nil && pb != nil {
		df.json("$", pa, pb)
		return
	}
	if a.Dropped != "" || b.Dropped != "" || a.Base64 != "" || b.Base64 != "" {
		if a.SHA256 != b.SHA256 || a.Size != b.Size {
			df.add("body", "", "changed", fmt.Sprintf("%d bytes", a.Size), fmt.Sprintf("%d bytes", b.Size))
		}
		return
	}
	if a.Text == b.Text {
		return
	}
	la, lb := strings.Split(a.Text, "\n"), strings.Split(b.Text, "\n")
	for i := range max(len(la), len(lb)) {
		x, y := "", ""
		if i < len(la) {
			x = la[i]
		}
		if i < len(lb) {
			y = lb[i]
		}
		if x != y {
			df.add(fmt.Sprintf("body line %d", i+1), "", "changed", x, y)
			df.counts["lines"] = len(la) + len(lb)
			return
		}
	}
}

// headers compares response headers by name; the ones that differ on every response are left out.
func (df *dbgDiffer) headers(a, b []engine.Header) {
	noise := []string{"date", "age", "content-length", "x-request-id", "request-id", "x-correlation-id", "server-timing"}
	index := func(l []engine.Header) map[string]string {
		out := map[string]string{}
		for _, h := range l {
			if n := strings.ToLower(h.Name); !slices.Contains(noise, n) {
				out[n] = h.Value
			}
		}
		return out
	}
	x, y := index(a), index(b)
	names := make([]string, 0, len(x)+len(y))
	for n := range x {
		names = append(names, n)
	}
	for n := range y {
		if _, ok := x[n]; !ok {
			names = append(names, n)
		}
	}
	slices.Sort(names)
	for _, n := range names {
		av, inA := x[n]
		bv, inB := y[n]
		switch {
		case inA && inB && av != bv:
			df.add("header "+n, n, "changed", av, bv)
		case inA && !inB:
			df.add("header "+n, n, "removed", av, nil)
		case !inA && inB:
			df.add("header "+n, n, "added", nil, bv)
		}
	}
}

// metaChange records a status or timing change at the head of the list.
func (df *dbgDiffer) metaChange(path, before, after string) {
	if before != after {
		df.meta = append(df.meta, dbgItem{Path: path, Kind: "changed", Before: before, After: after})
	}
}

// timing reports a time only when it moved enough to mean something: by half and by 50 ms.
func (df *dbgDiffer) timing(path string, a, b time.Duration) {
	if a <= 0 || b <= 0 {
		return
	}
	lo, hi := min(a, b), max(a, b)
	if hi-lo >= 50*time.Millisecond && hi*2 >= lo*3 {
		df.meta = append(df.meta, dbgItem{Path: path, Kind: "changed", Before: a.Round(time.Millisecond).String(), After: b.Round(time.Millisecond).String()})
	}
}

type dbgDiffOut struct {
	Subject     string         `json:"subject"`
	Compared    map[string]any `json:"compared"`
	Identical   bool           `json:"identical,omitempty"`
	Differences []dbgItem      `json:"differences,omitempty"`
	Total       int            `json:"total"`
	Redacted    int            `json:"redacted_fields,omitempty"`
	Omitted     map[string]any `json:"omitted,omitempty"`
	Next        []mcp.Next     `json:"next,omitempty"`
}

// out orders the differences (meta first, then changed, added, removed) and cuts them at limit.
func (df *dbgDiffer) out(subject string, compared map[string]any, limit int) dbgDiffOut {
	rank := map[string]int{"changed": 0, "added": 1, "removed": 2}
	slices.SortStableFunc(df.items, func(a, b dbgItem) int { return rank[a.Kind] - rank[b.Kind] })
	all := append(slices.Clone(df.meta), df.items...)
	res := dbgDiffOut{Subject: subject, Compared: compared, Total: len(df.meta) + df.counts["changed"] + df.counts["added"] + df.counts["removed"], Redacted: df.redacted}
	res.Identical = res.Total == 0
	res.Differences = all[:min(len(all), max(limit, len(df.meta)))]
	if res.Total > len(res.Differences) {
		res.Omitted = dbgOmit(nil, "differences", res.Total-len(res.Differences), "call again with a larger limit, or give a narrower request")
	}
	return res
}

type dbgDiffArgs struct {
	Request, Flow, Against string
	A, B                   *int
	Limit                  int
}

func (d *dbgKit) diff(_ context.Context, raw json.RawMessage) (mcp.Result, error) {
	var a dbgDiffArgs
	if f := decodeArgs(raw, &a); f != nil {
		return mcp.Result{}, f
	}
	if f := dbgOneOf(a.Request, a.Flow); f != nil {
		return mcp.Result{}, f
	}
	if a.Against == "" {
		a.Against = "history"
	}
	if a.Against != "history" && a.Flow != "" {
		return mcp.Result{}, mcp.Fail(mcp.CodeInvalidArguments, "against=%s is for a request: a flow has no saved example or schema", a.Against).Suggesting("history")
	}
	if a.Limit <= 0 {
		a.Limit = dbgDiffLimit
	}
	a.Limit = min(a.Limit, dbgDiffMax)
	c, f := d.m.scope.pinned()
	if f != nil {
		return mcp.Result{}, f
	}
	if a.Request != "" {
		return d.diffRequest(c, a)
	}
	return d.diffFlow(c, a)
}

// pick returns the indexes to compare: the explicit ones, or the last two (the older is 1, the newer 0).
func dbgPick(a, b *int, n int, what string) (older, newer int, f *mcp.Failure) {
	older, newer = 1, 0
	if a != nil {
		older = *a
	}
	if b != nil {
		newer = *b
	}
	for _, i := range []int{older, newer} {
		if i < 0 || i >= n {
			valid := make([]string, 0, n)
			for k := range n {
				valid = append(valid, strconv.Itoa(k))
			}
			return 0, 0, mcp.Fail(mcp.CodeInvalidArguments, "there is no record %d: %d %s recorded (0 is the newest)", i, n, what).Suggesting(valid...)
		}
	}
	return older, newer, nil
}

func (d *dbgKit) diffRequest(c model.Collection, a dbgDiffArgs) (mcp.Result, error) {
	m := d.m
	target, f := m.request(c, a.Request)
	if f != nil {
		return mcp.Result{}, f
	}
	_, r, err := m.w.requestFor(target)
	if err != nil {
		return mcp.Result{}, err
	}
	hist := d.sendHistory(target, r.Path)
	if a.Against != "history" {
		return d.diffAgainst(target, r, hist, a)
	}
	if len(hist) < 2 {
		fl := mcp.Fail(mcp.CodeNotFound, "%d send(s) of %s recorded: a diff needs two", len(hist), r.Path)
		return mcp.Result{}, m.next(fl, "flowi_send", map[string]any{"request": r.Path}, "send it, then diff after the next send")
	}
	older, newer, f := dbgPick(a.A, a.B, len(hist), "send(s) of "+r.Path+" are")
	if f != nil {
		return mcp.Result{}, f
	}
	x, y := hist[older], hist[newer]
	df := newDbgDiffer(m, r.Path)
	d.compareSends(df, x, y)
	out := df.out("request "+r.Path, map[string]any{"a": dbgSide(older, x), "b": dbgSide(newer, y)}, a.Limit)
	return m.result("diff of "+r.Path, out)
}

func dbgSide(i int, e dbgSend) map[string]any {
	side := map[string]any{"index": i, "at": e.At.UTC().Format(time.RFC3339)}
	if e.Env != "" {
		side["env"] = e.Env
	}
	if e.Record != nil && !e.Record.HasMessages() {
		side["status"] = e.Record.Status
	}
	if e.Saved {
		side["saved"] = true
	}
	return side
}

// compareSends puts the differences between two sends into df.
func (d *dbgKit) compareSends(df *dbgDiffer, x, y dbgSend) {
	df.metaChange("env", x.Env, y.Env)
	df.metaChange("outcome", dbgStatusOf(x), dbgStatusOf(y))
	if x.Record == nil || y.Record == nil {
		if x.Record != y.Record {
			df.meta = append(df.meta, dbgItem{Path: "response", Kind: "changed", Before: dbgHas(x.Record), After: dbgHas(y.Record)})
		}
		return
	}
	a, b := x.Record, y.Record
	df.metaChange("status", strconv.Itoa(a.Status), strconv.Itoa(b.Status))
	df.timing("time", a.Timings.Total, b.Timings.Total)
	df.metaChange("url", a.Request.URL, b.Request.URL)
	df.headers(a.Header, b.Header)
	df.body(a.Body, b.Body)
}

func dbgHas(rec *engine.Record) string {
	if rec == nil {
		return "no response"
	}
	return "a response"
}

// diffAgainst checks the response a send got with what the request keeps for that status: a pinned example, or the
// schema learned or imported for it.
func (d *dbgKit) diffAgainst(t RequestTarget, r model.Request, hist []dbgSend, a dbgDiffArgs) (mcp.Result, error) {
	m := d.m
	i := 0
	if a.A != nil {
		i = *a.A
	}
	if i < 0 || i >= len(hist) {
		fl := mcp.Fail(mcp.CodeNotFound, "no send %d of %s recorded (%d recorded): there is no response to check", i, r.Path, len(hist))
		return mcp.Result{}, m.next(fl, "flowi_send", map[string]any{"request": r.Path}, "send it first")
	}
	e := hist[i]
	if e.Record == nil || e.Record.HasMessages() {
		return mcp.Result{}, mcp.Fail(mcp.CodeNotFound, "send %d of %s has no HTTP response to check", i, r.Path)
	}
	rec := e.Record
	df := newDbgDiffer(m, r.Path)
	compared := map[string]any{"response": dbgSide(i, e), "against": a.Against}
	if a.Against == "schema" {
		schema, src, ok := m.w.Schemas().For(t, rec.Version, SchemaPart{Kind: "response", Status: rec.Status})
		if !ok {
			return mcp.Result{}, mcp.Fail(mcp.CodeNotFound, "no response schema is stored for status %d of version %s of %s", rec.Status, rec.Version, r.Path).Suggesting("example")
		}
		compared["schema"] = string(src)
		for _, x := range schemainfer.Drift(schema, rec.Body.Parsed()) {
			switch x.Kind {
			case schemainfer.DriftNew:
				df.add(x.Path, dbgLastKey(x.Path), "added", nil, "not in the schema")
			case schemainfer.DriftMissing:
				df.add(x.Path, dbgLastKey(x.Path), "removed", "required by the schema", nil)
			default:
				df.add(x.Path, dbgLastKey(x.Path), "changed", "in the schema", x.Detail)
			}
		}
		return m.result("diff of "+r.Path, df.out("request "+r.Path+" against its schema", compared, a.Limit))
	}
	ex, name, ok := d.exampleFor(t, rec)
	if !ok {
		return mcp.Result{}, mcp.Fail(mcp.CodeNotFound, "no example is saved for status %d of %s", rec.Status, r.Path).Suggesting("schema")
	}
	compared["example"] = name
	df.metaChange("status", strconv.Itoa(ex.Status), strconv.Itoa(rec.Status))
	if p := rec.Body.Parsed(); p != nil && ex.Body != nil {
		df.json("$", ex.Body, p)
	} else {
		df.body(engine.Body{Text: dbgText(ex.Body)}, rec.Body)
	}
	return m.result("diff of "+r.Path, df.out("request "+r.Path+" against its example", compared, a.Limit))
}

// dbgExample is a pinned example as the file keeps it.
type dbgExample struct {
	Version string `json:"version"`
	Status  int    `json:"status"`
	Body    any    `json:"body"`
}

// exampleFor reads the pinned example for the status of rec, the one of its version first.
func (d *dbgKit) exampleFor(t RequestTarget, rec *engine.Record) (dbgExample, string, bool) {
	stored, err := d.m.w.Responses().Stored(t)
	if err != nil {
		return dbgExample{}, "", false
	}
	var best *StoredResponse
	for i, s := range stored {
		if s.Kind != StoredExample || s.Status != rec.Status {
			continue
		}
		if best == nil || s.Version == rec.Version {
			best = &stored[i]
		}
	}
	if best == nil {
		return dbgExample{}, "", false
	}
	file, err := d.m.w.storedFile(t, StoredExample, best.Version, best.Name)
	if err != nil {
		return dbgExample{}, "", false
	}
	data, err := os.ReadFile(file) //nolint:gosec // storedFile checked every part of the name
	if err != nil {
		return dbgExample{}, "", false
	}
	var ex dbgExample
	if json.Unmarshal(data, &ex) != nil {
		return dbgExample{}, "", false
	}
	return ex, best.Name, true
}

func (d *dbgKit) diffFlow(c model.Collection, a dbgDiffArgs) (mcp.Result, error) {
	m := d.m
	target, f := m.flow(c, a.Flow)
	if f != nil {
		return mcp.Result{}, f
	}
	_, fl, err := m.w.flowFor(target)
	if err != nil {
		return mcp.Result{}, err
	}
	hist := d.runHistory(target)
	if len(hist) < 2 {
		fe := mcp.Fail(mcp.CodeNotFound, "%d saved run(s) of %s: a diff needs two", len(hist), fl.Path)
		return mcp.Result{}, m.next(fe, "flowi_run_flow", map[string]any{"flow": fl.Path}, "run it, then diff after the next run")
	}
	older, newer, f := dbgPick(a.A, a.B, len(hist), "run(s) of "+fl.Path+" are")
	if f != nil {
		return mcp.Result{}, f
	}
	x, err := d.loadRun(hist[older])
	if err != nil {
		return mcp.Result{}, err
	}
	y, err := d.loadRun(hist[newer])
	if err != nil {
		return mcp.Result{}, err
	}
	df := newDbgDiffer(m, fl.Path)
	df.metaChange("env", x.Env, y.Env)
	df.metaChange("status", x.Status, y.Status)
	df.timing("time", time.Duration(x.DurationMS)*time.Millisecond, time.Duration(y.DurationMS)*time.Millisecond)
	d.compareSteps(df, x, y)
	side := func(i int, s RunSummary) map[string]any {
		return map[string]any{"index": i, "id": s.ID, "at": s.Started.UTC().Format(time.RFC3339), "env": s.Env, "status": s.Status}
	}
	out := df.out("flow "+fl.Path, map[string]any{"a": side(older, hist[older]), "b": side(newer, hist[newer])}, a.Limit)
	return m.result("diff of "+fl.Path, out)
}

// compareSteps puts the steps whose outcome, time or outputs differ into df, steps that changed outcome first.
func (d *dbgKit) compareSteps(df *dbgDiffer, x, y dbgDoc) {
	by := func(doc dbgDoc) map[string]dbgNode {
		out := map[string]dbgNode{}
		for _, n := range doc.steps() {
			out[n.Path] = n
		}
		return out
	}
	bx, by2 := by(x), by(y)
	var paths []string
	for _, n := range y.steps() {
		paths = append(paths, n.Path)
	}
	for _, n := range x.steps() {
		if _, ok := by2[n.Path]; !ok {
			paths = append(paths, n.Path)
		}
	}
	for _, p := range paths {
		nx, inX := bx[p]
		ny, inY := by2[p]
		switch {
		case !inX:
			df.add("step "+p, "", "added", nil, ny.Status)
		case !inY:
			df.add("step "+p, "", "removed", nx.Status, nil)
		case nx.Status != ny.Status:
			df.meta = append(df.meta, dbgItem{Path: "step " + p, Kind: "changed", Before: nx.Status, After: ny.Status})
		default:
			df.timing("step "+p+" time", time.Duration(nx.DurationMS)*time.Millisecond, time.Duration(ny.DurationMS)*time.Millisecond)
			df.json("step "+p+" outputs", nx.Outputs, ny.Outputs)
		}
	}
}
