// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"cmp"
	"regexp"
	"slices"
	"strings"
)

// TagCoverage is how many of the operations filed under a tag some flow calls.
type TagCoverage struct {
	Name        string
	Used, Total int
}

// OperationTag is the group a request is filed under: its top folder, which an OpenAPI import names after the tag.
func OperationTag(request string) string {
	tag, _, ok := strings.Cut(request, "/")
	if !ok {
		return "untagged"
	}
	return tag
}

// CountByTag adds one operation to its tag, keeping the tags in name order.
func CountByTag(tags []TagCoverage, request string, used bool) []TagCoverage {
	name := OperationTag(request)
	i, found := slices.BinarySearchFunc(tags, name, func(t TagCoverage, name string) int { return cmp.Compare(t.Name, name) })
	if !found {
		tags = slices.Insert(tags, i, TagCoverage{Name: name})
	}
	tags[i].Total++
	if used {
		tags[i].Used++
	}
	return tags
}

// templateName is a {{name}} in an address; leadingBase is one at its start that stands for where the API is.
var (
	templateName = regexp.MustCompile(`\{\{\s*([^{}]*?)\s*\}\}`)
	leadingBase  = regexp.MustCompile(`^(\{\{[^{}]*\}\}|[A-Za-z][A-Za-z0-9+.-]*://[^/?#]*)`)
)

// OperationPath is the path of a request's address the way a description writes it: without where the API is or the
// query, and with {name} for a value to be filled in.
func OperationPath(address string) string {
	path, _, _ := strings.Cut(leadingBase.ReplaceAllString(address, ""), "?")
	path = templateName.ReplaceAllString(path, "{$1}")
	if path == "" {
		return "/"
	}
	return path
}
