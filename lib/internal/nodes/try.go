// SPDX-License-Identifier: Apache-2.0

package nodes

import (
	"context"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

// The lanes of a try node, by branch id. A try node is the same shape as a parallel one (a list of branches), so the
// file format, the editor and the canvas already know how to hold it; the ids are what make it a try.
const (
	laneTry     = "try"
	laneCatch   = "catch"
	laneFinally = "finally"
)

func trySpec() Spec {
	return Spec{
		Type: "try", Group: "Control", Summary: "Run the steps of try; if one fails run catch, then finally whatever happened.",
		Typed: []string{"branches"},
		Run:   runTry,
	}
}

// runTry runs the try lane. A failure in it runs the catch lane, if the node has one, and the node then ends as the
// catch lane ended: a failure that something handled is not a failure of the flow. An empty catch lane swallows the
// failure. The finally lane runs after either, and a failure of its own fails the node. A run that was cancelled runs
// neither. Outputs: caught (true when catch ran), error (what the try lane failed with) and branch.
func runTry(ctx context.Context, n model.Node, s *State) Outcome {
	lane := func(id string) ([]model.Node, bool) {
		for _, b := range n.Branches {
			if b.ID == id {
				return b.Nodes, true
			}
		}
		return nil, false
	}
	run := func(id string, list []model.Node) LaneResult {
		if len(list) == 0 {
			return LaneResult{Status: StatusPassed}
		}
		return s.Runtime.Lanes(ctx, []Lane{{Label: id, Nodes: list}}, LaneOptions{Concurrency: 1})[0]
	}
	tryList, _ := lane(laneTry)
	res := run(laneTry, tryList)
	outputs := map[string]any{"caught": false, "branch": laneTry}
	diags := res.Diags
	status := res.Status
	if (status == StatusFailed || status == StatusError) && ctx.Err() == nil {
		if catchList, has := lane(laneCatch); has {
			outputs["error"] = firstError(res.Diags)
			outputs["caught"] = true
			outputs["branch"] = laneCatch
			caught := run(laneCatch, catchList)
			status, diags = caught.Status, caught.Diags
		}
	}
	if finallyList, has := lane(laneFinally); has && ctx.Err() == nil {
		fin := run(laneFinally, finallyList)
		status = combine([]LaneResult{{Status: status}, fin})
		diags = append(diags, fin.Diags...)
	}
	return Outcome{Outputs: outputs, Status: status, Diags: diags}
}

// firstError is what the first error of the list says, for the catch lane to read as nodes.<id>.error.
func firstError(l diag.List) string {
	for _, d := range l {
		if d.Severity == diag.SeverityError {
			return diag.Text(d)
		}
	}
	return ""
}
