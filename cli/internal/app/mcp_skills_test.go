// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/samber/do/v2"

	"github.com/githugt/flowi/lib/skills"

	"github.com/githugt/flowi/cli/internal/cli"
)

// skillsEnv is a home folder and a current directory, apart from each other, so a test can tell which one a command used.
type skillsEnv struct {
	t         *testing.T
	home, cwd string
}

func newSkillsEnv(t *testing.T) *skillsEnv {
	t.Helper()
	return &skillsEnv{t: t, home: t.TempDir(), cwd: t.TempDir()}
}

func (e *skillsEnv) run(args ...string) (code int, out, errOut string) {
	e.t.Helper()
	var o, er bytes.Buffer
	env := cli.Env{Environ: []string{"FLOWI_CONFIG_DIR=" + filepath.Join(e.home, "config")}, Home: e.home, Cwd: e.cwd}
	code = Run(e.t.Context(), append([]string{"skills"}, args...), Stdio{Out: &o, Err: &er}, WithProvider(func(i do.Injector) { do.OverrideValue(i, env) }))
	return code, o.String(), er.String()
}

func wantSkills(t *testing.T) []skills.Skill {
	t.Helper()
	all, err := skills.All()
	if err != nil || len(all) != 5 {
		t.Fatalf("skills: %d %v", len(all), err)
	}
	return all
}

func TestSkills_Given_list_Then_every_skill_is_shown_with_its_description(t *testing.T) {
	e := newSkillsEnv(t)

	code, out, errOut := e.run("list")

	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	for _, s := range wantSkills(t) {
		if !strings.Contains(out, s.Name) || !strings.Contains(out, s.Description) {
			t.Errorf("%s is missing from:\n%s", s.Name, out)
		}
	}
}

func TestSkills_Given_list_as_json_Then_each_line_is_one_skill(t *testing.T) {
	e := newSkillsEnv(t)

	code, out, _ := e.run("list", "--output", "json")

	lines := strings.Split(strings.TrimSpace(out), "\n")
	if code != 0 || len(lines) != 5 {
		t.Fatalf("exit %d, %d lines:\n%s", code, len(lines), out)
	}
	var first struct{ Name, Description string }
	if err := json.Unmarshal([]byte(lines[0]), &first); err != nil || first.Name != "flowi-author" || first.Description == "" {
		t.Errorf("%v %+v", err, first)
	}
}

func TestSkills_Given_show_Then_the_whole_file_is_printed_and_a_wrong_name_is_a_usage_error(t *testing.T) {
	e := newSkillsEnv(t)

	code, out, _ := e.run("show", "flowi-explore")
	badCode, _, badErr := e.run("show", "flowi-explor")

	got, _ := skills.Select("flowi-explore")
	if code != 0 || out != got[0].Text {
		t.Errorf("exit %d, show did not print SKILL.md as it is:\n%s", code, out)
	}
	if badCode != 2 || !strings.Contains(badErr, "flowi-explore") {
		t.Errorf("exit %d: %s", badCode, badErr)
	}
}

func TestSkills_Given_install_without_options_Then_the_files_are_written_under_the_current_directory(t *testing.T) {
	e := newSkillsEnv(t)

	code, out, errOut := e.run("install")

	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	for _, s := range wantSkills(t) {
		file := filepath.Join(e.cwd, ".claude", "skills", s.Name, "SKILL.md")
		data, err := os.ReadFile(file)
		if err != nil || string(data) != s.Text {
			t.Errorf("%s: %v", file, err)
		}
		if !strings.Contains(out, file) {
			t.Errorf("the output does not say it wrote %s:\n%s", file, out)
		}
	}
	if _, err := os.Stat(filepath.Join(e.home, ".claude")); err == nil {
		t.Error("the home folder was written to without --user")
	}
}

