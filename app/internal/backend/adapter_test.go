// SPDX-License-Identifier: AGPL-3.0-or-later

package backend_test

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/settings"

	"github.com/githugt/flowi/app/internal/backend"
	"github.com/githugt/flowi/app/internal/uithread"
)

// The adapter passes the window's calls to the library over real files. The window's tests run against a fake
// backend, so nothing else notices an argument passed in the wrong place. Before: most of these were never called.

func openAdapter(t *testing.T) (*backend.Workspace, model.ID) {
	t.Helper()
	dir := t.TempDir()
	environ := []string{"FLOWI_CONFIG_DIR=" + filepath.Join(dir, "config"), "FLOWI_VAULT_KEY=test-only"}
	paths, err := settings.DiscoverPaths(environ)
	if err != nil {
		t.Fatal(err)
	}
	ws, _, err := flowi.OpenWorkspace(t.Context(), flowi.WorkspaceOptions{Paths: paths, Environ: environ, Home: dir})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { _ = ws.Close() })
	b := backend.New(ws, uithread.NewGuard(false))
	m, err := b.InitCollection(filepath.Join(dir, "shop"), "Shop")
	if err != nil {
		t.Fatal(err)
	}
	return b, m.ID
}

func must(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}

func collection(t *testing.T, b *backend.Workspace, id model.ID) model.Collection {
	t.Helper()
	for _, c := range b.Collections() {
		if c.Manifest.ID == id {
			return c
		}
	}
	t.Fatalf("collection %s is not mounted", id)
	return model.Collection{}
}

func TestWorkspaceAdapter_Given_environments_When_they_are_made_grouped_coloured_and_deleted_Then_the_files_follow(t *testing.T) {
	b, col := openAdapter(t)

	file, err := b.NewEnvironment("staging")
	must(t, err)
	must(t, b.AddEnvironmentGroup("cloud"))
	must(t, b.SetEnvironmentGroups([]string{file}, []string{"cloud"}, false))
	must(t, b.SetEnvironmentColour([]string{file}, "aqua", false))
	must(t, b.RenameEnvironmentGroup("cloud", "shared", false))

	envs := b.Environments()
	at := slices.IndexFunc(envs, func(e model.Environment) bool { return e.Name == "staging" })
	if at < 0 || !slices.Contains(envs[at].Groups, "shared") || envs[at].Colour != "aqua" {
		t.Fatalf("environments %+v", envs)
	}
	if !slices.Contains(b.EnvironmentGroups(), "shared") {
		t.Errorf("groups %v", b.EnvironmentGroups())
	}
	if _, err := b.EnvironmentImpact(file); err != nil {
		t.Errorf("impact: %v", err)
	}
	if _, _, err := b.CollectionEnvironments(col); err != nil {
		t.Errorf("collection environments: %v", err)
	}
	must(t, b.DeleteEnvironmentGroup("shared", false))
	must(t, b.DeleteEnvironment(file))
	if slices.ContainsFunc(b.Environments(), func(e model.Environment) bool { return e.Name == "staging" }) {
		t.Error("the environment is still listed")
	}
}

func TestWorkspaceAdapter_Given_a_named_auth_When_it_is_saved_renamed_and_deleted_Then_the_collection_follows(t *testing.T) {
	b, col := openAdapter(t)

	target, err := b.NewNamedAuth(col, "partner", "the partner API", model.Auth{Type: "bearer", Params: []model.KeyValue{{Key: "token", Value: "{{secret.partner}}"}}})
	must(t, err)
	must(t, b.RenameNamedAuth(target, "partner-v2"))
	a, ok := collection(t, b, col).NamedAuth("partner-v2")
	if !ok {
		t.Fatalf("auths %+v", collection(t, b, col).Auths)
	}
	a.Description = "changed"
	must(t, b.SaveNamedAuth(target, a))

	if got, _ := collection(t, b, col).NamedAuth("partner-v2"); got.Description != "changed" || got.Auth.Type != "bearer" {
		t.Errorf("auth %+v", got)
	}
	_ = b.AuthTokens()
	must(t, b.DeleteNamedAuth(target))
	if _, ok := collection(t, b, col).NamedAuth("partner-v2"); ok {
		t.Error("the auth is still there")
	}
}

