// SPDX-License-Identifier: Apache-2.0

package specdiff

import (
	"strings"

	"github.com/goccy/go-yaml"
	"github.com/goccy/go-yaml/ast"
	"github.com/goccy/go-yaml/parser"
)

// Version is the version the owner gave the API, info.version, of an OpenAPI 3 or Swagger 2.0 description (YAML or JSON).
// It is "" when the description has none, or it is not a plain value, or the document cannot be read. A number written
// without quotes keeps the way it was written, so 1.0 is "1.0" and not "1".
func Version(data []byte) string {
	file, err := parser.ParseBytes(data, 0)
	if err != nil {
		return ""
	}
	path, err := yaml.PathString("$.info.version")
	if err != nil {
		return ""
	}
	node, err := path.FilterFile(file)
	if err != nil {
		return ""
	}
	switch n := node.(type) {
	case *ast.StringNode:
		return strings.TrimSpace(n.Value)
	case *ast.IntegerNode, *ast.FloatNode:
		return strings.TrimSpace(n.String())
	}
	return ""
}
