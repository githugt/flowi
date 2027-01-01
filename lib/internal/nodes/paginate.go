// SPDX-License-Identifier: Apache-2.0

package nodes

import (
	"context"
	"encoding/json"
	"maps"
	"strconv"
	"strings"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/internal/names"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/template"
)

// How a paged API says where the next page is.
const (
	pageCursor = "cursor" // the response holds a token; the request sends it back
	pageOffset = "offset" // the request sends how many items it has so far
	pagePage   = "page"   // the request sends a page number, from 1
)

// Why a walk stopped. The step passes with any of these: it says so in its outputs, and a limit is not an error.
const (
	stopEnd        = "end"        // the API said there is no more
	stopEmpty      = "empty-page" // a page came back with no items
	stopRepeat     = "repeat"     // the API sent a cursor it had already sent: it would go round forever
	stopMaxPages   = "max_pages"  // the page limit
	stopMaxItems   = "max_items"  // the item limit
	defaultMaxPage = 100          // a walk that was not given a limit still ends
	maxPagesLimit  = 10000
	defaultSizeKey = "limit"
)

func paginateSpec() Spec {
	return Spec{
		Type: "paginate", Group: "Call", Summary: "Call a request page after page, and collect the items of every page.",
		Params: []Param{
			{Name: "request", Kind: ParamString, Required: true, Doc: "The path of the request that fetches one page."},
			{Name: "with", Kind: ParamMap, Doc: "Values the request is sent with on every page."},
			{Name: "style", Kind: ParamEnum, Enum: []string{pageCursor, pageOffset, pagePage}, Default: pageCursor, Doc: "How the API pages: a cursor in the response (default), an offset, or a page number from 1."},
			{Name: "param", Kind: ParamString, Doc: "The name the request reads the position as (with.NAME). Default: cursor, offset or page."},
			{Name: "items", Kind: ParamText, Required: true, Doc: "Where the list of a page is, as an expression over `page` (the step's outputs of that call): `{{page.body.data}}`."},
			{Name: "next", Kind: ParamText, Doc: "For style cursor: where the next cursor is (the first page is asked with an empty one): `{{page.body.next}}`. An empty or missing value ends the walk."},
			{Name: "size", Kind: ParamInt, Min: 1, Doc: "Items per page, sent as `size_param`. For offset and page styles it also tells a short page from a full one."},
			{Name: "size_param", Kind: ParamString, Doc: "The name the request reads the page size as. Default: limit."},
			{Name: "max_pages", Kind: ParamInt, Min: 1, Max: maxPagesLimit, Doc: "Stop after this many pages (default 100). Reaching it is not an error: `stopped` says so."},
			{Name: "max_items", Kind: ParamInt, Min: 1, Doc: "Stop once this many items are collected."},
			{Name: "unique", Kind: ParamText, Doc: "What identifies an item, as an expression over `item`: `{{item.id}}`. An item seen before is dropped and counted in `duplicates`: an API that pages by offset while rows are added repeats some."},
			{Name: "into", Kind: ParamName, Doc: "Also write the items, one JSON object per line, to `saved/<into>.ndjson`."},
		},
		Run: runPaginate,
	}
}

// walk is the state of one walk over pages.
type walk struct {
	n        model.Node
	s        *State
	style    string
	param    string
	size     int
	maxItems int
	items    []any
	seen     map[string]bool
	dups     int
	pages    int
}

func runPaginate(ctx context.Context, n model.Node, s *State) Outcome {
	w, stopped, out := walkPages(ctx, n, s, intParam(n, "size", 0))
	if out.Diags.HasErrors() || out.Status != "" {
		return out
	}
	return w.finish(stopped)
}