func TestWorkspaceAdapter_Given_a_folder_When_it_is_moved_trashed_and_restored_Then_it_comes_back_where_it_was(t *testing.T) {
	b, col := openAdapter(t)

	must(t, b.NewFolder(col, "requests", "orders"))
	must(t, b.MoveFolder(col, "requests", "orders", "sales"))
	root := b.MountedPaths()[col]
	if _, err := os.Stat(filepath.Join(root, "requests", "sales")); err != nil {
		t.Fatalf("the moved folder: %v", err)
	}
	item, err := b.DeleteFolderToTrash(col, "requests", "sales")
	must(t, err)
	listed, err := b.ListTrash()
	must(t, err)
	if len(listed) != 1 {
		t.Fatalf("trash %+v", listed)
	}
	_, err = b.RestoreFromTrash(item.ID)
	must(t, err)
	if _, err := os.Stat(filepath.Join(root, "requests", "sales")); err != nil {
		t.Errorf("restored folder: %v", err)
	}

	item, err = b.DeleteFolderToTrash(col, "requests", "sales")
	must(t, err)
	must(t, b.DeleteFromTrash(item.ID))
	_, err = b.PurgeTrashOlderThan(0)
	must(t, err)
	must(t, b.EmptyTrash())
	if left, _ := b.ListTrash(); len(left) != 0 {
		t.Errorf("trash after emptying %+v", left)
	}
}

func TestWorkspaceAdapter_Given_a_secret_When_it_is_declared_read_and_unset_Then_the_vault_follows(t *testing.T) {
	b, col := openAdapter(t)
	_, err := b.NewEnvironment("staging")
	must(t, err)

	must(t, b.DeclareSecret("staging", "api_key", "made-up-value"))
	got, err := b.RevealSecret("staging", "api_key")
	must(t, err)
	must(t, b.SetSecret("staging", "api_key", "another-made-up-value"))
	changed, err := b.RevealSecret("staging", "api_key")
	must(t, err)
	infos, err := b.Secrets()
	must(t, err)

	if got != "made-up-value" || changed != "another-made-up-value" {
		t.Errorf("read %q then %q", got, changed)
	}
	if len(infos) != 1 || infos[0].Environment != "staging" || infos[0].Name != "api_key" || !infos[0].Set {
		t.Errorf("secrets %+v", infos)
	}
	_ = b.SecretUses()
	_ = b.VaultState()
	_, err = b.VariableReads(col)
	must(t, err)
	must(t, b.UnsetSecret("staging", "api_key"))
	if infos, _ := b.Secrets(); len(infos) != 1 || infos[0].Set {
		t.Errorf("after unset %+v", infos)
	}
	must(t, b.DiscardSecret("staging", "api_key"))
}

func TestWorkspaceAdapter_Given_a_hook_blueprint_When_its_source_is_edited_and_it_is_deleted_Then_the_collection_follows(t *testing.T) {
	b, col := openAdapter(t)

	target, err := b.CreateHookBlueprint(col, "log-call", "Log the call", "post", []model.Node{{ID: "note", Type: "log", Params: []model.Field{{Key: "value", Value: "sent"}}}})
	must(t, err)
	text, err := b.BlueprintSource(target)
	must(t, err)
	problems, err := b.SaveBlueprintSource(target, strings.Replace(text, "Log the call", "Note the call", 1))
	must(t, err)

	got := collection(t, b, col).Blueprints
	if len(got) != 1 || got[0].Name != "Note the call" || problems.HasErrors() {
		t.Errorf("blueprints %+v, problems %v", got, problems)
	}
	must(t, b.DeleteBlueprint(target))
	if left := collection(t, b, col).Blueprints; len(left) != 0 {
		t.Errorf("left %+v", left)
	}
}

