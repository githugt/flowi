// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/githugt/flowi/lib/importers/har"
)

const slowMillis = 1000 // a call that takes this long is listed under Slow

// HARFile is an opened HAR, for the viewer: its calls, and what they answered when sent again.
type HARFile struct {
	Name  string
	calls []har.Call
	again map[int]har.ReplayResult
}

// HARRow is one call on the timeline. Left and Width are percentages of the whole time the file covers.
type HARRow struct {
	Index    int     `json:"index"`
	Method   string  `json:"method"`
	Status   int     `json:"status"`
	Path     string  `json:"path"`
	Left     float64 `json:"left"`
	Width    float64 `json:"width"`
	Duration string  `json:"duration"`
	Error    bool    `json:"error"`  // refused or failed
	Failed   bool    `json:"failed"` // the server failed, or nothing answered
	// Again is the status from sending it again, "" when it was not sent.
	Again     string `json:"again,omitempty"`
	AgainSame bool   `json:"againSame,omitempty"`
}

// HARView is the viewer's list.
type HARView struct {
	Open    bool     `json:"open"`
	Summary string   `json:"summary"`
	Rows    []HARRow `json:"rows"`
	// Again sums up the last time the calls were sent again, "" before that.
	Again string `json:"again,omitempty"`
}

// HARHeader is one header as shown; Masked ones are never sent again.
type HARHeader struct {
	Name   string `json:"name"`
	Value  string `json:"value"`
	Masked bool   `json:"masked"`
}

// HARPhase is one part of a call's time.
type HARPhase struct {
	Name  string  `json:"name"`
	Left  float64 `json:"left"`
	Width float64 `json:"width"`
	Text  string  `json:"text"`
}

// HARDetail is the picked call.
type HARDetail struct {
	Index           int         `json:"index"`
	Method          string      `json:"method"`
	Path            string      `json:"path"`
	URL             string      `json:"url"`
	Status          int         `json:"status"`
	StatusText      string      `json:"statusText"`
	RequestHeaders  []HARHeader `json:"requestHeaders"`
	RequestBody     string      `json:"requestBody"`
	ResponseHeaders []HARHeader `json:"responseHeaders"`
	ResponseBody    string      `json:"responseBody"`
	Timing          []HARPhase  `json:"timing"`
	Note            string      `json:"note,omitempty"`
	Again           string      `json:"again,omitempty"`
}

// HARPlan is what sending the file again would do.
type HARPlan struct {
	Send   int `json:"send"`
	Writes int `json:"writes"` // calls that change data, sent only when asked
}

// OpenHAR reads a HAR file; its credentials are masked from the start.
func OpenHAR(name string, src []byte) (*HARFile, error) {
	calls, diags := har.Read(src, name)
	if len(diags) > 0 {
		return nil, diags.Err()
	}
	return &HARFile{Name: name, calls: calls, again: map[int]har.ReplayResult{}}, nil
}

// Calls are the file's calls, for sending them again.
func (f *HARFile) Calls() []har.Call { return f.calls }

// SetAgain keeps what the calls answered when sent again, replacing an earlier run's.
func (f *HARFile) SetAgain(results []har.ReplayResult) {
	f.again = map[int]har.ReplayResult{}
	for _, r := range results {
		f.again[r.Index] = r
	}
}

// Plan says how many calls a run would send.
func (f *HARFile) Plan(writes bool) HARPlan {
	return HARPlan{
		Send:   len(har.Replayable(f.calls, writes)),
		Writes: len(har.Replayable(f.calls, true)) - len(har.Replayable(f.calls, false)),
	}
}

// View lists the calls that pass the filter ("all", "errors", "slow" or "api") and hold the query.
func (f *HARFile) View(filter, query string) HARView {
	first, total := f.span()
	v := HARView{Open: true, Summary: f.summary(total), Rows: []HARRow{}, Again: f.againSummary()}
	query = strings.ToLower(strings.TrimSpace(query))
	var ran float64 // where a call sits when the file has no times
	for i, c := range f.calls {
		at := ran
		if !c.Started.IsZero() {
			at = float64(c.Started.Sub(first).Microseconds()) / 1000
		}
		ran += c.Millis
		if !passes(c, filter) || query != "" && !strings.Contains(strings.ToLower(callText(c)), query) {
			continue
		}
		row := HARRow{Index: i, Method: c.Method, Status: c.Status, Path: c.Path, Duration: millisText(c.Millis),
			Error: c.Status >= 400 || c.Status == 0, Failed: failedCall(c)}
		row.Left, row.Width = barOf(at, c.Millis, total)
		if r, ok := f.again[i]; ok {
			row.Again, row.AgainSame = againText(r), r.Status == c.Status
		}
		v.Rows = append(v.Rows, row)
	}
	return v
}

// span is when the first call started and how long the file covers, in milliseconds.
func (f *HARFile) span() (first time.Time, total float64) {
	var sum float64
	for _, c := range f.calls {
		sum += c.Millis
		if !c.Started.IsZero() && (first.IsZero() || c.Started.Before(first)) {
			first = c.Started
		}
	}
	for _, c := range f.calls {
		if !c.Started.IsZero() {
			total = max(total, float64(c.Started.Sub(first).Microseconds())/1000+c.Millis)
		}
	}
	if total == 0 {
		total = sum
	}
	return first, total
}