// walkPages calls the step's request page after page with the given page size (0: none sent) and gathers the items. The
// reason it stopped is returned; a failing page or a bad answer comes back as the outcome, with the pages so far.
func walkPages(ctx context.Context, n model.Node, s *State, size int) (*walk, string, Outcome) {
	w, out := newWalk(n, s)
	if out.Diags.HasErrors() {
		return nil, "", out
	}
	w.size = size
	ref, ok := s.Runtime.ResolveRequest(stringParam(n, "request"))
	if !ok {
		return nil, "", failed(n, diag.CodeRunStepRequestUnknown, map[string]string{"request": stringParam(n, "request")})
	}
	base, out := withValues(n, s)
	if out.Diags.HasErrors() {
		return nil, "", out
	}
	maxPages := intParam(n, "max_pages", defaultMaxPage)
	stopped, position := stopMaxPages, w.start()
	for w.pages < maxPages {
		page := s.Runtime.Request(ctx, RequestCall{Ref: ref, With: w.sendWith(base, position)})
		if page.Status != "" && page.Status != StatusPassed {
			return w, "", Outcome{Outputs: w.outputs(""), Status: page.Status, Diags: page.Diags}
		}
		w.pages++
		raw, out := w.pageItems(page.Outputs)
		if out.Diags.HasErrors() {
			out.Outputs = w.outputs("")
			return w, "", out
		}
		added, out := w.add(raw)
		if out.Diags.HasErrors() {
			return w, "", out
		}
		if reason := w.afterPage(len(raw), added, page.Outputs, &position); reason != "" {
			stopped = reason
			break
		}
	}
	return w, stopped, Outcome{}
}

func newWalk(n model.Node, s *State) (*walk, Outcome) {
	w := &walk{n: n, s: s, style: orDefault(stringParam(n, "style"), pageCursor), size: intParam(n, "size", 0), maxItems: intParam(n, "max_items", 0), seen: map[string]bool{}}
	w.param = orDefault(stringParam(n, "param"), w.style)
	if w.style == pageCursor && stringParam(n, "next") == "" {
		return nil, failed(n, diag.CodeNodeMissingField, map[string]string{"type": "paginate", "field": "next"})
	}
	if _, ok := param(n, "items"); !ok {
		return nil, failed(n, diag.CodeNodeMissingField, map[string]string{"type": "paginate", "field": "items"})
	}
	if into := stringParam(n, "into"); into != "" && !names.Valid(into) {
		return nil, failed(n, diag.CodeRunFileName, map[string]string{"name": into})
	}
	return w, Outcome{}
}

// withValues renders the values every page is sent with.
func withValues(n model.Node, s *State) (map[string]any, Outcome) {
	with, out := cleanupValues(n, s)
	if out.Diags.HasErrors() {
		return nil, out
	}
	if with == nil {
		with = map[string]any{}
	}
	return with, Outcome{}
}

// start is where the first page is read from: no cursor, offset 0, page 1.
func (w *walk) start() any {
	switch w.style {
	case pageOffset:
		return 0
	case pagePage:
		return 1
	}
	return "" // the first cursor is empty, so a request that always reads with.cursor has a value on page one
}

// sendWith is what a page is requested with: the step's own values, the page size, and the position.
func (w *walk) sendWith(base map[string]any, position any) map[string]any {
	with := maps.Clone(base)
	if w.size > 0 {
		with[orDefault(stringParam(w.n, "size_param"), defaultSizeKey)] = w.size
	}
	with[w.param] = position
	return with
}

// pageItems reads the list of a page. A page that has none, or null, is an empty page, not a failure: the API is
// allowed to say "nothing more" that way.
func (w *walk) pageItems(outputs map[string]any) ([]any, Outcome) {
	v, err := w.evalPage(stringParam(w.n, "items"), outputs, nil)
	if err != nil {
		return nil, Outcome{Diags: templateDiags(w.n, "items", err)}
	}
	if v == nil {
		return nil, Outcome{}
	}
	list, ok := v.([]any)
	if !ok {
		return nil, failed(w.n, diag.CodeNodeParam, map[string]string{"field": "items", "detail": "page " + strconv.Itoa(w.pages) + " gave " + describe(v) + ", not a list"})
	}
	return list, Outcome{}
}

