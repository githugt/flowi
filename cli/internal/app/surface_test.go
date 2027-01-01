// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"bufio"
	"encoding/json"
	"path/filepath"
	"strings"
	"testing"
)

// Before: a notebook that does not exist, an input file that is not there, `ledger clean` with no run and an
// `ignore add` of an error were all exit 4 (a system failure), which a pipeline reads as "retry later" and not as "fix
// the command".
func TestExitCodes_Given_a_name_or_a_file_the_person_got_wrong_Then_it_is_exit_2_and_nothing_is_on_stdout(t *testing.T) {
	e := newSendEnv(t)
	missing := filepath.Join(e.dir, "no-such-file.yaml")
	tests := []struct {
		name string
		args []string
		want string // a part of what the person reads on standard error
	}{
		{"unknown command", []string{"bogus"}, `unknown command "bogus"`},
		{"unknown output format", []string{"--output", "yaml", "version"}, "unknown output format"},
		{"unknown flag", []string{"send", "--nope"}, "unknown flag"},
		{"unknown workspace", []string{"--workspace", "nowhere", "ls"}, "no such workspace"},
		{"notebook run of an unknown notebook", []string{"notebook", "run", "nope", "--collection", "User creation"}, "no such notebook"},
		{"notebook export of an unknown notebook", []string{"notebook", "export", "nope", "--collection", "User creation"}, "no such notebook"},
		{"sync with a file that is not there", []string{"sync", missing, "--collection", "User creation"}, "no-such-file.yaml"},
		{"import with a file that is not there", []string{"import", "openapi", missing, "--collection", "User creation"}, "no-such-file.yaml"},
		{"ledger clean with neither a run nor --all", []string{"ledger", "clean", "--collection", "User creation"}, "give a run id, or --all"},
		{"ignoring an error", []string{"ignore", "add", "FLW-REF-004", "--collection", "User creation"}, "an error cannot be ignored"},
		{"ignore ls of an unknown collection", []string{"ignore", "ls", "--collection", "Nowhere"}, `no mounted collection "Nowhere"`},
		{"destination ls of an unknown collection", []string{"destination", "ls", "--collection", "Nowhere"}, `no mounted collection "Nowhere"`},
		{"destination test of an unknown destination", []string{"destination", "test", "nope", "--collection", "User creation"}, "no destination called"},
		{"coverage of an unknown collection", []string{"coverage", "--collection", "Nowhere"}, `no mounted collection "Nowhere"`},
		{"drift of an unknown flow", []string{"drift", "user-creaton", "--collection", "User creation"}, "no flow matches"},
		{"export of an unknown flow", []string{"export", "k6", "nope"}, "no flow matches"},
		{"run of an unknown flow", []string{"run", "user-creaton"}, "no flow matches"},
		{"secret get of an unknown environment", []string{"secret", "get", "nowhere", "password"}, "no secret password in environment nowhere"},
		{"env set in an unknown environment", []string{"env", "set", "nowhere", "x", "1"}, "nowhere"},
		{"config set of an unknown setting", []string{"config", "set", "nope", "1"}, "FLW-SET-001"},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			code, out, errOut := e.run(t.Context(), tc.args...)

			if code != 2 {
				t.Errorf("exit %d, want 2: %s", code, errOut)
			}
			if !strings.Contains(errOut, tc.want) {
				t.Errorf("standard error does not say %q: %s", tc.want, errOut)
			}
			if out != "" {
				t.Errorf("a failed command wrote results to standard output: %q", out)
			}
		})
	}
}

// A command that lists things and takes --output json writes JSON and nothing else on standard output, so
// `flowi … | jq` works: one document or one document per line.
func TestOutputJSON_Given_the_listing_commands_Then_standard_output_is_only_JSON_and_holds_no_secret(t *testing.T) {
	e := newSendEnv(t)
	lists := [][]string{
		{"env", "ls"}, {"ignore", "ls"}, {"destination", "ls"}, {"schedule", "ls"}, {"workspaces", "ls"}, {"blueprint", "ls"},
		{"notebook", "ls", "--collection", "User creation"}, {"secret", "ls"}, {"skills", "list"}, {"ledger", "ls", "--collection", "User creation"}, {"overlay", "ls"}, {"auth", "tokens"},
		{"impact", "auth/login", "--collection", "User creation"}, {"coverage"}, {"migrate"}, {"changelog"},
	}
	for _, args := range lists {
		t.Run(strings.Join(args, " "), func(t *testing.T) {
			code, out, errOut := e.run(t.Context(), append([]string{"--output", "json"}, args...)...)

			if code != 0 {
				t.Fatalf("exit %d: %s", code, errOut)
			}
			if !onlyJSON(out) {
				t.Errorf("standard output is not JSON:\n%s", out)
			}
			if strings.Contains(out+errOut, demoPassword) {
				t.Errorf("the secret is in the output:\n%s%s", out, errOut)
			}
		})
	}
}

// onlyJSON says whether text is one JSON document, or one per line (NDJSON); an empty text counts, as no events.
func onlyJSON(text string) bool {
	if strings.TrimSpace(text) == "" || json.Valid([]byte(text)) {
		return true
	}
	sc := bufio.NewScanner(strings.NewReader(text))
	sc.Buffer(nil, 1<<20)
	for sc.Scan() {
		if line := strings.TrimSpace(sc.Text()); line != "" && !json.Valid([]byte(line)) {
			return false
		}
	}
	return sc.Err() == nil
}

func TestOutputJSON_Given_a_send_Then_standard_output_is_the_event_stream_and_holds_no_secret(t *testing.T) {
	e := newSendEnv(t)

	code, out, errOut := e.run(t.Context(), "--output", "json", "send", "auth/login", "--env", "local", "--with", "email=ada@example.com")

	if code != 0 {
		t.Fatalf("exit %d: %s", code, errOut)
	}
	if !onlyJSON(out) || !strings.Contains(out, `"event":"RunStarted"`) {
		t.Errorf("standard output is not the event stream:\n%s", out)
	}
	if strings.Contains(out+errOut, demoPassword) {
		t.Errorf("the password is in the output")
	}
}
