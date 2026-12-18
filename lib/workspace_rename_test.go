// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"path/filepath"
	"testing"

	"github.com/githugt/flowi/lib/workspace"
)

func TestRename_should_save_the_name_and_survive_reopening(t *testing.T) {
	tests := []struct {
		name  string
		given string
		want  string
	}{
		{name: "a plain name", given: "Payments", want: "Payments"},
		{name: "spaces around it are dropped", given: "  Team API  ", want: "Team API"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			e := newEnv(t)
			w := e.open(t)

			err := w.Rename(tt.given)

			if err != nil {
				t.Fatal(err)
			}
			if got := e.open(t).Model().Name; got != tt.want {
				t.Fatalf("name after reopening %q, want %q", got, tt.want)
			}
		})
	}
}

func TestRename_Given_an_empty_name_Then_refused_and_the_name_kept(t *testing.T) {
	e := newEnv(t)
	w := e.open(t)
	before := w.Model().Name

	err := w.Rename("   ")

	if !errors.Is(err, ErrWorkspaceName) {
		t.Fatalf("err %v, want ErrWorkspaceName", err)
	}
	if got := e.open(t).Model().Name; got != before {
		t.Fatalf("name %q, want %q kept", got, before)
	}
}

func TestFolder_should_be_where_workspace_yaml_lives(t *testing.T) {
	e := newEnv(t)

	got := e.open(t).Folder()

	if want := filepath.Dir(workspaceFile(e)); got != want {
		t.Fatalf("folder %q, want %q", got, want)
	}
}

func TestSetAvatar_should_save_the_character_and_survive_reopening_and_a_later_save(t *testing.T) {
	// Before: nothing stored a choice, so the window could only pick a character from the folder's name.
	e := newEnv(t)
	w := e.open(t)

	err := w.SetAvatar(" frog ")
	if err == nil {
		err = w.Rename("Payments") // another save of the model must not drop it
	}

	if err != nil {
		t.Fatal(err)
	}
	got := e.open(t).Model()
	if got.Avatar != "frog" || got.Name != "Payments" {
		t.Fatalf("avatar %q, name %q", got.Avatar, got.Name)
	}
}

func TestSetAvatar_Given_a_malformed_id_Then_refused_and_the_old_one_kept(t *testing.T) {
	e := newEnv(t)
	w := e.open(t)
	if err := w.SetAvatar("owl"); err != nil {
		t.Fatal(err)
	}

	err := w.SetAvatar("Not An Id")

	if !errors.Is(err, workspace.ErrBadAvatar) {
		t.Fatalf("err %v, want ErrBadAvatar", err)
	}
	if got := e.open(t).Model().Avatar; got != "owl" {
		t.Fatalf("avatar %q, want owl kept", got)
	}
}
