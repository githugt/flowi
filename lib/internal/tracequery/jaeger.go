// SPDX-License-Identifier: Apache-2.0

package tracequery

import (
	"context"
	"encoding/json"
	"net/url"
	"strings"
	"time"
)

// jaeger reads GET /api/traces/{id} of the Jaeger query service:
// {"data": [{"spans": [...], "processes": {"p1": {"serviceName": ..., "tags": [...]}}}]}.
type jaeger struct{ apiClient }

type jaegerDoc struct {
	Data []struct {
		Spans []struct {
			OperationName string      `json:"operationName"`
			Duration      int64       `json:"duration"` // microseconds
			Tags          []jaegerTag `json:"tags"`
			ProcessID     string      `json:"processID"`
		} `json:"spans"`
		Processes map[string]struct {
			ServiceName string      `json:"serviceName"`
			Tags        []jaegerTag `json:"tags"`
		} `json:"processes"`
	} `json:"data"`
}

type jaegerTag struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
}

func (j jaeger) Fetch(ctx context.Context, traceID string) (Trace, error) {
	var doc jaegerDoc
	if err := j.get(ctx, "/api/traces/"+url.PathEscape(traceID), &doc); err != nil {
		return Trace{}, err
	}
	var out Trace
	for _, tr := range doc.Data {
		for _, s := range tr.Spans {
			proc := tr.Processes[s.ProcessID]
			attrs := tagMap(proc.Tags)
			attrs["service.name"] = proc.ServiceName
			for k, v := range tagMap(s.Tags) {
				attrs[k] = v
			}
			out.Spans = append(out.Spans, Span{
				Name: s.OperationName, Service: proc.ServiceName, Duration: time.Duration(s.Duration) * time.Microsecond,
				Error: jaegerError(attrs), Attrs: attrs,
			})
		}
	}
	if len(out.Spans) == 0 {
		return Trace{}, ErrNotFound
	}
	return out, nil
}

func tagMap(tags []jaegerTag) map[string]string {
	out := make(map[string]string, len(tags)+1)
	for _, t := range tags {
		out[t.Key] = strings.Trim(string(t.Value), `"`)
	}
	return out
}

// jaegerError: Jaeger marks an error span with the tag error=true; the OpenTelemetry bridge also sets
// otel.status_code=ERROR.
func jaegerError(attrs map[string]string) bool {
	return attrs["error"] == "true" || strings.EqualFold(attrs["otel.status_code"], "ERROR")
}
