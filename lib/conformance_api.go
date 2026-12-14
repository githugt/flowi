// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"slices"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/internal/respdocs"
	"github.com/githugt/flowi/lib/model"
)

// Conformance checks a response against the OpenAPI description the request came from: its status must be
// documented, its content type must be one the description gives that status, and a JSON body must match the
// response schema. A request that did not come from a description is not checked. Problems are warnings; the engine
// fails the step instead when validate_responses is error. It makes schemaChecker an engine.ConformanceChecker.
func (s schemaChecker) Conformance(_ model.Collection, r model.Request, version string, rec engine.Record) diag.List {
	if r.Operation == "" || rec.Status == 0 || rec.HasMessages() {
		return nil
	}
	label := r.Label()
	docs, kept := respdocs.Read(r.File, version)
	if !kept {
		return diag.List{diag.New(diag.CodeConformNoDocs, diag.Location{File: r.File}, map[string]string{"request": label})}
	}
	status := strconv.Itoa(rec.Status)
	media, documented := docs.Lookup(rec.Status)
	if !documented {
		return diag.List{diag.New(diag.CodeConformStatus, diag.Location{File: r.File}, map[string]string{
			"request": label, "status": status, "documented": strings.Join(docs.Statuses(), ", ")})}
	}
	if d := conformContentType(r, label, status, rec, media); d != nil {
		return diag.List{*d}
	}
	return s.conformBody(r, label, version, rec)
}

// conformContentType judges the Content-Type of a response that has a body. A response the description gives no
// content is one that must not have a body.
func conformContentType(r model.Request, label, status string, rec engine.Record, media []string) *diag.Diagnostic {
	if rec.Body.Size == 0 {
		return nil
	}
	got := contentTypeOf(rec)
	if len(media) > 0 && respdocs.MediaAllowed(media, got) {
		return nil
	}
	documented := "no content"
	if len(media) > 0 {
		documented = strings.Join(media, ", ")
	}
	if got == "" {
		got = "none"
	}
	d := diag.New(diag.CodeConformContentType, diag.Location{File: r.File}, map[string]string{
		"request": label, "status": status, "got": got, "documented": documented})
	return &d
}

// conformBody validates a JSON body against the response schema of its status, when the description has one.
func (s schemaChecker) conformBody(r model.Request, label, version string, rec engine.Record) diag.List {
	compiled, ok := s.w.specSchemaFor(r.File, version, rec.Status)
	if !ok || rec.Body.Parsed() == nil {
		return nil
	}
	violations, err := compiled.Validate(rec.Body.Parsed())
	if err != nil {
		return nil // an unusable schema checks nothing
	}
	var out diag.List
	for _, v := range violations[:min(len(violations), maxViolationsShown)] {
		out = append(out, diag.New(diag.CodeConformBody, diag.Location{File: r.File}, map[string]string{
			"request": label, "status": strconv.Itoa(rec.Status), "path": v.Path, "message": v.Message}))
	}
	return out
}

// contentTypeOf is the Content-Type of a response record: what the transport noted for the body, else the header.
func contentTypeOf(rec engine.Record) string {
	if rec.Body.ContentType != "" {
		return rec.Body.ContentType
	}
	i := slices.IndexFunc(rec.Header, func(h engine.Header) bool { return strings.EqualFold(h.Name, "Content-Type") })
	if i < 0 {
		return ""
	}
	return rec.Header[i].Value
}
