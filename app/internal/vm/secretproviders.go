// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"
	"strings"
)

// providersKey is the personal setting that defines the external secret providers, one `name=command` entry each
// (`name@30s=command` for a time limit). Only the names leave this file: the commands stay in the person's settings.
const providersKey = "secrets.providers"

// SecretProviderNames lists the providers defined in the personal setting secrets.providers, sorted and without repeats.
// It reads names only, never a command.
func SecretProviderNames(b PreferencesBackend) []string {
	var out []string
	for _, entry := range PersonalList(b, providersKey) {
		head, _, ok := strings.Cut(entry, "=")
		if !ok {
			continue
		}
		name, _, _ := strings.Cut(head, "@")
		if name = strings.TrimSpace(name); name != "" {
			out = append(out, name)
		}
	}
	slices.Sort(out)
	return slices.Compact(out)
}

// SecretProvidersNote says where providers are defined, and that none is yet when names is empty. A provider is a
// command that runs on this computer, so it is defined in the person's own settings and never by a collection.
func SecretProvidersNote(names []string) string {
	const where = "Providers are defined in your personal settings (secrets.providers), not in a collection or an environment file; a file only names one and gives a reference."
	if len(names) == 0 {
		return "No provider is defined yet. " + where
	}
	return where
}

// Providers are the provider names a secret of this environment may use.
func (e *Environment) Providers() []string { return nonNilStrings(SecretProviderNames(e.b)) }

// ProvidersNote is SecretProvidersNote for this environment's providers.
func (e *Environment) ProvidersNote() string { return SecretProvidersNote(SecretProviderNames(e.b)) }

func nonNilStrings(s []string) []string {
	if s == nil {
		return []string{}
	}
	return s
}
