// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"strings"
)

// PersonalString reads a text setting at its effective value ("" when unset). It reads the settings through the library, so
// call it from a worker or a service method, never inside the UI goroutine's function (the actor).
func PersonalString(b Backend, key string) string {
	v, ok := b.Settings("").Get(key)
	if !ok {
		return ""
	}
	s, _ := v.Value.(string)
	return strings.TrimSpace(s)
}

// PersonalList reads a list-of-text setting at its effective value.
func PersonalList(b PreferencesBackend, key string) []string {
	v, ok := b.Settings("").Get(key)
	if !ok {
		return nil
	}
	switch list := v.Value.(type) {
	case []string:
		return append([]string(nil), list...)
	case []any:
		var out []string
		for _, e := range list {
			if s, isString := e.(string); isString {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}
