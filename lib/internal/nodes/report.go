// SPDX-License-Identifier: Apache-2.0

package nodes

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/notify"
	"github.com/githugt/flowi/lib/model"
)

// When a report step sends.
const (
	whenFailed = "failed"
	whenPassed = "passed"
	whenAlways = "always"
)

func reportSpec() Spec {
	return Spec{
		Type: "report", Group: "Output", Summary: "Tell a destination (chat, an incident service, a webhook, a saved request) how the run went.",
		Params: []Param{
			{Name: "destination", Kind: ParamString, Required: true, Doc: "The name of a destination of the collection."},
			{Name: "send_when", Kind: ParamEnum, Enum: []string{whenFailed, whenPassed, whenAlways}, Doc: "Which runs are reported. Default failed; always for PagerDuty and Opsgenie, so that a pass closes the incident a failure opened."},
			{Name: "only", Kind: ParamString, Doc: "Report only failures of these kinds, separated by commas: " + strings.Join(notify.Kinds(), ", ") + ". Default every kind."},
			{Name: "of", Kind: ParamString, Doc: `"run" (default) or the id of an earlier node.`},
		},
		Run: runReport,
	}
}

func runReport(ctx context.Context, n model.Node, s *State) Outcome {
	dest, ok := findDestination(s, stringParam(n, "destination"))
	if !ok {
		return failed(n, diag.CodeDestUnknown, map[string]string{"name": stringParam(n, "destination"), "known": knownDestinations(s)})
	}
	kinds, bad := failureKinds(stringParam(n, "only"))
	if bad != "" {
		return Outcome{Status: StatusError, Diags: diag.List{newDiag(n, diag.CodeNodeParam, map[string]string{"field": "only", "detail": "unknown failure kind " + bad})}}
	}
	of := orDefault(stringParam(n, "of"), "run")
	r, ok := s.Runtime.Report(of)
	if !ok {
		return failed(n, diag.CodeRunDigestTarget, map[string]string{"node": stepName(s, n.ID), "of": stepName(s, of)})
	}
	msg := maskMessage(notify.FromRun(r), s.Masker)
	if !reportWanted(stringParam(n, "send_when"), dest.Kind, msg, kinds) {
		return Outcome{Outputs: map[string]any{"sent": false, "destination": dest.Name}}
	}
	if dest.Kind == model.DestRequest {
		return sendReportRequest(ctx, n, s, dest, msg)
	}
	return sendReportCall(ctx, n, s, dest, msg)
}

func findDestination(s *State, name string) (ResolvedDestination, bool) {
	all := s.Runtime.Destinations()
	i := slices.IndexFunc(all, func(d ResolvedDestination) bool { return d.Name == name })
	if i < 0 {
		return ResolvedDestination{}, false
	}
	return all[i], true
}

func knownDestinations(s *State) string {
	var names []string
	for _, d := range s.Runtime.Destinations() {
		names = append(names, d.Name)
	}
	if len(names) == 0 {
		return "none yet"
	}
	return strings.Join(names, ", ")
}

// failureKinds reads the only parameter. bad is the first name that is no kind.
func failureKinds(raw string) (kinds []string, bad string) {
	for _, k := range strings.Split(raw, ",") {
		k = strings.TrimSpace(k)
		switch {
		case k == "":
		case !slices.Contains(notify.Kinds(), k):
			return nil, k
		default:
			kinds = append(kinds, k)
		}
	}
	return kinds, ""
}

// reportWanted says whether a run like msg is reported. Without a when, a failure is: chat wants to hear it, and an
// incident service also wants the pass that closes it.
func reportWanted(when, kind string, msg notify.Message, kinds []string) bool {
	if when == "" {
		when = whenFailed
		if kind == model.DestPagerDuty || kind == model.DestOpsgenie {
			when = whenAlways
		}
	}
	switch when {
	case whenPassed:
		return msg.Status == "passed"
	case whenAlways:
		// A cancelled run is somebody stopping it, not news; a pass is news only to what a failure may have opened.
		return msg.Status != "cancelled" && (msg.Status == "passed" || msg.HasKind(kinds))
	}
	return msg.HasKind(kinds)
}

