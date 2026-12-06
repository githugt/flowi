// SPDX-License-Identifier: Apache-2.0

package diag

import (
	"strings"
	"testing"
)

func TestEnglish_should_have_template_for_every_code(t *testing.T) {
	cat := English()

	for _, c := range Codes() {
		msg, _ := cat.Message(New(c, Location{}, nil))

		if msg == "" {
			t.Errorf("no English message for %s", c)
		}
	}
}

func TestEnglish_should_substitute_args(t *testing.T) {
	d := New(CodeRefUnknownRequest, Location{}, map[string]string{"ref": "id 01JABCDEF"})

	msg, _ := English().Message(d)

	if !strings.Contains(msg, "01JABCDEF") {
		t.Fatalf("message %q does not contain the id", msg)
	}
}

func TestEnglish_should_split_hint_after_marker(t *testing.T) {
	d := New(CodeWSMissing, Location{}, map[string]string{"id": "01J", "path": "/x"})

	msg, hint := English().Message(d)

	if hint != `run "flowi workspace locate"` {
		t.Fatalf("hint %q", hint)
	}
	if strings.Contains(msg, "hint") || strings.Contains(msg, "locate") {
		t.Fatalf("message %q still contains the hint", msg)
	}
}

func TestEnglish_should_render_M2_secret_hint_with_command(t *testing.T) {
	d := New(CodeSecretMissing, Location{}, map[string]string{"name": "password", "env": "staging"})

	msg, hint := English().Message(d)

	if msg != `secret "password" is not set for environment "staging"` {
		t.Fatalf("message %q", msg)
	}
	if hint != "set it with `flowi secret set staging password`" {
		t.Fatalf("hint %q", hint)
	}
}

func TestEnglish_Given_a_failed_move_Then_it_does_not_say_create_and_the_hints_have_a_window_form(t *testing.T) {
	// Before: a failed move read "cannot create request … it already exists", an import hint told window users to run
	// `flowi secret set`, and the missing-request hint did not mention the Trash.
	tests := map[string]struct {
		code Code
		args map[string]string
		want string
	}{
		"auth name":    {CodeWriteAuthName, map[string]string{"name": "Example api-key", "detail": "the name must use letters"}, `cannot name the authentication "Example api-key": the name must use letters`},
		"move":         {CodeWriteMovePath, map[string]string{"path": "a/b", "detail": "it already exists"}, `cannot move or rename to "a/b": it already exists`},
		"missing":      {CodeRefUnknownRequest, map[string]string{"ref": "x"}, "Trash"},
		"import hint":  {CodeImportSensitive, map[string]string{"where": "w", "placeholder": "p"}, "secret of the environment"},
		"renamed hint": {CodeImportRenamed, map[string]string{"path": "p", "name": "n"}, "another folder"},
	}
	for name, tt := range tests {
		t.Run(name, func(t *testing.T) {
			msg, hint := English().Message(New(tt.code, Location{}, tt.args))

			if !strings.Contains(msg+" "+hint, tt.want) {
				t.Fatalf("message %q hint %q lack %q", msg, hint, tt.want)
			}
		})
	}
}
