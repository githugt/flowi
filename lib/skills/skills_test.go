// SPDX-License-Identifier: Apache-2.0

package skills_test

import (
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/mcp"
	"github.com/githugt/flowi/lib/skills"
)

func mustAll(t *testing.T) []skills.Skill {
	t.Helper()
	all, err := skills.All()
	if err != nil {
		t.Fatalf("All: %v", err)
	}
	return all
}

func wantNames() []string {
	return []string{"flowi-author", "flowi-explore", "flowi-notebooks", "flowi-run-and-debug", "flowi-spec-sync"}
}

func TestAll_Given_the_embedded_files_When_listed_Then_the_five_skills_come_sorted_and_named_after_their_folder(t *testing.T) {
	all := mustAll(t)

	var got []string
	for _, s := range all {
		got = append(got, s.Name)
	}

	if !slices.Equal(got, wantNames()) {
		t.Fatalf("skills = %v, want %v", got, wantNames())
	}
}

func TestAll_Given_each_skill_When_checked_Then_the_size_limits_and_the_frontmatter_hold(t *testing.T) {
	for _, s := range mustAll(t) {
		t.Run(s.Name, func(t *testing.T) {
			if n := len([]rune(s.Description)); n == 0 || n > skills.MaxDescription {
				t.Errorf("description has %d characters, want 1..%d", n, skills.MaxDescription)
			}
			if !strings.HasPrefix(s.Description, "Use when") {
				t.Errorf("the description must say when to use the skill: %q", s.Description)
			}
			if strings.ContainsAny(s.Description, "\n") {
				t.Errorf("the description must be one line")
			}
			if n := strings.Count(s.Text, "\n"); n >= skills.MaxLines {
				t.Errorf("the file has %d lines, want fewer than %d", n, skills.MaxLines)
			}
			if !strings.HasSuffix(s.Text, "\n") || strings.Contains(s.Text, "\r") {
				t.Errorf("the file must end with a newline and use \\n line ends")
			}
		})
	}
}

func TestAll_Given_each_skill_When_its_headings_are_read_Then_workflow_calls_recovery_guardrails_come_in_that_order(t *testing.T) {
	for _, s := range mustAll(t) {
		t.Run(s.Name, func(t *testing.T) {
			var got []string
			for _, l := range strings.Split(s.Body, "\n") {
				if h, ok := strings.CutPrefix(l, "## "); ok {
					got = append(got, h)
				}
			}
			want := []string{"Workflow", "Calls", "Recovery", "Guardrails"}
			if !slices.Equal(got, want) {
				t.Errorf("sections = %v, want %v", got, want)
			}
		})
	}
}

func TestParse_Given_broken_frontmatter_When_parsed_Then_it_says_what_is_wrong(t *testing.T) {
	tests := map[string]string{
		"no frontmatter": "# just a page\n",
		"not closed":     "---\nname: a\ndescription: b\n",
		"no name":        "---\ndescription: b\n---\nbody\n",
		"no description": "---\nname: a\n---\nbody\n",
		"invalid yaml":   "---\nname: a\ndescription: use when: this\n---\nbody\n",
	}
	for name, text := range tests {
		t.Run(name, func(t *testing.T) {
			if _, err := skills.Parse(text); err == nil {
				t.Fatalf("Parse accepted %q", text)
			}
		})
	}
}

func TestParse_Given_crlf_line_ends_When_parsed_Then_the_frontmatter_is_still_read(t *testing.T) {
	s, err := skills.Parse("---\r\nname: a\r\ndescription: Use when b\r\n---\r\nbody\r\n")
	if err != nil || s.Name != "a" || s.Description != "Use when b" {
		t.Fatalf("Parse = %+v, %v", s, err)
	}
}

func TestSelect_Given_an_unknown_name_When_selected_Then_the_error_lists_the_skills(t *testing.T) {
	_, err := skills.Select("flowi-explor")

	if !errors.Is(err, skills.ErrUnknown) || !strings.Contains(err.Error(), "flowi-explore") {
		t.Fatalf("err = %v", err)
	}
}

// toolMention finds a tool name the way a model reads one: `flowi_` and lower-case words.
var toolMention = regexp.MustCompile(`flowi_[a-z_]+`)

func TestToolCatalogue_Given_the_skills_When_compared_Then_every_tool_they_name_is_in_the_catalogue(t *testing.T) {
	// Before: nothing tied the skills to the tools, so a renamed tool left a skill sending the model to a name that did not exist.
	catalogue := skills.ToolCatalogue()
	for _, s := range mustAll(t) {
		for _, m := range toolMention.FindAllString(s.Text, -1) {
			if !slices.Contains(catalogue, m) {
				t.Errorf("%s names %q, which is not in the tool catalogue", s.Name, m)
			}
		}
	}
}