func TestWorkspaceAdapter_Given_a_collection_When_its_details_change_and_it_is_unmounted_and_mounted_again_Then_they_hold(t *testing.T) {
	b, col := openAdapter(t)
	root := b.MountedPaths()[col]

	must(t, b.SetCollectionDetails(col, "Shop front", "what we sell", flowi.SaveOptions{}))
	must(t, b.Unmount(col))
	if len(b.Collections()) != 0 {
		t.Fatalf("still mounted: %+v", b.Collections())
	}
	m, err := b.Mount(root)
	must(t, err)

	if m.ID != col || m.Name != "Shop front" || m.Description != "what we sell" {
		t.Errorf("manifest %+v", m)
	}
	moved := filepath.Join(t.TempDir(), "moved")
	must(t, os.Rename(root, moved))
	must(t, b.Relocate(col, moved))
	if got := b.MountedPaths()[col]; got != moved {
		t.Errorf("relocated to %q, want %q", got, moved)
	}
	if b.WorkspaceName() == "" || b.Validate().HasErrors() {
		t.Errorf("name %q, problems %v", b.WorkspaceName(), b.Validate())
	}
}

func TestWorkspaceAdapter_Given_a_request_When_it_is_edited_copied_moved_and_trashed_Then_the_files_follow(t *testing.T) {
	b, col := openAdapter(t)

	target, err := b.NewRequest(col, "orders/get")
	must(t, err)
	r := collection(t, b, col).Requests[0]
	r.Versions[0].URL = "https://api.test/orders"
	must(t, b.SaveRequest(target, r, false))
	draft := r.Versions[0]
	draft.URL = "https://api.test/unsaved"
	must(t, b.StoreEdit(target, draft.Label, "", draft))
	must(t, b.DiscardEdit(target))
	copied, err := b.DuplicateRequest(target, "orders/get-copy")
	must(t, err)
	moved, err := b.MoveRequest(copied, col, "orders/list")
	must(t, err)
	must(t, b.SetRequestLabels(moved, []string{"smoke"}, "", false))
	item, err := b.DeleteRequestToTrash(moved)
	must(t, err)

	got := collection(t, b, col).Requests
	if len(got) != 1 || got[0].Path != "orders/get" || got[0].Versions[0].URL != "https://api.test/orders" {
		t.Errorf("requests %+v", got)
	}
	if _, err := b.RestoreFromTrash(item.ID); err != nil {
		t.Fatal(err)
	}
	restored := collection(t, b, col).Requests
	at := slices.IndexFunc(restored, func(r model.Request) bool { return r.Path == "orders/list" })
	if at < 0 || !slices.Contains(restored[at].Tags, "smoke") {
		t.Errorf("restored %+v", restored)
	}
	if _, ok := b.LastResponse(target, "1"); ok {
		t.Error("a request never sent has a response")
	}
	_, err = b.RequestActivity(target)
	must(t, err)
	must(t, b.DeleteRequest(target))
	if len(collection(t, b, col).Requests) != 1 {
		t.Errorf("after delete %+v", collection(t, b, col).Requests)
	}
}

func TestWorkspaceAdapter_Given_each_kind_of_request_When_made_Then_its_first_version_is_of_that_kind(t *testing.T) {
	b, col := openAdapter(t)

	_, err := b.NewAsyncRequest(col, "events/publish", "kafka")
	must(t, err)
	_, err = b.NewGraphQLRequest(col, "graph/query")
	must(t, err)
	_, err = b.NewGRPCRequest(col, "rpc/call")
	must(t, err)
	_, err = b.NewFileRequest(col, "data/file", "csv")
	must(t, err)
	_, err = b.NewDatasetRequest(col, "data/query", "sqlite")
	must(t, err)

	is := map[string]func(model.RequestVersion) bool{
		"events/publish": func(v model.RequestVersion) bool { return v.Async != nil && v.Async.Protocol == "kafka" },
		"graph/query":    func(v model.RequestVersion) bool { return v.Body.GraphQL != nil },
		"rpc/call":       func(v model.RequestVersion) bool { return v.GRPC != nil },
		"data/file":      func(v model.RequestVersion) bool { return v.File != nil },
		"data/query":     func(v model.RequestVersion) bool { return v.Dataset != nil && v.Dataset.Driver == "sqlite" },
	}
	requests := collection(t, b, col).Requests
	if len(requests) != len(is) {
		t.Fatalf("requests %+v", requests)
	}
	for _, r := range requests {
		if check, ok := is[r.Path]; !ok || !check(r.Versions[0]) {
			t.Errorf("%s: %+v", r.Path, r.Versions[0])
		}
	}
}

