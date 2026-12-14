// SPDX-License-Identifier: Apache-2.0

package tracequery

import (
	"context"
	"encoding/json"
	"fmt"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// tempo reads GET /api/traces/{id}, which answers OTLP JSON: {"batches": [...]} (older Tempo) or
// {"resourceSpans": [...]} / {"trace": {"resourceSpans": [...]}} (newer ones).
type tempo struct{ apiClient }

type otlpDoc struct {
	Batches       []otlpResource `json:"batches"`
	ResourceSpans []otlpResource `json:"resourceSpans"`
	Trace         *struct {
		ResourceSpans []otlpResource `json:"resourceSpans"`
	} `json:"trace"`
}

type otlpResource struct {
	Resource struct {
		Attributes []otlpAttr `json:"attributes"`
	} `json:"resource"`
	ScopeSpans                  []otlpScope `json:"scopeSpans"`
	InstrumentationLibrarySpans []otlpScope `json:"instrumentationLibrarySpans"`
}

type otlpScope struct {
	Spans []otlpSpan `json:"spans"`
}

type otlpSpan struct {
	Name       string     `json:"name"`
	Start      flexInt    `json:"startTimeUnixNano"`
	End        flexInt    `json:"endTimeUnixNano"`
	Attributes []otlpAttr `json:"attributes"`
	Status     struct {
		Code flexCode `json:"code"`
	} `json:"status"`
}

type otlpAttr struct {
	Key   string          `json:"key"`
	Value json.RawMessage `json:"value"`
}

// flexInt is a 64-bit number OTLP JSON writes as a string or as a number.
type flexInt int64

func (f *flexInt) UnmarshalJSON(b []byte) error {
	s := strings.Trim(string(b), `"`)
	if s == "" || s == "null" {
		return nil
	}
	n, err := strconv.ParseInt(s, 10, 64)
	if err != nil {
		return fmt.Errorf("%q is not a number", s)
	}
	*f = flexInt(n)
	return nil
}

// flexCode is a span status code: the number 2 or the name STATUS_CODE_ERROR.
type flexCode string

func (f *flexCode) UnmarshalJSON(b []byte) error {
	*f = flexCode(strings.Trim(string(b), `"`))
	return nil
}

func (f flexCode) isError() bool { return f == "2" || f == "STATUS_CODE_ERROR" }

func (t tempo) Fetch(ctx context.Context, traceID string) (Trace, error) {
	var doc otlpDoc
	if err := t.get(ctx, "/api/traces/"+url.PathEscape(traceID), &doc); err != nil {
		return Trace{}, err
	}
	resources := append(append([]otlpResource(nil), doc.Batches...), doc.ResourceSpans...)
	if doc.Trace != nil {
		resources = append(resources, doc.Trace.ResourceSpans...)
	}
	var out Trace
	for _, r := range resources {
		res := attrMap(r.Resource.Attributes)
		for _, scope := range append(r.ScopeSpans, r.InstrumentationLibrarySpans...) {
			for _, s := range scope.Spans {
				out.Spans = append(out.Spans, convertSpan(s, res))
			}
		}
	}
	if len(out.Spans) == 0 {
		return Trace{}, ErrNotFound
	}
	return out, nil
}

func convertSpan(s otlpSpan, resource map[string]string) Span {
	attrs := make(map[string]string, len(resource)+len(s.Attributes))
	for k, v := range resource {
		attrs[k] = v
	}
	for k, v := range attrMap(s.Attributes) {
		attrs[k] = v
	}
	return Span{Name: s.Name, Service: resource["service.name"], Duration: time.Duration(s.End - s.Start), Error: s.Status.Code.isError(), Attrs: attrs}
}

func attrMap(list []otlpAttr) map[string]string {
	out := make(map[string]string, len(list))
	for _, a := range list {
		out[a.Key] = anyValueText(a.Value)
	}
	return out
}

// anyValueText is an OTLP AnyValue ({"stringValue": "x"}, {"intValue": "5"}, ...) as text.
func anyValueText(raw json.RawMessage) string {
	var v map[string]json.RawMessage
	if json.Unmarshal(raw, &v) != nil {
		return strings.Trim(string(raw), `"`)
	}
	for _, key := range []string{"stringValue", "intValue", "boolValue", "doubleValue"} {
		if x, ok := v[key]; ok {
			return strings.Trim(string(x), `"`)
		}
	}
	for _, x := range v {
		return string(x) // an array or a map: its JSON
	}
	return ""
}