func (f *HARFile) summary(total float64) string {
	failed := 0
	for _, c := range f.calls {
		if failedCall(c) {
			failed++
		}
	}
	calls := strconv.Itoa(len(f.calls)) + " calls"
	if len(f.calls) == 1 {
		calls = "1 call"
	}
	return f.Name + " · " + calls + " · " + millisText(total) + " · " + strconv.Itoa(failed) + " failed"
}

func (f *HARFile) againSummary() string {
	if len(f.again) == 0 {
		return ""
	}
	same := 0
	for i, r := range f.again {
		if r.Status == f.calls[i].Status {
			same++
		}
	}
	return fmt.Sprintf("Sent %d again: %d answered as recorded, %d differently", len(f.again), same, len(f.again)-same)
}

func failedCall(c har.Call) bool { return c.Status >= 500 || c.Status == 0 }

func passes(c har.Call, filter string) bool {
	switch filter {
	case "errors":
		return c.Status >= 400 || c.Status == 0
	case "slow":
		return c.Millis >= slowMillis
	case "api":
		return !c.Asset
	}
	return true
}

// callText is everything of a call the search box looks in.
func callText(c har.Call) string {
	var b strings.Builder
	b.WriteString(c.Method + " " + c.URL + "\n" + c.RequestBody + "\n" + c.ResponseBody)
	for _, h := range append(append([]har.Header{}, c.RequestHeaders...), c.ResponseHeaders...) {
		b.WriteString("\n" + h.Name + ": " + h.Value)
	}
	return b.String()
}

// barOf places a call on the timeline; a very short one stays wide enough to be seen.
func barOf(at, millis, total float64) (float64, float64) {
	if total <= 0 {
		return 0, 100
	}
	width := max(millis/total*100, 0.8)
	return min(at/total*100, 100-width), min(width, 100)
}

func millisText(ms float64) string {
	switch {
	case ms < 0:
		return "–"
	case ms < 100:
		return fmt.Sprintf("%.0f ms", ms)
	case ms < 60_000:
		return fmt.Sprintf("%.1f s", ms/1000)
	}
	return fmt.Sprintf("%.1f min", ms/60_000)
}

func againText(r har.ReplayResult) string {
	if r.Status == 0 {
		return r.Error
	}
	return strconv.Itoa(r.Status)
}

// Detail is one call with its headers, bodies and where its time went.
func (f *HARFile) Detail(i int) (HARDetail, bool) {
	if i < 0 || i >= len(f.calls) {
		return HARDetail{}, false
	}
	c := f.calls[i]
	d := HARDetail{Index: i, Method: c.Method, Path: c.Path, URL: c.URL, Status: c.Status, StatusText: http.StatusText(c.Status),
		RequestHeaders: headerViews(c.RequestHeaders), ResponseHeaders: headerViews(c.ResponseHeaders),
		RequestBody: prettyBody(c.RequestBody), ResponseBody: prettyBody(c.ResponseBody), Timing: phases(c), Note: f.note(i)}
	if c.Binary {
		d.ResponseBody = "(" + sizeText(c.ResponseSize) + " of " + c.ResponseType + ", not text)"
	}
	if r, ok := f.again[i]; ok {
		d.Again = againText(r)
	}
	return d, true
}

func headerViews(hs []har.Header) []HARHeader {
	out := make([]HARHeader, len(hs))
	for i, h := range hs {
		out[i] = HARHeader(h)
	}
	return out
}

func prettyBody(s string) string {
	if t := strings.TrimSpace(s); looksStructured(t) {
		return prettyJSON([]byte(t))
	}
	return s
}

// phases are the parts of a call's time the file names, one after another.
func phases(c har.Call) []HARPhase {
	t := c.Timings
	if t == nil {
		return []HARPhase{}
	}
	// SSL is a part of Connect in a HAR, so it is not counted a second time.
	parts := []struct {
		name string
		ms   float64
	}{{"Blocked", t.Blocked}, {"DNS", t.DNS}, {"Connect", t.Connect}, {"Send", t.Send}, {"Waiting", t.Wait}, {"Receive", t.Receive}}
	var total, at float64
	for _, p := range parts {
		total += max(p.ms, 0)
	}
	out := []HARPhase{}
	for _, p := range parts {
		if p.ms <= 0 {
			continue
		}
		left, width := barOf(at, p.ms, total)
		out = append(out, HARPhase{Name: p.name, Left: left, Width: width, Text: millisText(p.ms)})
		at += p.ms
	}
	return out
}

// note says what stands out about a call: a long wait, and what the same call did next.
func (f *HARFile) note(i int) string {
	c := f.calls[i]
	var said []string
	if t := c.Timings; t != nil && t.Wait >= 500 {
		said = append(said, "Waited "+millisText(t.Wait)+" for the first byte.")
	}
	for _, next := range f.calls[i+1:] {
		if next.Method != c.Method || next.URL != c.URL || next.Status == c.Status {
			continue
		}
		after := ""
		if !c.Started.IsZero() && !next.Started.IsZero() {
			after = " " + millisText(max(float64(next.Started.Sub(c.Started).Microseconds())/1000-c.Millis, 0)) + " later"
		}
		said = append(said, fmt.Sprintf("The same call%s answered %d %s.", after, next.Status, http.StatusText(next.Status)))
		break
	}
	return strings.Join(said, " ")
}