func TestToolCatalogue_Given_the_catalogue_When_compared_Then_every_tool_is_named_by_at_least_one_skill(t *testing.T) {
	var all strings.Builder
	for _, s := range mustAll(t) {
		all.WriteString(s.Text)
	}
	seen := map[string]bool{}
	for _, m := range toolMention.FindAllString(all.String(), -1) {
		seen[m] = true
	}

	for _, tool := range skills.ToolCatalogue() {
		if !seen[tool] {
			t.Errorf("no skill names %s", tool)
		}
	}
}

func TestToolCatalogue_Given_the_catalogue_When_counted_Then_it_has_the_twenty_two_tools_of_the_adr_without_repeats(t *testing.T) {
	c := skills.ToolCatalogue()

	if len(c) != 22 {
		t.Errorf("%d tools", len(c))
	}
	sorted := slices.Sorted(slices.Values(c))
	if len(slices.Compact(sorted)) != len(c) {
		t.Errorf("a tool is listed twice: %v", c)
	}
	args := skills.ToolArguments()
	for _, tool := range c {
		if _, ok := args[tool]; !ok {
			t.Errorf("ToolArguments has no entry for %s", tool)
		}
	}
	if len(args) != len(c) {
		t.Errorf("ToolArguments has %d entries for %d tools", len(args), len(c))
	}
}

// exampleLine is an example call: a tool name, a space and a JSON object, alone on a line of a code block.
var exampleLine = regexp.MustCompile(`^(flowi_[a-z_]+) (\{.*\})$`)

func TestAll_Given_the_example_calls_When_parsed_Then_each_is_JSON_and_uses_only_arguments_the_tool_has(t *testing.T) {
	args := skills.ToolArguments()
	examples := 0
	for _, s := range mustAll(t) {
		for _, l := range strings.Split(s.Body, "\n") {
			m := exampleLine.FindStringSubmatch(l)
			if m == nil {
				if strings.HasPrefix(l, "flowi_") {
					t.Errorf("%s: an example call must be a tool name and a JSON object: %q", s.Name, l)
				}
				continue
			}
			examples++
			var got map[string]any
			if err := json.Unmarshal([]byte(m[2]), &got); err != nil {
				t.Errorf("%s: %q is not JSON: %v", s.Name, l, err)
			}
			for arg := range got {
				if !slices.Contains(args[m[1]], arg) {
					t.Errorf("%s: %s has no argument %q (the skills know %v)", s.Name, m[1], arg, args[m[1]])
				}
			}
		}
	}
	if examples < 25 {
		t.Errorf("only %d example calls", examples)
	}
}

func TestAll_Given_the_recovery_sections_When_read_Then_every_code_they_name_is_a_failure_code_of_the_server(t *testing.T) {
	codes := []string{
		mcp.CodeInvalidArguments, mcp.CodeInvalidCollection, mcp.CodeNotFound, mcp.CodeAmbiguous, mcp.CodeOutOfScope,
		mcp.CodeReadOnly, mcp.CodeToolsetOff, mcp.CodeNeedsConfirm, mcp.CodeConflict, mcp.CodeTooLarge, mcp.CodeExpiredHandle,
		mcp.CodeRateLimited, mcp.CodeUpstream, mcp.CodeInternal,
	}
	code := regexp.MustCompile("`([a-z_]+)`")
	for _, s := range mustAll(t) {
		_, recovery, _ := strings.Cut(s.Body, "## Recovery")
		recovery, _, _ = strings.Cut(recovery, "## Guardrails")
		found := 0
		for _, l := range strings.Split(recovery, "\n") {
			head, _, ok := strings.Cut(l, ":")
			if !strings.HasPrefix(l, "- `") || !ok {
				continue
			}
			for _, m := range code.FindAllStringSubmatch(head, -1) {
				found++
				if !slices.Contains(codes, m[1]) {
					t.Errorf("%s: %q is not a failure code", s.Name, m[1])
				}
			}
		}
		if found < 5 {
			t.Errorf("%s: only %d failure codes in its recovery section", s.Name, found)
		}
	}
}

func TestAll_Given_the_skills_When_scanned_Then_they_hold_nothing_that_looks_like_a_secret(t *testing.T) {
	secret := regexp.MustCompile(`(?i)(bearer\s+[a-z0-9._-]{12,}|sk-[a-z0-9]{12,}|password"?\s*[:=]\s*"[^"{]+")`)
	for _, s := range mustAll(t) {
		if m := secret.FindString(s.Text); m != "" {
			t.Errorf("%s holds %q", s.Name, m)
		}
	}
}

