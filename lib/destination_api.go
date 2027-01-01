// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"context"
	"fmt"
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/model"
)

// Destinations lists the places a collection sends reports to, in file order.
func (fa Collections) Destinations(collection model.ID) ([]model.Destination, error) {
	w := fa.w

	w.mu.RLock()
	defer w.mu.RUnlock()
	c, ok := w.collection(collection)
	if !ok {
		return nil, diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	return slices.Clone(c.Manifest.Destinations), nil
}

// SetDestinations replaces the destinations of a collection, written to its flowi.yaml. One that cannot be used (see
// model.Destination.Problem), a name given twice, or a request kind whose request the collection does not have is
// refused (FLW-DEST-001) and nothing is saved.
func (fa Collections) SetDestinations(collection model.ID, dests []model.Destination, o SaveOptions) error {
	w := fa.w

	defer w.lockCollection(collection)()
	w.mu.RLock()
	c, ok := w.collection(collection)
	w.mu.RUnlock()
	if !ok {
		return diagErr(diag.CodeWSUnknownCollection, map[string]string{"name": string(collection)})
	}
	if err := checkDestinations(c, dests); err != nil {
		return err
	}
	man := c.Manifest
	man.Destinations = slices.Clone(dests)
	data, err := w.store.EncodeManifest(man)
	if err != nil {
		return fmt.Errorf("encoding %s: %w", man.File, err)
	}
	return w.writeAndReloadLocked(collection, man.File, data, o)
}

func checkDestinations(c model.Collection, dests []model.Destination) error {
	var problems diag.List
	seen := map[string]bool{}
	for _, d := range dests {
		problem := d.Problem()
		switch {
		case problem != "":
		case seen[d.Name]:
			problem = "there is already a destination with this name"
		case d.Kind == model.DestRequest && !slices.ContainsFunc(c.Requests, func(r model.Request) bool { return r.Path == d.Request || string(r.ID) == d.Request }):
			problem = "the collection has no request " + d.Request
		}
		if problem != "" {
			problems = append(problems, diag.New(diag.CodeDestInvalid, diag.Location{}, map[string]string{"name": d.Name, "detail": problem}))
		}
		seen[d.Name] = true
	}
	if len(problems) > 0 {
		return problems.Err()
	}
	return nil
}

// DestinationTest is how a test send ended.
type DestinationTest struct {
	// Sent says the destination accepted the message.
	Sent bool
	// Problem says why not, in words, with no address or key in it; "" when Sent.
	Problem string
}

// TestDestination sends a sample message to the destination called name, with the collection's secrets and the
// environment's values, so the address and key are checked the way a run would read them. The sample says a run of
// "Destination test" passed: to an incident service that closes an incident and never opens one, so a test pages nobody.
//
// It runs a flow that has no file (Flows.Try): nothing of it is kept in the collection, in any history or on disk.
func (fa Sending) TestDestination(ctx context.Context, collection model.ID, name, env string) (DestinationTest, error) {
	w := fa.w

	draft := model.Flow{
		Meta: model.Meta{Name: "Destination test"},
		Nodes: []model.Node{{ID: "tell", Type: "report", Params: []model.Field{
			{Key: "destination", Value: name}, {Key: "send_when", Value: "always"},
		}}},
	}
	run, err := w.Flows().Try(ctx, collection, draft, RunOptions{Env: env, Trigger: "destination-test", Purpose: engine.PurposeTest})
	if err != nil {
		return DestinationTest{}, err
	}
	for range run.Events() { // the run blocks on a full buffer
	}
	res := run.Wait()
	if res.Report.Status == "passed" {
		return DestinationTest{Sent: true}, nil
	}
	return DestinationTest{Problem: firstProblem(res.Diags)}, nil
}

func firstProblem(l diag.List) string {
	for _, d := range l {
		if msg, _ := diag.English().Message(d); msg != "" {
			return strings.TrimSpace(msg)
		}
	}
	return "the destination did not accept the message"
}
