// SPDX-License-Identifier: Apache-2.0

// Package examplefile is the file an example of a request is kept in: <request>.examples/<name>.json.
//
// The file started as a pinned response (version, status, headers, body). An example is now also something written by
// hand, so it can carry a title, the scenario it stands for, the call it answers, conditions that pick it ("used
// when"), a delay, and, for a request that is not HTTP, the outcome that stands where the status would be. Every new
// field is optional, so a file pinned before them still reads, and the replayer reads both the same way.
package examplefile

import (
	"bytes"
	"crypto/rand"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"
)

// Header is one header of the answer.
type Header struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// The tests a condition makes about a value of the call.
const (
	TestMissing = "missing"
	TestPresent = "present"
	TestEquals  = "equals"
	// TestContains, TestRegex and TestJSONPath are in match.go.
)

// When is one condition of "used when": the value at Path of the call (body.name, query.page, header.x-token,
// path.id) is missing, present, equals Value, contains it, matches it as a regular expression, or (Test jsonpath, Path
// body) holds a value at the JSONPath Expr that equals Value. Path "body" alone is the whole body as text.
type When struct {
	Path  string `json:"path"`
	Test  string `json:"test"`
	Value string `json:"value,omitempty"`
	// Expr is the JSONPath of the jsonpath test, such as $.items[0].id.
	Expr string `json:"expr,omitempty"`
}

// Call is a sample of the call an example answers: what a person sends to get it. It is kept for the docs and for
// "Try a call"; the replayer does not read it.
type Call struct {
	Body string `json:"body,omitempty"`
}

// File is an example as it is kept on disk.
type File struct {
	// Version is the request version it came from; "" fits every version.
	Version  string `json:"version,omitempty"`
	Title    string `json:"title,omitempty"`
	Scenario string `json:"scenario,omitempty"`
	// Status is the HTTP status, for a request that answers with one (HTTP and GraphQL).
	Status int `json:"status,omitempty"`
	// Outcome is what the request ends in when it has no HTTP status ("ack", "timeout", "NOT_FOUND"), or which kind
	// of GraphQL answer this is ("data", "partial", "errors").
	Outcome string `json:"outcome,omitempty"`
	// Default marks the example served when nothing else decides. At most one example of a request has it.
	Default bool     `json:"default,omitempty"`
	When    []When   `json:"when,omitempty"`
	Call    *Call    `json:"call,omitempty"`
	Headers []Header `json:"headers,omitempty"`
	// Body stays raw: decoding into any would turn big integers into floats and reorder keys. A body that is not
	// JSON is a JSON string holding its text.
	Body    json.RawMessage `json:"body"`
	DelayMs int             `json:"delay_ms,omitempty"`
	// Count and EveryMs say how many messages a receiving example delivers, and how far apart.
	Count   int `json:"count,omitempty"`
	EveryMs int `json:"every_ms,omitempty"`
}

// Parse reads an example file.
func Parse(data []byte) (File, error) {
	var f File
	if err := json.Unmarshal(data, &f); err != nil {
		return File{}, fmt.Errorf("reading the example: %w", err)
	}
	return f, nil
}

// Marshal writes an example as the file keeps it: indented, ending with a newline.
func (f File) Marshal() ([]byte, error) {
	if len(f.Body) == 0 {
		f.Body = json.RawMessage("null")
	}
	data, err := json.MarshalIndent(f, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encoding the example: %w", err)
	}
	return append(data, '\n'), nil
}

// BodyText is the body as the person edits it: JSON indented, a text body as it is, "" for none.
func BodyText(raw json.RawMessage) string {
	raw = bytes.TrimSpace(raw)
	if len(raw) == 0 || string(raw) == "null" {
		return ""
	}
	if raw[0] == '"' {
		var text string
		if json.Unmarshal(raw, &text) == nil {
			return text
		}
	}
	var out bytes.Buffer
	if json.Indent(&out, raw, "", "  ") != nil {
		return string(raw)
	}
	return out.String()
}

// BodyRaw is the body the file keeps for the text a person typed: JSON stays JSON, anything else is kept as a string.
func BodyRaw(text string) json.RawMessage {
	trimmed := strings.TrimSpace(text)
	if trimmed == "" {
		return json.RawMessage("null")
	}
	if (trimmed[0] == '{' || trimmed[0] == '[') && json.Valid([]byte(trimmed)) {
		return json.RawMessage(trimmed)
	}
	quoted, _ := json.Marshal(text) // a string always encodes
	return quoted
}

// CallData is what a condition or a template can read from a call: its JSON body (nil when it has none), its query
// and its headers, and, when the replayer fills it in, the path parameters of the route, the method and the body text.
type CallData struct {
	Body   any
	Query  url.Values
	Header http.Header
	// Path holds the values of the route's path parameters ({{id}} in its URL), read as path.id.
	Path map[string]string
	// Method is the call's HTTP method.
	Method string
	// Raw is the body as the caller sent it; "body" with no field reads it, so a condition can search the text.
	Raw []byte
}

