// SPDX-License-Identifier: Apache-2.0

package flowi

import "github.com/githugt/flowi/lib/mcp"

// authorTools returns the tools of the author toolset. None are built yet: the registry in mcp_tools_api.go already lists it, so
// switching it on is not an error.
func (m *mcpTools) authorTools() []mcp.Tool { return nil }
