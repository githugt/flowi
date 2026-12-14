// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"strings"

	"github.com/githugt/flowi/lib/internal/secretcmd"
)

// secretProvidersKey is the personal setting that defines the external secret providers (name=command). Only the
// user layer, the environment and the flags can set it: a collection file cannot, so it cannot make Flowi run a command.
const secretProvidersKey = "secrets.providers"

// secretProviders returns the entries of secrets.providers for the engine.
func (w *Workspace) secretProviders() []string {
	v, _ := w.Settings().Resolved(Scope{}).Get(secretProvidersKey)
	switch list := v.Value.(type) {
	case []string:
		return list
	case []any:
		out := make([]string, 0, len(list))
		for _, e := range list {
			if s, ok := e.(string); ok {
				out = append(out, s)
			}
		}
		return out
	}
	return nil
}

// secretProviderNames lists the providers defined in the person's settings, in the order written. An entry that
// cannot be read is an error naming it.
func (w *Workspace) secretProviderNames() ([]string, error) {
	entries := w.secretProviders()
	if _, err := secretcmd.ParseProviders(entries); err != nil {
		return nil, err
	}
	names := make([]string, 0, len(entries))
	for _, e := range entries {
		head, _, _ := cutProviderEntry(e)
		names = append(names, head)
	}
	return names, nil
}

// cutProviderEntry splits "name@timeout=command" into its name and command.
func cutProviderEntry(entry string) (name, command string, ok bool) {
	head, command, ok := strings.Cut(entry, "=")
	name, _, _ = strings.Cut(strings.TrimSpace(head), "@")
	return name, command, ok
}