// Value reads the value at path: "body.name", "body.items.0.id", "query.page" or "header.x-token". ok is false when
// the call has nothing there.
func (c CallData) Value(path string) (string, bool) {
	kind, rest, _ := strings.Cut(strings.TrimSpace(path), ".")
	switch strings.ToLower(kind) {
	case "body":
		if rest == "" && c.Raw != nil {
			return string(c.Raw), len(c.Raw) > 0
		}
		return textOf(walk(c.Body, rest))
	case "path":
		v, ok := c.Path[rest]
		return v, ok
	case "method":
		return c.Method, c.Method != ""
	case "query":
		if v, ok := c.Query[rest]; ok && len(v) > 0 {
			return v[0], true
		}
	case "header":
		if v := c.Header.Values(rest); len(v) > 0 {
			return v[0], true
		}
	}
	return "", false
}

func walk(v any, path string) (any, bool) {
	if path == "" {
		return v, v != nil
	}
	for _, step := range strings.Split(path, ".") {
		switch x := v.(type) {
		case map[string]any:
			next, ok := x[step]
			if !ok {
				return nil, false
			}
			v = next
		case []any:
			i, err := strconv.Atoi(step)
			if err != nil || i < 0 || i >= len(x) {
				return nil, false
			}
			v = x[i]
		default:
			return nil, false
		}
	}
	return v, true
}

func textOf(v any, ok bool) (string, bool) {
	if !ok || v == nil {
		return "", false
	}
	switch x := v.(type) {
	case string:
		return x, true
	case json.Number:
		return x.String(), true
	case float64:
		return strconv.FormatFloat(x, 'f', -1, 64), true
	case bool:
		return strconv.FormatBool(x), true
	}
	out, err := json.Marshal(v)
	return string(out), err == nil
}

// Matches reports whether every condition holds for the call. No conditions never match: such an example is not
// picked by the call.
func Matches(when []When, c CallData) bool {
	if len(when) == 0 {
		return false
	}
	for _, w := range when {
		if !holds(w, c) {
			return false
		}
	}
	return true
}

// Describe says a list of conditions in words: "body.name is missing and body.host = “x”".
func Describe(when []When) string {
	parts := make([]string, len(when))
	for i, w := range when {
		parts[i] = describeOne(w)
	}
	return strings.Join(parts, " and ")
}

// HasTemplate reports whether a body holds a {{…}} the replayer fills in.
func HasTemplate(body []byte) bool { return bytes.Contains(body, []byte("{{")) }

// Render fills in the values of a body: {{uuid}}, {{now}}, {{request.body.name}} and {{request.query.page}} (also
// {{request.header.x-token}}). What it does not know it leaves as it is. isJSON says the body is JSON, so a value put
// inside a string is escaped.
func Render(body []byte, c CallData, at time.Time, isJSON bool) []byte {
	if !HasTemplate(body) {
		return body
	}
	var out bytes.Buffer
	rest := body
	for {
		start := bytes.Index(rest, []byte("{{"))
		if start < 0 {
			break
		}
		end := bytes.Index(rest[start:], []byte("}}"))
		if end < 0 {
			break
		}
		out.Write(rest[:start])
		name := strings.TrimSpace(string(rest[start+2 : start+end]))
		if value, ok := valueOf(name, c, at); ok {
			out.WriteString(escape(value, isJSON))
		} else {
			out.Write(rest[start : start+end+2])
		}
		rest = rest[start+end+2:]
	}
	out.Write(rest)
	return out.Bytes()
}

func valueOf(name string, c CallData, at time.Time) (string, bool) {
	switch name {
	case "uuid":
		return newUUID(), true
	case "now":
		return at.UTC().Format(time.RFC3339), true
	}
	if path, ok := strings.CutPrefix(name, "request."); ok {
		v, found := c.Value(path)
		return v, found || strings.HasPrefix(path, "body.") || strings.HasPrefix(path, "query.")
	}
	return "", false
}

func escape(v string, isJSON bool) string {
	if !isJSON {
		return v
	}
	quoted, _ := json.Marshal(v) // a string always encodes
	return string(quoted[1 : len(quoted)-1])
}

func newUUID() string {
	var b [16]byte
	_, _ = rand.Read(b[:]) // the system's source of randomness does not fail
	b[6] = b[6]&0x0f | 0x40
	b[8] = b[8]&0x3f | 0x80
	return fmt.Sprintf("%x-%x-%x-%x-%x", b[0:4], b[4:6], b[6:8], b[8:10], b[10:])
}
