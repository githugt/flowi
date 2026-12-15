// SPDX-License-Identifier: Apache-2.0

package replay

import (
	"github.com/githugt/flowi/lib/examplefile"
	"github.com/githugt/flowi/lib/model"
)

// Steer is what a call's X-Flowi-Example and X-Flowi-Status headers ask for; the zero value asks for nothing.
type Steer struct {
	Example string
	Status  int
}

// Step is one test the replayer made to choose its answer, with what it found.
type Step struct {
	Mark string // StepYes, StepNo or StepNone
	Text string
}

// Explanation is the answer the replayer would give one call to a request, and how it chose it.
type Explanation struct {
	Steps []Step
	// Found is false when nothing can answer (no examples, or the steering header names none).
	Found   bool
	Name    string // the file name of the chosen response
	Status  int
	Source  string // SourceExample or SourceSaved
	Why     string
	Body    string // the body, with its values filled in
	DelayMs int
}

// Explain is what the replayer does for a call to version of req: which response it picks and why. It runs the
// replayer's own choosing code over the same files, so it can never disagree with a real call.
func Explain(c model.Collection, req model.Request, version string, dataDir func(model.ID) string, call examplefile.CallData, steer Steer, sequence bool) Explanation {
	var ver model.RequestVersion
	for _, v := range req.Versions {
		if v.Label == version {
			ver = v
		}
	}
	rt := newRoute(c, req, ver, 0)
	rs := responsesFor(rt, dataDir, func(string, error) {})
	var out Explanation
	note := func(mark, text string) { out.Steps = append(out.Steps, Step{Mark: mark, Text: text}) }
	ch := chooser{sequence: sequence, next: func() int { return 0 }}
	resp, why, ok := ch.pickNoting(rs, picks{example: steer.Example, status: steer.Status}, call, note)
	if !ok {
		return out
	}
	resp = filledIn(resp, call)
	out.Found, out.Name, out.Status, out.Source, out.Why, out.Body = true, resp.name, resp.status, resp.source, why, string(resp.body)
	out.DelayMs = int(resp.delay.Milliseconds())
	return out
}
