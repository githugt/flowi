// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge

import (
	"encoding/json"
	"fmt"
	"unicode/utf8"
)

// savedValueMax is how much of a long value the list shows.
const savedValueMax = 120

// SavedValueView is one value that an extract or set step kept, for the saved-values list.
type SavedValueView struct {
	Name  string `json:"name"`
	Scope string `json:"scope"` // request, collection or global
	Value string `json:"value"` // as text, cut when long
}

// SavedValues lists what other sends and runs have kept so far that the request can read, nearest scope first. They
// live in memory: they are gone when Flowi closes.
func (s *RequestService) SavedValues(node string) []SavedValueView {
	out := []SavedValueView{}
	s.with(node, func(o *openRequest) {
		for _, v := range s.app.backend.SavedValues(o.req.Target()) {
			out = append(out, SavedValueView{Name: v.Name, Scope: v.Scope, Value: savedText(v.Value)})
		}
	})
	return out
}

// ForgetSaved drops one kept value of the request's view: scope is request, collection or global.
func (s *RequestService) ForgetSaved(node, scope, name string) {
	s.with(node, func(o *openRequest) { s.app.backend.ForgetSaved(scope, o.req.Target(), name) })
}

// ClearSaved drops every value kept for this request's collection, its own and its requests', and says how many went.
// Global values belong to no collection: ForgetSaved drops those one at a time.
func (s *RequestService) ClearSaved(node string) int {
	n := 0
	s.with(node, func(o *openRequest) { n = s.app.backend.ClearSaved(o.req.Target().Collection) })
	return n
}

// savedText writes a kept value as one short line.
func savedText(v any) string {
	text, ok := v.(string)
	if !ok {
		b, err := json.Marshal(v)
		if err != nil {
			text = fmt.Sprint(v)
		} else {
			text = string(b)
		}
	}
	if utf8.RuneCountInString(text) > savedValueMax {
		return string([]rune(text)[:savedValueMax]) + "…"
	}
	return text
}
