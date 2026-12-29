// SPDX-License-Identifier: Apache-2.0

package skills

// ToolCatalogue returns the name of every tool of Flowi's MCP toolkit, with the toolsets it is planned in (ADR 0034), in the
// order the skills teach them: flowi_read first because it is always on. A test keeps the skills in step with it: a skill
// may name only these tools, and each one is named by at least one skill. The same list is what a test in the library
// compares with the tools the server really registers.
func ToolCatalogue() []string {
	return []string{
		"flowi_read",
		"flowi_overview", "flowi_find", "flowi_get", "flowi_history",
		"flowi_send", "flowi_run_flow", "flowi_explain", "flowi_diff",
		"flowi_validate", "flowi_impact", "flowi_drift",
		"flowi_spec_check", "flowi_spec_apply", "flowi_mock_plan", "flowi_mock_apply",
		"flowi_create", "flowi_edit",
		"flowi_notebook", "flowi_notebook_run", "flowi_notebook_edit", "flowi_docs_preview",
	}
}

// ToolArguments returns, for each tool, the argument names the skills rely on. It is a subset of each tool's real schema (a
// tool may take more), so a test can check that every argument an example in a skill uses still exists, and a test against
// the registry can check that each name listed here is in the tool's schema.
func ToolArguments() map[string][]string {
	return map[string][]string{
		"flowi_read":          {"handle", "path", "offset", "limit", "grep", "context"},
		"flowi_overview":      {},
		"flowi_find":          {"kind", "text", "tag", "status", "method", "limit", "cursor"},
		"flowi_get":           {"ref", "kind", "version", "detail"},
		"flowi_history":       {"ref", "kind", "run", "limit", "cursor"},
		"flowi_send":          {"request", "version", "env", "with", "seed", "detail", "save"},
		"flowi_run_flow":      {"flow", "env", "inputs", "seed", "detail"},
		"flowi_explain":       {"request", "flow", "env", "run"},
		"flowi_diff":          {"request", "flow", "a", "b"},
		"flowi_validate":      {"limit", "cursor"},
		"flowi_impact":        {"request", "version"},
		"flowi_drift":         {"flow", "env", "inputs", "seed", "update"},
		"flowi_spec_check":    {"limit", "cursor"},
		"flowi_spec_apply":    {"only", "apply", "base"},
		"flowi_mock_plan":     {"limit", "cursor"},
		"flowi_mock_apply":    {"apply", "base"},
		"flowi_create":        {"kind", "apply"},
		"flowi_edit":          {"request", "flow", "ops", "base", "apply"},
		"flowi_notebook":      {"notebook", "cell", "detail", "limit", "cursor"},
		"flowi_notebook_run":  {"notebook", "cell", "env", "detail"},
		"flowi_notebook_edit": {"notebook", "op", "base", "apply"},
		"flowi_docs_preview":  {"limit", "cursor"},
	}
}
