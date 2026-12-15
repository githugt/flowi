// SPDX-License-Identifier: Apache-2.0

package dataset

import (
	"net/url"
	"slices"
	"strings"
)

// hidden replaces each part of a connection string an error quoted.
const hidden = "***"

// minHiddenLength is the shortest part worth hiding: a shorter one ("db", a one-digit port) is a common piece of
// ordinary words, and replacing it would mangle the message and hide nothing.
const minHiddenLength = 3

// redactedError is an error whose text no longer holds what the connection string held. It still unwraps to the
// original, so errors.Is and errors.As work (the text is what a person or a log would see).
type redactedError struct {
	text  string
	cause error
}

func (e *redactedError) Error() string { return e.text }
func (e *redactedError) Unwrap() error { return e.cause }

// redactServer hides the login, the address and the database of server wherever err quotes them. Drivers echo them in
// their errors ("failed to connect to user=… database=…", "Access denied for user …@host"), and the engine's masking
// only knows whole secret values, not the pieces of a connection string kept as one secret.
func redactServer(err error, server string) error {
	text := err.Error()
	out := text
	for _, part := range sensitiveParts(server) {
		out = strings.ReplaceAll(out, part, hidden)
	}
	if out == text {
		return err
	}
	return &redactedError{text: out, cause: err}
}

// secretNames returns the words that mark an option of a file path or URL as holding a secret ("password", "_key", "token").
func secretNames() []string {
	return []string{"password", "passwd", "pwd", "secret", "token", "key"}
}

// redactPassword hides only the secrets a SQLite server can carry: the password of a URL form
// ("sqlite://user:pw@host/file.db") and the value of an option named like a secret ("file.db?password=pw"). The rest,
// above all the path of the file, stays: it is no secret, and a person needs it to fix a wrong one.
func redactPassword(err error, server string) error {
	text := err.Error()
	out := text
	for _, part := range secretParts(server) {
		out = strings.ReplaceAll(out, part, hidden)
	}
	if out == text {
		return err
	}
	return &redactedError{text: out, cause: err}
}

// secretParts are the passwords and secret option values of server, longest first.
func secretParts(server string) []string {
	var parts []string
	if u, err := url.Parse(server); err == nil && u.Host != "" {
		password, _ := u.User.Password()
		parts = append(parts, password)
	}
	if _, query, found := strings.Cut(server, "?"); found {
		parts = append(parts, secretOptionValues(query)...)
	}
	parts = slices.DeleteFunc(parts, func(p string) bool { return len(p) < minHiddenLength })
	slices.SortStableFunc(parts, func(a, b string) int { return len(b) - len(a) })
	return slices.Compact(parts)
}

// secretOptionValues are the values of the options of a query string whose name marks a secret. It is read by hand,
// not with net/url, so that a malformed query still gives its values.
func secretOptionValues(query string) []string {
	var out []string
	for _, option := range strings.FieldsFunc(query, func(r rune) bool { return r == '&' || r == ';' }) {
		name, value, found := strings.Cut(option, "=")
		if found && isSecretName(name) {
			out = append(out, value)
		}
	}
	return out
}

func isSecretName(name string) bool {
	name = strings.ToLower(name)
	return slices.ContainsFunc(secretNames(), func(word string) bool { return strings.Contains(name, word) })
}

// sensitiveParts are the parts of server to hide, longest first so a part that holds another is replaced whole.
func sensitiveParts(server string) []string {
	parts := []string{server}
	parts = append(parts, urlParts(server)...)
	parts = append(parts, keyValueParts(server)...)
	parts = slices.DeleteFunc(parts, func(p string) bool { return len(p) < minHiddenLength })
	slices.SortStableFunc(parts, func(a, b string) int { return len(b) - len(a) })
	return slices.Compact(parts)
}

// urlParts are the user, password, host, port and database of a URL; none for a text that is not one.
func urlParts(server string) []string {
	u, err := url.Parse(server)
	if err != nil || u.Host == "" {
		return nil
	}
	password, _ := u.User.Password()
	return []string{u.User.Username(), password, u.Hostname(), u.Port(), strings.TrimPrefix(u.Path, "/")}
}

// keyValueParts are the values of a "host=… user=… password=…" string (PostgreSQL accepts one); none for a text that is not one.
func keyValueParts(server string) []string {
	var out []string
	for _, field := range strings.Fields(server) {
		if _, value, found := strings.Cut(field, "="); found {
			out = append(out, value)
		}
	}
	return out
}
