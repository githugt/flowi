// SPDX-License-Identifier: Apache-2.0

package flowi

import "github.com/githugt/flowi/lib/mcp"

// specsTools returns the tools of the specs toolset. None are built yet: the registry in mcp_tools_api.go already lists it, so
// switching it on is not an error.
func (m *mcpTools) specsTools() []mcp.Tool { return nil }