func TestSkills_Given_install_user_Then_the_files_go_under_the_injected_home_not_a_fixed_one(t *testing.T) {
	e := newSkillsEnv(t)

	code, _, errOut := e.run("install", "--user", "flowi-author")

	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if _, err := os.Stat(filepath.Join(e.home, ".claude", "skills", "flowi-author", "SKILL.md")); err != nil {
		t.Error(err)
	}
	if entries, _ := os.ReadDir(filepath.Join(e.home, ".claude", "skills")); len(entries) != 1 {
		t.Errorf("only the named skill should be written, got %v", entries)
	}
	if _, err := os.Stat(filepath.Join(e.cwd, ".claude")); err == nil {
		t.Error("the current directory was written to with --user")
	}
}

func TestSkills_Given_install_dir_Then_a_relative_folder_is_taken_from_the_current_directory(t *testing.T) {
	e := newSkillsEnv(t)
	abs := filepath.Join(t.TempDir(), "elsewhere")

	code1, _, err1 := e.run("install", "--dir", "agent-skills", "flowi-explore")
	code2, _, err2 := e.run("install", "--dir", abs, "flowi-explore")

	if code1 != 0 || code2 != 0 {
		t.Fatalf("exit %d %d: %s %s", code1, code2, err1, err2)
	}
	for _, dir := range []string{filepath.Join(e.cwd, "agent-skills"), abs} {
		if _, err := os.Stat(filepath.Join(dir, "flowi-explore", "SKILL.md")); err != nil {
			t.Error(err)
		}
	}
}

func TestSkills_Given_dir_and_user_together_Then_it_is_a_usage_error(t *testing.T) {
	e := newSkillsEnv(t)

	code, _, errOut := e.run("install", "--dir", "x", "--user")

	if code != 2 || !strings.Contains(errOut, "dir") {
		t.Errorf("exit %d: %s", code, errOut)
	}
}

func TestSkills_Given_install_twice_Then_the_second_run_changes_nothing(t *testing.T) {
	e := newSkillsEnv(t)
	e.run("install")

	code, out, errOut := e.run("install")

	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if strings.Contains(out, "wrote ") || !strings.Contains(out, "unchanged ") || !strings.Contains(out, "0 of 5 skills written") {
		t.Errorf("the second install should report every file unchanged:\n%s", out)
	}
}

func TestSkills_Given_a_file_that_differs_Then_install_refuses_unless_force_and_prints_what_it_wrote(t *testing.T) {
	// Before: there was no installer, and copying the skills by hand over an edited copy lost the edit without a word.
	e := newSkillsEnv(t)
	mine := filepath.Join(e.cwd, ".claude", "skills", "flowi-explore", "SKILL.md")
	writeFile(t, mine, "my own version\n")

	code, _, errOut := e.run("install")
	kept, _ := os.ReadFile(mine)
	_, otherErr := os.Stat(filepath.Join(e.cwd, ".claude", "skills", "flowi-author"))
	forced, out, forcedErr := e.run("install", "--force")

	if code != 2 || !strings.Contains(errOut, mine) || !strings.Contains(errOut, "--force") {
		t.Errorf("exit %d: %s", code, errOut)
	}
	if string(kept) != "my own version\n" || otherErr == nil {
		t.Errorf("a refused install must write nothing (file now %q, another skill written: %v)", kept, otherErr == nil)
	}
	if data, _ := os.ReadFile(mine); forced != 0 || strings.Contains(string(data), "my own version") || !strings.Contains(out, "replaced "+mine) {
		t.Errorf("exit %d: %s\n%s\n%s", forced, forcedErr, out, data)
	}
}

func TestSkills_Given_install_as_json_Then_each_line_says_what_was_done_to_one_file(t *testing.T) {
	e := newSkillsEnv(t)

	code, out, _ := e.run("install", "--output", "json", "flowi-spec-sync")

	var got struct{ Name, Path, Action string }
	if err := json.Unmarshal([]byte(strings.TrimSpace(out)), &got); err != nil || code != 0 {
		t.Fatalf("exit %d: %v\n%s", code, err, out)
	}
	if got.Name != "flowi-spec-sync" || got.Action != "wrote" || !strings.HasSuffix(got.Path, filepath.Join("flowi-spec-sync", "SKILL.md")) {
		t.Errorf("%+v", got)
	}
}

