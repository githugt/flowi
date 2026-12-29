// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"slices"
	"testing"

	"github.com/githugt/flowi/lib/skills"
)

// allMCPTools builds every tool of every toolset over a workspace that may write.
func allMCPTools(t *testing.T) map[string]map[string]any {
	t.Helper()
	w, _, _ := notebookWorkspace(t, "# Notes\n")
	m, err := newMCPTools(w, MCPOptions{Toolsets: MCPToolsetNames(), AllowWrites: true, AllowEnvs: []string{AllEnvs}})
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string]any{}
	for _, tl := range m.tools() {
		props, _ := tl.InputSchema["properties"].(map[string]any)
		out[tl.Name] = props
	}
	return out
}

func TestSkills_Given_the_real_tool_registry_Then_the_skills_name_exactly_its_tools(t *testing.T) {
	// Before: the skills were written against a planned catalogue, so a renamed or missing tool would have been
	// taught to the model and failed only when it tried it.
	offered := allMCPTools(t)

	for _, name := range skills.ToolCatalogue() {
		if _, ok := offered[name]; !ok {
			t.Errorf("the skills name %s, which no toolset offers", name)
		}
	}
	for name := range offered {
		if !slices.Contains(skills.ToolCatalogue(), name) {
			t.Errorf("%s is offered but no skill names it", name)
		}
	}
}

func TestSkills_Given_the_real_tool_schemas_Then_every_argument_a_skill_uses_exists(t *testing.T) {
	offered := allMCPTools(t)

	for tool, args := range skills.ToolArguments() {
		props, ok := offered[tool]
		if !ok {
			continue // the test above reports a missing tool
		}
		for _, a := range args {
			if _, ok := props[a]; !ok {
				t.Errorf("%s: a skill uses the argument %q, which is not in its schema", tool, a)
			}
		}
	}
}