// sendReportCall delivers msg over HTTP in the shape the kind wants.
func sendReportCall(ctx context.Context, n model.Node, s *State, dest ResolvedDestination, msg notify.Message) Outcome {
	rv, out := resolveDestination(n, s, dest)
	if out.Diags.HasErrors() {
		return out
	}
	call, err := notify.Build(dest.Destination, msg, rv)
	if err != nil {
		return failed(n, diag.CodeDestFailed, map[string]string{"name": dest.Name, "detail": err.Error()})
	}
	res := s.Runtime.HTTP(ctx, HTTPCall{Method: call.Method, URL: call.URL, Headers: call.Headers, Body: call.Body})
	if res.Response == nil {
		// The address could not be reached. Its own text may hold the token, so it is not repeated.
		return failed(n, diag.CodeDestFailed, map[string]string{"name": dest.Name, "detail": "no answer from the receiver" + detailOf(res.Diags)})
	}
	status := res.Response.Status
	if status/100 != 2 && (!call.NotFoundIsFine || status != 404) {
		// A receiver that refuses the report (a revoked hook, too long) must not look delivered.
		return failed(n, diag.CodeDestFailed, map[string]string{"name": dest.Name, "detail": "the receiver answered " + strconv.Itoa(status)})
	}
	return Outcome{Outputs: map[string]any{"sent": true, "destination": dest.Name, "status": status}}
}

func detailOf(d diag.List) string {
	if len(d) == 0 {
		return ""
	}
	msg, _ := diag.English().Message(d[0])
	return ": " + msg
}

// resolveDestination renders the templates of a destination: an address and a key that read secrets.
func resolveDestination(n model.Node, s *State, dest ResolvedDestination) (notify.Resolved, Outcome) {
	var rv notify.Resolved
	for _, f := range []struct {
		field string
		src   string
		dst   *string
	}{{"url", dest.URL, &rv.URL}, {"key", dest.Key, &rv.Key}} {
		if strings.TrimSpace(f.src) == "" {
			continue
		}
		v, err := eval(f.src, s)
		if err != nil {
			return rv, Outcome{Diags: templateDiags(n, "destination "+dest.Name+" "+f.field, err)}
		}
		*f.dst = stringOf(v)
	}
	for _, h := range dest.Headers {
		v, err := eval(h.Value, s)
		if err != nil {
			return rv, Outcome{Diags: templateDiags(n, "destination "+dest.Name+" header "+h.Key, err)}
		}
		if rv.Headers == nil {
			rv.Headers = map[string]string{}
		}
		// A token pasted into the vault often ends in a newline, which a header cannot hold.
		rv.Headers[h.Key] = strings.TrimSpace(stringOf(v))
	}
	return rv, Outcome{}
}

// sendReportRequest sends the saved request a request kind names, with the report as its values (notify.Values).
func sendReportRequest(ctx context.Context, n model.Node, s *State, dest ResolvedDestination, msg notify.Message) Outcome {
	if !dest.Found {
		return failed(n, diag.CodeDestFailed, map[string]string{"name": dest.Name, "detail": "the collection has no request " + dest.Request})
	}
	out := s.Runtime.Request(ctx, RequestCall{Ref: dest.Target, With: notify.Values(msg)})
	if out.Diags.HasErrors() || out.Status == StatusFailed || out.Status == StatusError {
		return failed(n, diag.CodeDestFailed, map[string]string{"name": dest.Name, "detail": "the request " + dest.Request + " failed" + detailOf(out.Diags)})
	}
	return Outcome{Outputs: map[string]any{"sent": true, "destination": dest.Name}}
}

// maskMessage hides every secret the run knows in what a report says: a reason can quote a header or a body.
func maskMessage(m notify.Message, mk Masker) notify.Message {
	if mk == nil {
		return m
	}
	m.Title, m.Text = mk.String(m.Title), mk.String(m.Text)
	m.Failures = slices.Clone(m.Failures)
	for i := range m.Failures {
		m.Failures[i].Reason = mk.String(m.Failures[i].Reason)
	}
	return m
}
