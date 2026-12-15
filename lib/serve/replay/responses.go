// SPDX-License-Identifier: Apache-2.0

package replay

import (
	"bytes"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/examplefile"
	"github.com/githugt/flowi/lib/model"
)

// Where a response came from (X-Flowi-Source).
const (
	SourceExample = "example"
	SourceSaved   = "saved"
	// SourceSynthesized is an answer built from the response schema of the operation, because it has no example
	// and no saved response with that status (see synth.go).
	SourceSynthesized = "synthesized"
)

// maxResponseFile bounds a response file the replayer will read.
const maxResponseFile = 64 << 20

type header struct{ name, value string }

// response is one answer the replayer can give.
type response struct {
	name   string // the file's name without .json: what X-Flowi-Example picks
	source string
	status int
	header []header
	body   []byte
	kind   bodyKind

	// What an example says besides its answer (see examplefile.File): it is the default one, the conditions that pick
	// it from the call, and how long it waits. Saved responses have none.
	marked bool
	when   []examplefile.When
	delay  time.Duration

	// synth is the response schema a synthesized response is built from; its body is made per call.
	synth map[string]any
}

type bodyKind int

const (
	bodyJSON bodyKind = iota
	bodyText
	bodyBytes
)

type headerLine struct {
	Name  string `json:"name"`
	Value string `json:"value"`
}

// savedFile is the part of a saved response record (engine.Record) the
// replayer answers with.
type savedFile struct {
	Status  int          `json:"status"`
	Headers []headerLine `json:"headers"`
	Body    struct {
		JSON   json.RawMessage `json:"json"`
		Text   string          `json:"text"`
		Base64 string          `json:"base64"`
	} `json:"body"`
	// When is read from a saved file too, so a recording can be made to answer only some calls. The file is
	// rewritten by the next save of that status, so conditions are best kept on a pinned example.
	When []examplefile.When `json:"when"`
}

// responsesFor lists what a route can answer with: pinned examples first
// (they are curated), then saved responses, each sorted by file name. Files
// that do not parse are skipped and reported to bad.
func responsesFor(r route, dataDir func(model.ID) string, bad func(file string, err error)) []response {
	var out []response
	if r.req.File != "" {
		dir := strings.TrimSuffix(r.req.File, ".req.yaml") + ".examples"
		out = append(out, readDir(dir, SourceExample, func(data []byte, name string) (response, bool, error) {
			return parseExample(data, name, r.ver.Label)
		}, bad)...)
	}
	if dataDir != nil {
		dir := filepath.Join(dataDir(r.coll.Manifest.ID), "responses", string(r.req.ID), r.ver.Label)
		out = append(out, readDir(dir, SourceSaved, parseSaved, bad)...)
	}
	return append(out, synthesizedFor(r, out)...)
}

type parser func(data []byte, name string) (resp response, keep bool, err error)

func readDir(dir, source string, parse parser, bad func(string, error)) []response {
	entries, err := os.ReadDir(dir) // sorted by name
	if err != nil {
		return nil // no directory is the normal case
	}
	var out []response
	for _, e := range entries {
		name, isJSON := strings.CutSuffix(e.Name(), ".json")
		if e.IsDir() || !isJSON || strings.HasPrefix(e.Name(), ".") {
			continue
		}
		resp, keep, err := readOne(filepath.Join(dir, e.Name()), name, parse)
		if err != nil {
			bad(filepath.Join(dir, e.Name()), err)
			continue
		}
		if keep {
			resp.source = source
			out = append(out, resp)
		}
	}
	return out
}

func readOne(file, name string, parse parser) (response, bool, error) {
	info, err := os.Stat(file)
	if err != nil {
		return response{}, false, err
	}
	if !info.Mode().IsRegular() || info.Size() > maxResponseFile {
		return response{}, false, fmt.Errorf("not a regular file under %d MiB", maxResponseFile>>20)
	}
	data, err := os.ReadFile(file) //nolint:gosec // inside the collection or the data dir
	if err != nil {
		return response{}, false, err
	}
	return parse(data, name)
}

func parseExample(data []byte, name, version string) (response, bool, error) {
	ex, err := examplefile.Parse(data)
	if err != nil {
		return response{}, false, err
	}
	if ex.Version != "" && ex.Version != version {
		return response{}, false, nil // pinned to another version of the request
	}
	if err := checkStatus(ex.Status); err != nil {
		return response{}, false, err
	}
	resp := response{name: name, status: ex.Status, header: exampleHeaders(ex.Headers), marked: ex.Default, when: ex.When,
		delay: min(time.Duration(max(ex.DelayMs, 0))*time.Millisecond, maxLatency)}
	if err := checkWhen(ex.When); err != nil {
		return response{}, false, err
	}
	body, kind, err := exampleBody(ex.Body)
	if err != nil {
		return response{}, false, err
	}
	resp.body, resp.kind = body, kind
	return resp, true, nil
}

