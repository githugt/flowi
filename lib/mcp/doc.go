// SPDX-License-Identifier: Apache-2.0

// Package mcp is a small Model Context Protocol server over standard input and output: JSON-RPC 2.0, one message per
// line, the tools capability only. It knows nothing about Flowi: callers hand it Tools and it lists and calls them.
//
// Only the part of the protocol an agent needs to use tools is implemented: initialize (with version negotiation), the
// initialized notification, ping, tools/list and tools/call. Resources, prompts, sampling and progress are not offered,
// and the server says so in its capabilities. Standard output carries protocol messages and nothing else.
package mcp