func TestWorkspaceAdapter_Given_a_flow_When_it_is_read_checked_saved_copied_and_trashed_Then_the_files_follow(t *testing.T) {
	b, col := openAdapter(t)

	target, err := b.NewFlow(col, "checkout")
	must(t, err)
	f := collection(t, b, col).Flows[0]
	f.Nodes = []model.Node{{ID: "say", Type: "log", Params: []model.Field{{Key: "value", Value: "hi"}}}}
	sum, err := b.FlowSum(target)
	must(t, err)
	must(t, b.SaveFlow(target, f, false, sum))
	text, err := b.FlowSource(target, f)
	must(t, err)
	parsed, problems, err := b.ParseFlowSource(target, text.Flow)
	must(t, err)
	if len(parsed.Nodes) != 1 || problems.HasErrors() || b.CheckFlowDraft(target, f).HasErrors() {
		t.Errorf("parsed %+v, problems %v", parsed.Nodes, problems)
	}
	mermaid, err := b.ExportMermaid(target)
	must(t, err)
	doc, _, err := b.ExportArazzo(target)
	must(t, err)
	if !strings.Contains(mermaid, "say") || !strings.Contains(string(doc), "arazzo") {
		t.Errorf("mermaid %q, arazzo %d bytes", mermaid, len(doc))
	}
	layout, _, err := b.FlowLayout(target)
	must(t, err)
	must(t, b.SaveFlowLayout(target, layout))
	_, err = b.PreflightFlow(target, "", nil)
	must(t, err)
	_, err = b.FlowWrites(target, nil)
	must(t, err)

	copied, err := b.DuplicateFlow(target, "checkout-copy")
	must(t, err)
	moved, err := b.MoveFlow(copied, "pay/checkout")
	must(t, err)
	_, err = b.DeleteFlowToTrash(moved)
	must(t, err)
	_, err = b.NewUntitledFlow(col)
	must(t, err)
	must(t, b.DeleteFlow(target))

	if left := collection(t, b, col).Flows; len(left) != 1 {
		t.Errorf("flows %+v", left)
	}
}

func TestWorkspaceAdapter_Given_settings_statuses_and_schedules_When_set_Then_they_are_read_back(t *testing.T) {
	b, col := openAdapter(t)
	_, err := b.NewFlow(col, "nightly")
	must(t, err)

	must(t, b.SetUserSetting("defaults.environment", "staging"))
	set, _ := b.Settings(col).Get("defaults.environment")
	must(t, b.ResetUserSetting("defaults.environment"))
	reset, _ := b.Settings(col).Get("defaults.environment")
	if set.Value != "staging" || reset.Value == "staging" {
		t.Errorf("setting %v then %v", set.Value, reset.Value)
	}

	must(t, b.SaveStatuses(col, []model.Status{{Name: "in-review", Color: "blue"}}, false))
	if got := collection(t, b, col).Manifest.Statuses; len(got) != 1 || got[0].Name != "in-review" {
		t.Errorf("statuses %+v", got)
	}

	must(t, b.AddSchedule(model.Schedule{Name: "daily", Flow: "nightly", Cron: "0 6 * * *", Collection: "Shop"}))
	s := b.Schedules()
	if len(s) != 1 || s[0].Name != "daily" {
		t.Fatalf("schedules %+v", s)
	}
	s[0].Cron = "0 7 * * *"
	must(t, b.SaveSchedule("daily", s[0]))
	if got := b.Schedules(); len(got) != 1 || got[0].Cron != "0 7 * * *" {
		t.Errorf("saved %+v", got)
	}
	must(t, b.RemoveSchedule("daily"))
	if len(b.Schedules()) != 0 {
		t.Errorf("left %+v", b.Schedules())
	}

	token, err := b.NewTriggerToken("ci")
	must(t, err)
	must(t, b.SetTriggerTokenDisabled("ci", true))
	list, err := b.TriggerTokens()
	must(t, err)
	if token == "" || len(list) != 1 || list[0].Name != "ci" || !list[0].Disabled {
		t.Errorf("token made %v, kept %+v", token != "", list)
	}
	calls, err := b.TriggerCalls()
	must(t, err)
	must(t, b.RemoveTriggerToken("ci"))
	if left, err := b.TriggerTokens(); err != nil || len(left) != 0 || len(calls) != 0 {
		t.Errorf("left %+v (%v), calls %+v", left, err, calls)
	}
}