func TestMCP_Given_the_skills_Then_they_are_listed_and_read_as_resources(t *testing.T) {
	e := newSendEnv(t)

	replies, _ := mcpSession(t, e, []string{"--collection", "User creation"}, mcpInit,
		`{"jsonrpc":"2.0","id":2,"method":"resources/list"}`,
		`{"jsonrpc":"2.0","id":3,"method":"resources/read","params":{"uri":"flowi://skills/flowi-run-and-debug"}}`,
		`{"jsonrpc":"2.0","id":4,"method":"resources/read","params":{"uri":"flowi://skills/nope"}}`,
	)

	// Before: the server offered tools only, so a client that does not read skill folders never saw the skills.
	if caps := mustJSON(reply(replies, 1)["result"].(map[string]any)["capabilities"]); !strings.Contains(caps, `"resources"`) || !strings.Contains(caps, `"prompts"`) {
		t.Errorf("capabilities: %s", caps)
	}
	listed := reply(replies, 2)["result"].(map[string]any)["resources"].([]any)
	if len(listed) != 5 {
		t.Fatalf("%d resources", len(listed))
	}
	first := listed[0].(map[string]any)
	if first["uri"] != "flowi://skills/flowi-author" || first["mimeType"] != "text/markdown" || first["description"] == "" {
		t.Errorf("first resource: %v", first)
	}
	want, _ := skills.Select("flowi-run-and-debug")
	contents := reply(replies, 3)["result"].(map[string]any)["contents"].([]any)[0].(map[string]any)
	if contents["text"] != want[0].Text || contents["mimeType"] != "text/markdown" {
		t.Errorf("resource text differs from the skill: %v", contents["mimeType"])
	}
	if reply(replies, 4)["error"] == nil {
		t.Error("an unknown skill resource must be an error")
	}
}

func TestMCP_Given_the_skills_Then_each_is_a_prompt_with_the_same_text(t *testing.T) {
	e := newSendEnv(t)
	all := wantSkills(t)
	lines := []string{mcpInit, `{"jsonrpc":"2.0","id":2,"method":"prompts/list"}`}
	for n, s := range all {
		lines = append(lines, `{"jsonrpc":"2.0","id":`+string(rune('3'+n))+`,"method":"prompts/get","params":{"name":"`+s.Name+`"}}`)
	}

	replies, _ := mcpSession(t, e, []string{"--collection", "User creation"}, lines...)

	listed := reply(replies, 2)["result"].(map[string]any)["prompts"].([]any)
	if len(listed) != len(all) {
		t.Fatalf("%d prompts", len(listed))
	}
	for n, s := range all {
		got := reply(replies, 3+n)["result"].(map[string]any)
		msg := got["messages"].([]any)[0].(map[string]any)
		text := msg["content"].(map[string]any)["text"]
		if msg["role"] != "user" || text != s.Text || got["description"] != s.Description {
			t.Errorf("%s: prompts/get differs from the skill (role %v)", s.Name, msg["role"])
		}
	}
}

func TestMCP_Given_the_skills_Then_the_server_instructions_point_at_them_and_the_default_tool_list_still_fits(t *testing.T) {
	e := newSendEnv(t)

	replies, _ := mcpSession(t, e, []string{"--collection", "User creation"}, mcpInit, `{"jsonrpc":"2.0","id":2,"method":"tools/list"}`)

	instructions, _ := reply(replies, 1)["result"].(map[string]any)["instructions"].(string)
	if !strings.Contains(instructions, "flowi-explore") || !strings.Contains(instructions, "flowi://skills/") {
		t.Errorf("instructions: %q", instructions)
	}
	// Skills ride on resources and prompts, so they cost nothing in the tool list that is paid for on every turn.
	if strings.Contains(mustJSON(reply(replies, 2)), "Workflow") {
		t.Error("a skill's text is in the tool list")
	}
}
