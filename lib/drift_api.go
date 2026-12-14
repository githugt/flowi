// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/schemainfer"
)

// DriftOptions configure Sending.CheckDrift.
type DriftOptions struct {
	Env    string
	Inputs map[string]string
	Seed   uint64
}

// RequestDrift is what one request version's response, with one status, did against its stored schema.
type RequestDrift struct {
	Request     string // the request's path
	Version     string
	Status      int
	NoSchema    bool                     // no schema is stored for this response yet, so nothing could be compared
	Differences []schemainfer.Difference // what moved, across every call of the run
}

// DriftReport is the result of Sending.CheckDrift.
type DriftReport struct {
	Flow      string
	RunStatus engine.Status // how the run itself ended; a failed run still reports what it did get
	Requests  []RequestDrift
	// seen are the JSON responses the report compared, which Sending.AcceptDrift learns from: accepting is of what was
	// shown, not of a second run.
	seen []engine.Record
}

// Has says whether any request drifted in one of the kinds.
func (r DriftReport) Has(kinds ...schemainfer.DriftKind) bool {
	return slices.ContainsFunc(r.Requests, func(q RequestDrift) bool {
		return slices.ContainsFunc(q.Differences, func(d schemainfer.Difference) bool { return slices.Contains(kinds, d.Kind) })
	})
}

// CheckDrift runs the flow without learning and compares every response with the schema stored for it, then
// lists what moved: new fields, required fields that are gone, fields of another type. The stored schemas are not
// touched, so the next check measures against the same baseline (a normal run widens them as the API changes,
// which is how a baseline is lost). A response with no stored schema is reported as such and does not create one.
func (fa Sending) CheckDrift(ctx context.Context, t FlowTarget, o DriftOptions) (DriftReport, error) {
	w := fa.w

	c, f, err := w.flowFor(t)
	if err != nil {
		return DriftReport{}, err
	}
	res, err := w.runQuietly(ctx, t, RunOptions{Env: o.Env, Inputs: o.Inputs, Seed: o.Seed, SkipSchemas: true, Purpose: engine.PurposeDrift})
	if err != nil {
		return DriftReport{}, err
	}
	rep := DriftReport{Flow: f.Path, RunStatus: res.Status}
	for _, rec := range res.Captured {
		w.addDrift(&rep, c, rec)
	}
	slices.SortFunc(rep.Requests, func(a, b RequestDrift) int {
		return strings.Compare(a.Request+"\x00"+a.Version, b.Request+"\x00"+b.Version)
	})
	return rep, nil
}

// CheckRequestDrift sends one request for real, as a send does, and compares its response with the schema stored for
// it, with nothing saved: no response is kept, no schema learned, so the next check measures against the same baseline.
// It is Sending.CheckDrift for a request no flow calls. The report names the request in Flow, and RunStatus is how the send
// ended. A response that is not JSON, or a request that is not sent over HTTP (a message, a query of data), has
// nothing to compare, so the report has no requests. The caller asks first: this sends the request, and a request that
// changes data changes it (see WritesOf).
func (fa Sending) CheckRequestDrift(ctx context.Context, t RequestTarget, o SendOptions) (DriftReport, error) {
	w := fa.w

	c, r, err := w.requestFor(t)
	if err != nil {
		return DriftReport{}, err
	}
	o.Save = "none"
	send, err := w.startSend(ctx, t, o, false)
	if err != nil {
		return DriftReport{}, err
	}
	for range send.Events() { // read to the end: a full buffer would stop the send
	}
	res := send.Wait()
	rep := DriftReport{Flow: r.Path, RunStatus: res.Status}
	if res.Record != nil {
		w.addDrift(&rep, c, *res.Record)
	}
	return rep, nil
}

// addDrift compares one call's response with its schema and merges the result into the report.
func (w *Workspace) addDrift(rep *DriftReport, c model.Collection, rec engine.Record) {
	if rec.HasMessages() || rec.Status == 0 || rec.Body.Parsed() == nil {
		return // only a JSON response has a schema to compare with
	}
	_, r, err := w.requestFor(RequestTarget{Collection: c.Manifest.ID, Request: rec.RequestID})
	if err != nil {
		return
	}
	entry := RequestDrift{Request: r.Path, Version: rec.Version, Status: rec.Status}
	rep.seen = append(rep.seen, rec)
	file, err := schemaFile(r.File, rec.Version, SchemaPart{Kind: "response", Status: rec.Status})
	if err != nil {
		return
	}
	schema, _, found := readSchema(file)
	if !found {
		entry.NoSchema = true
	} else {
		entry.Differences = schemainfer.Drift(schema, rec.Body.Parsed())
	}
	rep.merge(entry)
}

// merge adds entry, joining it with an earlier entry for the same request, version and status.
func (r *DriftReport) merge(entry RequestDrift) {
	for i := range r.Requests {
		q := &r.Requests[i]
		if q.Request != entry.Request || q.Version != entry.Version || q.Status != entry.Status {
			continue
		}
		for _, d := range entry.Differences {
			if !slices.Contains(q.Differences, d) {
				q.Differences = append(q.Differences, d)
			}
		}
		return
	}
	r.Requests = append(r.Requests, entry)
}

// AcceptDrift makes the schemas of the requests agree with the responses a drift report saw: a new field is added, a
// required field that is gone becomes optional, a field of another type takes both types, and a response with no
// schema yet gets one. requests lists the paths of the requests to accept (none: all of them). It returns what it
// changed in schemas that already existed. Schemas from a spec or edited by hand are never rewritten, so accepting
// them changes nothing.
//
// Before: to accept a new field the person had to leave the check, send with learning on and run again, and the
// result of the check was lost.
func (fa Sending) AcceptDrift(rep DriftReport, requests []string) ([]SchemaChange, error) {
	w := fa.w

	var out []SchemaChange
	touched := map[model.ID]bool{}
	for _, rec := range rep.seen {
		_, r, err := w.requestFor(RequestTarget{Collection: rec.CollectionID, Request: rec.RequestID})
		if err != nil || (len(requests) > 0 && !slices.Contains(requests, r.Path)) {
			continue
		}
		part := SchemaPart{Kind: "response", Status: rec.Status}
		got, err := learnOne(r.File, rec.Version, part, rec.Body.Parsed(), mayWiden(part))
		if err != nil {
			return out, err
		}
		out = append(out, got...)
		touched[rec.CollectionID] = true
	}
	for c := range touched {
		if err := w.Collections().RegenerateDescription(c); err != nil {
			return out, err
		}
	}
	return out, nil
}
