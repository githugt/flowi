// SPDX-License-Identifier: Apache-2.0

package replay

import (
	"bytes"
	"encoding/json"
	"io"
	"net/http"
	"slices"
	"time"

	"github.com/githugt/flowi/lib/examplefile"
)

// maxCallBody is the largest call body read to pick or fill in a response, or to check in strict mode.
const maxCallBody = 1 << 20

// needsCall says whether choosing or building this response reads the body of the call.
func (x response) needsCall() bool {
	return len(x.when) > 0 || x.synth != nil || examplefile.HasTemplate(x.body) ||
		slices.ContainsFunc(x.header, func(h header) bool { return examplefile.HasTemplate([]byte(h.value)) })
}

// callOf reads what a response's conditions and values can use from the call: its path parameters, query, headers
// and JSON body. The body is read only when a response (or strict mode) needs it, and put back.
func callOf(r *http.Request, rs []response, params map[string]string, withBody bool) examplefile.CallData {
	call := examplefile.CallData{Query: r.URL.Query(), Header: r.Header, Path: params, Method: r.Method}
	if !withBody && !slices.ContainsFunc(rs, response.needsCall) {
		return call
	}
	raw, whole := readBody(r)
	if !whole {
		return call
	}
	call.Raw = raw
	d := json.NewDecoder(bytes.NewReader(raw))
	d.UseNumber()
	var v any
	if d.Decode(&v) == nil {
		call.Body = v
	}
	return call
}

// readBody reads the call's body and puts it back. whole is false when there is none or it is over maxCallBody.
func readBody(r *http.Request) (raw []byte, whole bool) {
	if r.Body == nil || r.Body == http.NoBody {
		return nil, false
	}
	all, _ := io.ReadAll(io.LimitReader(r.Body, maxCallBody+1)) // a read error just shortens what is read
	r.Body = io.NopCloser(io.MultiReader(bytes.NewReader(all), r.Body))
	return all, len(all) <= maxCallBody
}

// filledIn is resp with its body and header values made for the call: a synthesized body built from its schema, and
// {{…}} placeholders filled in (see fill.go).
func filledIn(resp response, call examplefile.CallData) response {
	if resp.synth != nil {
		resp.body = synthesizeBody(resp.synth, call)
		return resp
	}
	at := time.Now()
	if resp.kind != bodyBytes && examplefile.HasTemplate(resp.body) {
		resp.body = fill(resp.body, call, at, resp.kind == bodyJSON)
	}
	if slices.ContainsFunc(resp.header, func(h header) bool { return examplefile.HasTemplate([]byte(h.value)) }) {
		hs := slices.Clone(resp.header)
		for i := range hs {
			hs[i].value = string(fill([]byte(hs[i].value), call, at, false))
		}
		resp.header = hs
	}
	return resp
}
