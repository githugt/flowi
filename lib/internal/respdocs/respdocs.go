// SPDX-License-Identifier: Apache-2.0

// Package respdocs keeps what an OpenAPI description says about the responses of an operation, so a run can tell a
// response the description documents from one it does not: which statuses, and which content types each of them has.
// It is written next to the request's response schemas when a description is imported, as <version>-responses.json.
package respdocs

import (
	"encoding/json"
	"fmt"
	"mime"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

// Docs maps a documented response key to the media types it can have. The key is an exact status ("404"), a range
// ("2XX") or "default". An empty list is a response the description gives no body.
type Docs map[string][]string

// Default is the key of the response that covers every status not named.
const Default = "default"

// FileName is the file of a version's documentation inside the request's .schemas folder.
func FileName(version string) string { return version + "-responses.json" }

// Path is where the documentation of version of the request kept in requestFile lives.
func Path(requestFile, version string) string {
	return filepath.Join(strings.TrimSuffix(requestFile, ".req.yaml")+".schemas", FileName(version))
}

// Encode is the file content of d: indented JSON with sorted keys, so a re-import changes nothing it need not.
func Encode(d Docs) ([]byte, error) {
	data, err := json.MarshalIndent(d, "", "  ")
	if err != nil {
		return nil, fmt.Errorf("encoding the response documentation: %w", err)
	}
	return append(data, '\n'), nil
}

// Read loads the documentation of version of the request kept in requestFile. ok is false when none is kept: the
// description was imported before Flowi kept it, or the request does not come from one.
func Read(requestFile, version string) (d Docs, ok bool) {
	data, err := os.ReadFile(Path(requestFile, version)) //nolint:gosec // a file Flowi wrote next to the request
	if err != nil {
		return nil, false
	}
	if json.Unmarshal(data, &d) != nil || d == nil {
		return nil, false // a cache nobody edits: a damaged file documents nothing
	}
	return d, true
}

// Lookup finds the documentation of status: the exact key first, then its range (404 → 4XX), then default.
func (d Docs) Lookup(status int) (media []string, documented bool) {
	for _, key := range []string{strconv.Itoa(status), strconv.Itoa(status/100) + "XX", Default} {
		if m, ok := d[key]; ok {
			return m, true
		}
	}
	return nil, false
}

// Statuses lists the keys the description documents, exact statuses and ranges first, in order, then default.
func (d Docs) Statuses() []string {
	keys := make([]string, 0, len(d))
	for k := range d {
		keys = append(keys, k)
	}
	slices.SortFunc(keys, func(a, b string) int {
		if (a == Default) != (b == Default) {
			if a == Default {
				return 1
			}
			return -1
		}
		return strings.Compare(a, b)
	})
	return keys
}

// MediaAllowed says whether a response with this Content-Type header is one of the allowed media types. Parameters
// (charset) are ignored; "application/*" and "*/*" are wildcards, as OpenAPI writes them.
func MediaAllowed(allowed []string, contentType string) bool {
	got, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		got = strings.ToLower(strings.TrimSpace(strings.SplitN(contentType, ";", 2)[0]))
	}
	for _, a := range allowed {
		a = strings.ToLower(strings.TrimSpace(a))
		switch {
		case a == got, a == "*/*":
			return true
		case strings.HasSuffix(a, "/*") && strings.HasPrefix(got, strings.TrimSuffix(a, "*")):
			return true
		}
	}
	return false
}

// ValidKey says whether key is a response key worth keeping: an exact status, a range or default. Anything else in a
// description is left out, so nothing but these shapes ever reaches a file.
func ValidKey(key string) bool {
	if key == Default {
		return true
	}
	if len(key) != 3 || key[0] < '1' || key[0] > '5' {
		return false
	}
	rest := key[1:]
	return rest == "XX" || (rest[0] >= '0' && rest[0] <= '9' && rest[1] >= '0' && rest[1] <= '9')
}