func TestInstall_Given_an_empty_folder_When_installed_Then_each_skill_is_written_under_its_name(t *testing.T) {
	dir := t.TempDir()

	got, err := skills.Install(dir, false)

	if err != nil {
		t.Fatal(err)
	}
	if len(got) != len(wantNames()) {
		t.Fatalf("%d results", len(got))
	}
	for _, s := range mustAll(t) {
		data, err := os.ReadFile(filepath.Join(dir, s.Name, "SKILL.md"))
		if err != nil || string(data) != s.Text {
			t.Errorf("%s: %v", s.Name, err)
		}
	}
	for _, r := range got {
		if r.Action != skills.Wrote {
			t.Errorf("%s: %s", r.Name, r.Action)
		}
	}
}

func TestInstall_Given_names_When_installed_Then_only_those_are_written(t *testing.T) {
	dir := t.TempDir()

	got, err := skills.Install(dir, false, "flowi-explore")

	if err != nil || len(got) != 1 {
		t.Fatalf("%v %v", got, err)
	}
	entries, _ := os.ReadDir(dir)
	if len(entries) != 1 || entries[0].Name() != "flowi-explore" {
		t.Errorf("folder holds %v", entries)
	}
}

func TestInstall_Given_installed_skills_When_installed_again_Then_nothing_is_rewritten(t *testing.T) {
	dir := t.TempDir()
	if _, err := skills.Install(dir, false); err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "flowi-explore", "SKILL.md")
	old := mustStat(t, file)

	got, err := skills.Install(dir, false)

	if err != nil {
		t.Fatal(err)
	}
	for _, r := range got {
		if r.Action != skills.Unchanged {
			t.Errorf("%s: %s", r.Name, r.Action)
		}
	}
	if !os.SameFile(mustStat(t, file), old) { // a write goes through a rename, which makes a new file
		t.Errorf("an identical file was written again")
	}
}

func mustStat(t *testing.T, file string) os.FileInfo {
	t.Helper()
	info, err := os.Stat(file)
	if err != nil {
		t.Fatal(err)
	}
	return info
}

func TestInstall_Given_a_different_file_When_installed_without_force_Then_it_is_refused_and_nothing_is_written(t *testing.T) {
	// Before: there was no installer; a copy that someone had edited by hand would have been overwritten silently.
	dir := t.TempDir()
	mine := filepath.Join(dir, "flowi-explore", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(mine), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mine, []byte("my own notes\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	_, err := skills.Install(dir, false)

	var conflict *skills.ConflictError
	if !errors.As(err, &conflict) || len(conflict.Paths) != 1 || conflict.Paths[0] != mine {
		t.Fatalf("err = %v", err)
	}
	if data, _ := os.ReadFile(mine); string(data) != "my own notes\n" {
		t.Errorf("the file was changed: %q", data)
	}
	if _, err := os.Stat(filepath.Join(dir, "flowi-author")); !errors.Is(err, os.ErrNotExist) {
		t.Errorf("another skill was written although the install was refused: %v", err)
	}
}

func TestInstall_Given_a_different_file_When_installed_with_force_Then_it_is_replaced(t *testing.T) {
	dir := t.TempDir()
	mine := filepath.Join(dir, "flowi-explore", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(mine), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(mine, []byte("old\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := skills.Install(dir, true, "flowi-explore")

	if err != nil || len(got) != 1 || got[0].Action != skills.Replaced {
		t.Fatalf("%v %v", got, err)
	}
	if data, _ := os.ReadFile(mine); !strings.Contains(string(data), "name: flowi-explore") {
		t.Errorf("not replaced: %q", data)
	}
}

func TestInstall_Given_a_file_with_crlf_line_ends_When_installed_Then_it_counts_as_the_same(t *testing.T) {
	dir := t.TempDir()
	s, err := skills.Select("flowi-explore")
	if err != nil {
		t.Fatal(err)
	}
	file := filepath.Join(dir, "flowi-explore", "SKILL.md")
	if err := os.MkdirAll(filepath.Dir(file), 0o750); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(file, []byte(strings.ReplaceAll(s[0].Text, "\n", "\r\n")), 0o600); err != nil {
		t.Fatal(err)
	}

	got, err := skills.Install(dir, false, "flowi-explore")

	if err != nil || got[0].Action != skills.Unchanged {
		t.Fatalf("%v %v", got, err)
	}
}

func TestInstall_Given_an_unknown_skill_When_installed_Then_nothing_is_written(t *testing.T) {
	dir := t.TempDir()

	_, err := skills.Install(dir, false, "flowi-explore", "flowi-nope")

	if !errors.Is(err, skills.ErrUnknown) {
		t.Fatalf("err = %v", err)
	}
	if entries, _ := os.ReadDir(dir); len(entries) != 0 {
		t.Errorf("folder holds %v", entries)
	}
}
