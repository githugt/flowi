// SPDX-License-Identifier: AGPL-3.0-or-later

package app

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/settings"
	"github.com/githugt/flowi/lib/workspace"
)

func newWorkspacesEnv(t *testing.T) *sendEnv {
	t.Helper()
	dir := t.TempDir()
	return &sendEnv{t: t, dir: dir, environ: []string{"FLOWI_CONFIG_DIR=" + filepath.Join(dir, "config"), "FLOWI_VAULT_KEY=test-only"}}
}

func TestWorkspaces_Given_a_new_workspace_When_chosen_Then_it_is_the_one_a_command_opens(t *testing.T) {
	// Before: every command opened `default-workspace`, and no other could be made.
	e := newWorkspacesEnv(t)
	ctx := context.Background()

	code, out, errOut := e.run(ctx, "workspaces", "new", "Client work", "--use")
	if code != 0 {
		t.Fatalf("new: %d %s", code, errOut)
	}
	code, _, errOut = e.run(ctx, "workspace", "ls")
	if code != 0 {
		t.Fatalf("workspace ls: %d %s", code, errOut)
	}

	if !strings.Contains(out, "Created Client work (folder client-work)") {
		t.Fatalf("new said %q", out)
	}
	// The command opened the chosen workspace, so its folder exists and the default one was never made.
	paths := settings.Paths{ConfigDir: filepath.Join(e.dir, "config")}
	if _, err := os.Stat(workspace.Dir(paths, "client-work")); err != nil {
		t.Fatalf("the chosen workspace was not opened: %v", err)
	}
	if _, err := os.Stat(workspace.Dir(paths, workspace.DefaultName)); err == nil {
		t.Fatal("the default workspace was opened as well")
	}
}

func TestWorkspaces_Given_the_workspace_flag_Then_that_one_opens_for_the_run_and_a_typo_is_a_usage_error(t *testing.T) {
	e := newWorkspacesEnv(t)
	ctx := context.Background()
	e.run(ctx, "workspaces", "new", "Side")

	code, _, errOut := e.run(ctx, "--workspace", "Side", "workspace", "ls")
	typo, _, typoErr := e.run(ctx, "--workspace", "sdie", "workspace", "ls")

	if code != 0 {
		t.Fatalf("flag: %d %s", code, errOut)
	}
	if typo != 2 || !strings.Contains(typoErr, "no such workspace") {
		t.Fatalf("typo: %d %q", typo, typoErr)
	}
}

func TestWorkspaces_Given_rm_Then_the_files_stay_unless_permanent_and_the_one_in_use_is_refused(t *testing.T) {
	e := newWorkspacesEnv(t)
	ctx := context.Background()
	t.Setenv("XDG_DATA_HOME", t.TempDir()) // the trash, if a permanent removal goes to one
	e.run(ctx, "workspaces", "new", "Keep")
	e.run(ctx, "workspaces", "new", "Drop")
	paths := settings.Paths{ConfigDir: filepath.Join(e.dir, "config")}

	inUse, _, inUseErr := e.run(ctx, "workspaces", "rm", "default-workspace")
	code, out, errOut := e.run(ctx, "workspaces", "rm", "Keep")
	_, ls, _ := e.run(ctx, "workspaces", "ls")
	_, all, _ := e.run(ctx, "workspaces", "ls", "--all")
	pcode, pout, perr := e.run(ctx, "workspaces", "rm", "Drop", "--permanent")

	if inUse != 2 || !strings.Contains(inUseErr, "in use") {
		t.Fatalf("in use: %d %q", inUse, inUseErr)
	}
	if code != 0 || !strings.Contains(out, "files are still in") {
		t.Fatalf("rm: %d %q %q", code, out, errOut)
	}
	if _, err := os.Stat(workspace.Dir(paths, "keep")); err != nil {
		t.Fatalf("rm without --permanent removed the folder: %v", err)
	}
	if strings.Contains(ls, "Keep") || !strings.Contains(all, "put away") {
		t.Fatalf("ls:\n%s\nls --all:\n%s", ls, all)
	}
	if pcode != 0 || !strings.Contains(pout, "in the trash") {
		t.Fatalf("rm --permanent: %d %q %q", pcode, pout, perr)
	}
	if _, err := os.Stat(workspace.Dir(paths, "drop")); !os.IsNotExist(err) {
		t.Fatalf("the folder is still there: %v", err)
	}
}