// evalPage evaluates an expression with `page` (and `item`, when given) in scope.
func (w *walk) evalPage(raw string, outputs map[string]any, item any) (any, error) {
	tpl, err := w.s.Exprs.Parse(raw)
	if err != nil {
		return nil, err
	}
	sc := w.s.Scope()
	values := maps.Clone(sc.Values)
	if values == nil {
		values = map[string]any{}
	}
	values["page"] = outputs
	if item != nil {
		values["item"] = item
	}
	sc.Values = values
	r, err := tpl.Eval(sc)
	if err == nil {
		w.s.derived(r)
	}
	return r.Value, err
}

// add keeps the items of a page, dropping those whose `unique` value was seen, and stops adding at max_items.
func (w *walk) add(raw []any) (int, Outcome) {
	added := 0
	for _, item := range raw {
		if w.maxItems > 0 && len(w.items) >= w.maxItems {
			break
		}
		if key := stringParam(w.n, "unique"); key != "" {
			id, err := w.evalPage(key, nil, item)
			if err != nil {
				return added, Outcome{Diags: templateDiags(w.n, "unique", err)}
			}
			text := template.String(id)
			if w.seen[text] {
				w.dups++
				continue
			}
			w.seen[text] = true
		}
		w.items = append(w.items, item)
		added++
	}
	return added, Outcome{}
}

// afterPage decides whether the walk goes on, and moves the position when it does. A reason is why it stops.
func (w *walk) afterPage(returned, added int, outputs map[string]any, position *any) string {
	switch {
	case w.maxItems > 0 && len(w.items) >= w.maxItems:
		return stopMaxItems
	case returned == 0:
		return stopEmpty
	case added == 0 && stringParam(w.n, "unique") != "":
		return stopRepeat // a page of items all seen before: the API is going round
	}
	switch w.style {
	case pageOffset:
		if w.size > 0 && returned < w.size {
			return stopEnd
		}
		*position = (*position).(int) + returned
	case pagePage:
		if w.size > 0 && returned < w.size {
			return stopEnd
		}
		*position = (*position).(int) + 1
	default:
		return w.nextCursor(outputs, position)
	}
	return ""
}

// nextCursor reads the cursor the next page is asked with. No cursor ends the walk, and so does the same cursor twice
// (an API that ignores the cursor would otherwise return the same page for ever).
func (w *walk) nextCursor(outputs map[string]any, position *any) string {
	v, err := w.evalPage(stringParam(w.n, "next"), outputs, nil)
	text := ""
	if err == nil && v != nil {
		text = template.String(v)
	}
	switch {
	case err != nil || text == "" || text == "null":
		return stopEnd
	case template.String(*position) == text:
		return stopRepeat
	}
	*position = v
	return ""
}

func (w *walk) outputs(stopped string) map[string]any {
	return map[string]any{"items": w.items, "count": len(w.items), "pages": w.pages, "duplicates": w.dups, "stopped": stopped}
}

// finish writes the items when asked and reports the walk.
func (w *walk) finish(stopped string) Outcome {
	out := Outcome{Outputs: w.outputs(stopped)}
	into := stringParam(w.n, "into")
	if into == "" {
		return out
	}
	var text strings.Builder
	for _, item := range w.items {
		line, err := json.Marshal(item)
		if err != nil {
			return Outcome{Status: StatusError, Diags: diag.List{newDiag(w.n, diag.CodeNodeParam, map[string]string{"field": "into", "detail": err.Error()})}}
		}
		text.WriteString(w.s.Masker.String(string(line)) + "\n")
	}
	written := writeOutput(w.n, w.s, "saved", into+".ndjson", []byte(text.String()), false)
	if written.Diags.HasErrors() {
		return written
	}
	out.Outputs["file"] = written.Outputs["file"]
	return out
}
