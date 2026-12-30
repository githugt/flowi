// SPDX-License-Identifier: Apache-2.0

package model

import (
	"crypto/sha256"
	"encoding/hex"
	"strings"
	"unicode"
)

// PathSafe is s when it can be one folder or file name, else a name made from it that can: "" stays "". Ids, version
// labels and overlay names come from files, a collection is often someone else's, and they are parts of paths. A value
// that is not safe is already reported as invalid where it is read; this keeps it from being used to reach other files.
// The same s always gives the same name, so references to it still agree.
func PathSafe(s string) string {
	if s == "" || isPathSegment(s) {
		return s
	}
	sum := sha256.Sum256([]byte(s))
	return "invalid-" + hex.EncodeToString(sum[:8])
}

func isPathSegment(s string) bool {
	return len(s) <= 200 && s != "." && s != ".." && !strings.ContainsAny(s, `/\:`) && !strings.ContainsFunc(s, unicode.IsControl)
}
