// SPDX-License-Identifier: Apache-2.0

package snippet

import (
	"slices"
	"strings"

	"github.com/githugt/flowi/lib/engine"
	"github.com/githugt/flowi/lib/importers"
)

// LeftOutPlaceholder stands for a credential a snippet leaves out.
const LeftOutPlaceholder = "<secret>"

// LeaveOut returns r with everything its names say is a credential replaced by a placeholder, wherever the value came
// from: a token typed into a header, or taken from a response, is as much a credential as a secret of the vault. The
// second result says what was replaced, for the person to read. r is not changed.
//
// Before: a snippet "without secrets" hid only vault secrets, and printed a live token taken from a login in full.
func LeaveOut(r engine.PreviewRequest) (engine.PreviewRequest, []string) {
	var left []string

	r.Headers = slices.Clone(r.Headers)
	for i, h := range r.Headers {
		if !importers.SensitiveHeader(h.Name) || h.Value == "" || importers.HasVar(h.Value) {
			continue
		}
		if !strings.Contains(h.Value, LeftOutPlaceholder) { // a vault secret already reads as one
			r.Headers[i].Value = leftOutValue(h.Value)
		}
		left = append(left, "the "+h.Name+" header")
	}

	url, login := leaveOutPassword(r.URL)
	url, params := importers.RedactQuery(url, LeftOutPlaceholder)
	r.URL = url
	if login {
		left = append(left, "the login in the address")
	}
	for _, p := range params {
		left = append(left, "the "+p+" query parameter")
	}

	body, names := importers.RedactText(r.Body, LeftOutPlaceholder)
	r.Body = body
	for _, n := range names {
		left = append(left, n+" in the body")
	}

	r.Parts = slices.Clone(r.Parts)
	for i, p := range r.Parts {
		if importers.SensitiveHeader(p.Name) && p.Value != "" && !importers.HasVar(p.Value) {
			r.Parts[i].Value = LeftOutPlaceholder
			left = append(left, "the "+p.Name+" field")
		}
	}

	params2, connection := importers.RedactText(r.ConnectionParams, LeftOutPlaceholder)
	r.ConnectionParams = params2
	for _, n := range connection {
		left = append(left, n+" in the connection parameters")
	}
	return r, left
}

// leaveOutPassword replaces the password of a login written into an address, keeping the user name, which the tools
// that take such an address need. A login with no password is kept too, except in a web address, where a lone name is
// usually a token.
func leaveOutPassword(address string) (string, bool) {
	scheme, rest, ok := strings.Cut(address, "://")
	if !ok || importers.HasVar(scheme) {
		return address, false
	}
	end := strings.IndexAny(rest, "/?#")
	if end < 0 {
		end = len(rest)
	}
	at := strings.LastIndex(rest[:end], "@")
	if at < 0 {
		return address, false
	}
	user, password, hasPassword := strings.Cut(rest[:at], ":")
	switch {
	case hasPassword && password != "" && !importers.HasVar(password):
		return scheme + "://" + user + ":" + LeftOutPlaceholder + rest[at:], true
	case !hasPassword && (scheme == "http" || scheme == "https") && !importers.HasVar(user):
		return scheme + "://" + LeftOutPlaceholder + rest[at:], true
	}
	return address, false
}

// leftOutValue keeps the scheme of an Authorization-like value, which says how the request signs in.
func leftOutValue(value string) string {
	scheme, rest, found := strings.Cut(value, " ")
	if !found || rest == "" {
		return LeftOutPlaceholder
	}
	switch strings.ToLower(scheme) {
	case "bearer":
		return scheme + " <token>"
	case "basic", "token", "apikey":
		return scheme + " " + LeftOutPlaceholder
	}
	return LeftOutPlaceholder
}