// exampleBody turns an example's body into bytes. PinExample writes a
// non-JSON body as a JSON string holding its text.
func exampleBody(raw json.RawMessage) ([]byte, bodyKind, error) {
	if len(raw) == 0 || string(raw) == "null" {
		return nil, bodyJSON, nil
	}
	if raw[0] == '"' {
		var text string
		if err := json.Unmarshal(raw, &text); err != nil {
			return nil, 0, fmt.Errorf("body: %w", err)
		}
		return []byte(text), bodyText, nil
	}
	return compact(raw), bodyJSON, nil
}

func parseSaved(data []byte, name string) (response, bool, error) {
	var rec savedFile
	if err := json.Unmarshal(data, &rec); err != nil {
		return response{}, false, err
	}
	if err := checkStatus(rec.Status); err != nil {
		return response{}, false, err
	}
	if err := checkWhen(rec.When); err != nil {
		return response{}, false, err
	}
	resp := response{name: name, status: rec.Status, header: headersOf(rec.Headers), when: rec.When}
	switch {
	case len(rec.Body.JSON) > 0 && string(rec.Body.JSON) != "null":
		resp.body, resp.kind = compact(rec.Body.JSON), bodyJSON
	case rec.Body.Base64 != "":
		raw, err := base64.StdEncoding.DecodeString(rec.Body.Base64)
		if err != nil {
			return response{}, false, fmt.Errorf("body.base64: %w", err)
		}
		resp.body, resp.kind = raw, bodyBytes
	default:
		resp.body, resp.kind = []byte(rec.Body.Text), bodyText
	}
	return resp, true, nil
}

func checkStatus(s int) error {
	if s < 200 || s > 599 {
		return fmt.Errorf("status %d is not a final HTTP status (200-599)", s)
	}
	return nil
}

func exampleHeaders(lines []examplefile.Header) []header {
	out := make([]header, len(lines))
	for i, l := range lines {
		out[i] = header{name: l.Name, value: l.Value}
	}
	return out
}

func headersOf(lines []headerLine) []header {
	out := make([]header, len(lines))
	for i, l := range lines {
		out[i] = header{name: l.Name, value: l.Value}
	}
	return out
}

// compact removes insignificant white space and changes nothing else.
func compact(raw json.RawMessage) []byte {
	var b bytes.Buffer
	if json.Compact(&b, raw) != nil {
		return raw
	}
	return b.Bytes()
}

// Why a response was chosen, for the answer's explanation ("Try a call").
const (
	WhyExample  = "asked for by name in a header"
	WhyStatus   = "asked for by status in a header"
	WhyWhen     = "its “used when” matched the call"
	WhySequence = "it is next in the sequence"
	WhyMarked   = "it is the example marked as the default"
	WhyDefault  = "it is the default answer (status 200, the lowest 2xx, or the first)"
)

// chooser picks the response for a call. An explicit example name or status wins; then an example whose "used when"
// matches the call; then, in sequence mode, the next response in turn; else the default (the example marked as
// such, else status 200, the lowest 2xx, or the first).
type chooser struct {
	sequence bool
	next     func() int // the sequence position for this call (sequence mode)
}

func (c chooser) pick(rs []response, p picks, call examplefile.CallData) (response, string, bool) {
	return c.pickNoting(rs, p, call, func(string, string) {})
}

// Marks of a step of the explanation.
const (
	StepYes  = "yes"
	StepNo   = "no"
	StepNone = "none"
)

