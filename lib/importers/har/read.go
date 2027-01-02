// SPDX-License-Identifier: Apache-2.0

package har

import (
	"encoding/base64"
	"encoding/json"
	"net/url"
	"slices"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/importers"
	"github.com/githugt/flowi/lib/internal/credname"
)

// Masked stands where a credential was. It is never sent anywhere.
const Masked = "‹masked›"

const maxBody = 256 << 10 // a body longer than this is cut when read for viewing

// Timings are where the time of a call went, in milliseconds. A negative value means the HAR does not say.
type Timings struct {
	Blocked float64 `json:"blocked"`
	DNS     float64 `json:"dns"`
	Connect float64 `json:"connect"`
	SSL     float64 `json:"ssl"`
	Send    float64 `json:"send"`
	Wait    float64 `json:"wait"`
	Receive float64 `json:"receive"`
}

// Header is one header of a call as read; Masked says its value was a credential and is not kept.
type Header struct {
	Name   string
	Value  string
	Masked bool
}

// Call is one entry of a HAR file, for reading it. Every credential is masked as the file is read, so nothing that
// shows or sends a call can reach one.
type Call struct {
	Method          string
	URL             string // with credential query values masked
	Path            string // path and query of URL
	Host            string
	Status          int
	Started         time.Time // zero when the file does not say
	Millis          float64
	Timings         *Timings
	RequestHeaders  []Header
	ResponseHeaders []Header
	RequestType     string
	RequestBody     string
	ResponseType    string
	ResponseBody    string
	ResponseSize    int  // bytes, before cutting
	Binary          bool // the response is not text, so it is not kept
	Asset           bool // a page's script, style, picture or font rather than a call to an API
}

// Read reads the calls of a HAR file in the order they were made.
func Read(src []byte, file string) ([]Call, diag.List) {
	var a archive
	if err := json.Unmarshal(src, &a); err != nil {
		return nil, diag.List{syntaxError(src, file, err)}
	}
	if a.Log == nil || len(a.Log.Entries) == 0 {
		return nil, diag.List{diag.New(diag.CodeImportInvalid, diag.Location{File: file},
			map[string]string{"detail": "a HAR file has log.entries"})}
	}
	calls := make([]Call, 0, len(a.Log.Entries))
	for _, e := range a.Log.Entries {
		if c, ok := readCall(e); ok {
			calls = append(calls, c)
		}
	}
	slices.SortStableFunc(calls, func(x, y Call) int { return x.Started.Compare(y.Started) })
	return calls, nil
}

func readCall(e entry) (Call, bool) {
	if e.Request == nil {
		return Call{}, false
	}
	u, err := url.Parse(e.Request.URL)
	if err != nil || u.Host == "" {
		return Call{}, false
	}
	clean, _, _ := importers.RedactURL(e.Request.URL, Masked)
	c := Call{Method: strings.ToUpper(e.Request.Method), URL: clean, Host: u.Host, Millis: e.Time, Timings: e.Timings, Asset: static(e)}
	c.Path = pathOf(clean)
	c.Started, _ = time.Parse(time.RFC3339Nano, e.Started) // a file without times keeps its own order
	c.RequestHeaders = maskHeaders(e.Request.Headers)
	if pd := e.Request.PostData; pd != nil {
		c.RequestType = pd.MimeType
		c.RequestBody = maskBody(postText(pd))
	}
	if r := e.Response; r != nil {
		c.Status, c.ResponseType = r.Status, r.Content.MimeType
		c.ResponseHeaders = maskHeaders(r.Headers)
		c.ResponseBody, c.ResponseSize, c.Binary = responseText(r.Content.Text, r.Content.Encoding)
	}
	return c, true
}

// pathOf is the path and query of a URL, as they are written.
func pathOf(raw string) string {
	_, rest, found := strings.Cut(raw, "://")
	if !found {
		return raw
	}
	rest, _, _ = strings.Cut(rest, "#")
	at := strings.IndexAny(rest, "/?")
	if at < 0 {
		return "/"
	}
	if rest[at] == '?' {
		return "/" + rest[at:]
	}
	return rest[at:]
}

func maskHeaders(hs []pair) []Header {
	out := make([]Header, 0, len(hs))
	for _, h := range hs {
		if strings.HasPrefix(h.Name, ":") { // HTTP/2 pseudo-headers repeat the method and the address
			continue
		}
		item := Header{Name: h.Name, Value: h.Value}
		switch name := strings.ToLower(h.Name); {
		case name == "cookie" || name == "set-cookie" || credname.Sensitive(h.Name):
			item.Value, item.Masked = Masked, true
		case name == "referer" || name == "location":
			item.Value, _, _ = importers.RedactURL(h.Value, Masked)
		}
		out = append(out, item)
	}
	return out
}

func postText(pd *postData) string {
	if pd.Text != "" || len(pd.Params) == 0 {
		return pd.Text
	}
	form := make([]string, 0, len(pd.Params))
	for _, p := range pd.Params {
		value := p.Value
		if p.FileName != "" {
			value = "(file " + p.FileName + ")"
		}
		form = append(form, p.Name+"="+url.QueryEscape(value))
	}
	return strings.Join(form, "&")
}

func maskBody(text string) string {
	out, _ := importers.RedactText(cut(text), Masked)
	return out
}

func responseText(text, encoding string) (string, int, bool) {
	if strings.EqualFold(encoding, "base64") {
		raw, err := base64.StdEncoding.DecodeString(text)
		if err != nil || !utf8.Valid(raw) {
			return "", base64.StdEncoding.DecodedLen(len(text)), true
		}
		text = string(raw)
	}
	return maskBody(text), len(text), false
}

// cut keeps the first maxBody bytes of text, ending on a whole character.
func cut(text string) string {
	if len(text) <= maxBody {
		return text
	}
	end := maxBody
	for end > 0 && !utf8.RuneStart(text[end]) {
		end--
	}
	return text[:end] + "\n… (cut)"
}