// pickNoting is pick that says each test it makes (note is told a mark and a sentence), so "Try a call" shows the
// reasoning of the replayer itself, not a second copy of it.
func (c chooser) pickNoting(rs []response, p picks, call examplefile.CallData, note func(mark, text string)) (response, string, bool) {
	switch {
	case p.example != "":
		r, ok := find(rs, func(r response) bool { return r.name == p.example })
		note(mark(ok), HeaderExample+": "+p.example+stepWord(ok, " names an example", " matches no example"))
		return r, WhyExample, ok
	case p.status != 0:
		r, ok := find(rs, func(r response) bool { return r.status == p.status })
		note(mark(ok), HeaderStatus+": "+strconv.Itoa(p.status)+stepWord(ok, " names an example", " matches no example"))
		return r, WhyStatus, ok
	}
	note(StepNone, "No steering header on the call")
	conditional := 0
	best := -1
	for i, r := range rs {
		if len(r.when) == 0 {
			continue
		}
		conditional++
		hit := examplefile.Matches(r.when, call)
		note(mark(hit), "“"+r.name+"” is used when "+examplefile.Describe(r.when)+stepWord(hit, ": true for this call", ": not true for this call"))
		if hit && (best < 0 || moreSpecific(r.when, rs[best].when)) {
			best = i
		}
	}
	if best >= 0 {
		return rs[best], WhyWhen, true
	}
	if conditional == 0 {
		note(StepNone, "No example has a “used when” condition")
	}
	if c.sequence && len(rs) > 0 {
		order := sequenceOrder(rs)
		note(StepYes, "Sequence mode is on: the next response in turn")
		return order[c.next()%len(order)], WhySequence, true
	}
	note(StepNone, "Sequence mode is off")
	if r, ok := find(rs, func(r response) bool { return r.marked }); ok {
		note(StepYes, "The default example: “"+r.name+"”")
		return r, WhyMarked, true
	}
	r, ok := defaultResponse(rs)
	if ok {
		note(StepYes, "No example is marked as the default: “"+r.name+"” (status 200, else the lowest 2xx, else the first)")
	}
	return r, WhyDefault, ok
}

// moreSpecific says whether conditions a say strictly more than b: more conditions, then more weight (see
// examplefile.Specificity). A tie is not more, so the first response in file order keeps a tie.
func moreSpecific(a, b []examplefile.When) bool {
	an, aw := examplefile.Specificity(a)
	bn, bw := examplefile.Specificity(b)
	if an != bn {
		return an > bn
	}
	return aw > bw
}

// checkWhen refuses a file whose conditions are malformed (see examplefile.Check).
func checkWhen(when []examplefile.When) error {
	for _, w := range when {
		if err := examplefile.Check(w); err != nil {
			return err
		}
	}
	return nil
}

func mark(ok bool) string {
	if ok {
		return StepYes
	}
	return StepNo
}

func stepWord(ok bool, yes, no string) string {
	if ok {
		return yes
	}
	return no
}

func find(rs []response, ok func(response) bool) (response, bool) {
	if i := slices.IndexFunc(rs, ok); i >= 0 {
		return rs[i], true
	}
	return response{}, false
}

func defaultResponse(rs []response) (response, bool) {
	if r, ok := find(rs, func(r response) bool { return r.status == 200 }); ok {
		return r, true
	}
	best, found := response{}, false
	for _, r := range rs {
		if r.status/100 == 2 && (!found || r.status < best.status) {
			best, found = r, true
		}
	}
	if found {
		return best, true
	}
	if len(rs) > 0 {
		return rs[0], true
	}
	return response{}, false
}

// sequenceOrder is the order a sequence walks: examples, then saved
// responses, by file name. last.json repeats one of the per-status files,
// so it is left out when others exist.
func sequenceOrder(rs []response) []response {
	savedOthers := slices.ContainsFunc(rs, func(r response) bool { return r.source == SourceSaved && r.name != "last" })
	others := slices.ContainsFunc(rs, func(r response) bool { return r.source != SourceSynthesized })
	return slices.DeleteFunc(slices.Clone(rs), func(r response) bool {
		return (savedOthers && r.source == SourceSaved && r.name == "last") || (others && r.source == SourceSynthesized)
	})
}

// Header safety. Names must be HTTP tokens and values must carry no
// control characters, so a response file cannot split the response or add
// framing headers.
var tokenName = regexp.MustCompile("^[!#$%&'*+\\-.^_`|~0-9A-Za-z]+$")

// skippedHeaders are managed by the server or are hop-by-hop; the body is
// stored decoded, so Content-Encoding would be wrong too.
func skippedHeader(lower string) bool {
	if strings.HasPrefix(lower, "x-flowi-") {
		return true
	}
	switch lower {
	case "connection", "keep-alive", "proxy-authenticate", "proxy-authorization", "proxy-connection",
		"te", "trailer", "transfer-encoding", "upgrade", "content-length", "content-encoding",
		"access-control-allow-origin", "access-control-expose-headers":
		return true
	}
	return false
}

func safeHeader(h header) bool {
	if !tokenName.MatchString(h.name) || skippedHeader(strings.ToLower(h.name)) {
		return false
	}
	for i := range len(h.value) {
		if c := h.value[i]; (c < 0x20 && c != '\t') || c == 0x7f {
			return false
		}
	}
	return true
}
