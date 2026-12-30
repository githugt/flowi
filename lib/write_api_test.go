// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
	"github.com/githugt/flowi/lib/store"
)

func requestOf(t *testing.T, w *Workspace, target RequestTarget) model.Request {
	t.Helper()
	_, r, err := w.requestFor(target)
	if err != nil {
		t.Fatal(err)
	}
	return r
}

func TestSaveRequest_should_write_canonical_and_reload(t *testing.T) {
	w := demoWorkspace(t)
	target := loginTarget(t, w)
	r := requestOf(t, w, target)
	r.Description = "Edited in the GUI."
	r.Versions[0].URL = "{{env.base_url}}/v1/signin"

	err := w.Requests().Save(target, r, SaveOptions{})

	data, _ := os.ReadFile(r.File)
	reloaded := requestOf(t, w, target)
	if err != nil || !strings.Contains(string(data), "/v1/signin") || reloaded.Versions[0].URL != r.Versions[0].URL || reloaded.Description != r.Description {
		t.Fatalf("err %v, file:\n%s", err, data)
	}
}

func TestSaveRequest_Given_comments_Then_FLW_WRITE_001_unless_DropComments(t *testing.T) {
	w := demoWorkspace(t)
	target := loginTarget(t, w)
	r := requestOf(t, w, target)
	original, _ := os.ReadFile(r.File)
	if err := os.WriteFile(r.File, append([]byte("# keep me\n"), original...), 0o644); err != nil {
		t.Fatal(err)
	}

	refused := w.Requests().Save(target, r, SaveOptions{})
	afterRefusal, _ := os.ReadFile(r.File)
	forced := w.Requests().Save(target, r, SaveOptions{DropComments: true})
	afterForce, _ := os.ReadFile(r.File)

	if codes := codesOfErr(refused); !slices.Equal(codes, []diag.Code{diag.CodeWriteDropsComments}) || !strings.HasPrefix(string(afterRefusal), "# keep me") {
		t.Fatalf("refused %v, file %q", refused, afterRefusal[:20])
	}
	if forced != nil || strings.Contains(string(afterForce), "# keep me") {
		t.Fatalf("forced %v, file:\n%s", forced, afterForce)
	}
}

func TestSaveRequest_Given_unknown_request_Then_FLW_REQ_001(t *testing.T) {
	w := demoWorkspace(t)
	target := loginTarget(t, w)
	r := requestOf(t, w, target)
	target.Request = "01JA0000000000000000000099"

	err := w.Requests().Save(target, r, SaveOptions{})

	if codes := codesOfErr(err); !slices.Equal(codes, []diag.Code{diag.CodeRequestNotFound}) {
		t.Fatalf("got %v", err)
	}
}

func TestSaveEnvironment_should_round_trip_secret_flag_and_never_write_values(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]
	env := c.Environments[slices.IndexFunc(c.Environments, func(e model.Environment) bool { return e.Name == "local" })]
	env.Vars = append(env.Vars, model.EnvVar{Name: "api_key", Value: "should-not-be-written", Secret: true}, model.EnvVar{Name: "region", Value: "eu"})

	err := w.Environments().Save(env, SaveOptions{})

	data, _ := os.ReadFile(env.File)
	got := w.Collections().List()[0].Environments
	i := slices.IndexFunc(got, func(e model.Environment) bool { return e.Name == "local" })
	if err != nil || strings.Contains(string(data), "should-not-be-written") || !strings.Contains(string(data), "region: eu") {
		t.Fatalf("err %v, file:\n%s", err, data)
	}
	if !slices.ContainsFunc(got[i].Vars, func(v model.EnvVar) bool { return v.Name == "api_key" && v.Secret }) {
		t.Fatalf("reloaded %+v", got[i].Vars)
	}
}

func TestNewRequest_should_create_and_be_findable(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]

	target, err := w.Requests().New(c.Manifest.ID, "users/create")

	found, findErr := w.Requests().Find("users/create", "")
	r := requestOf(t, w, found)
	if err != nil || findErr != nil || found != target || len(r.Versions) != 1 || r.Versions[0].Label != "1" || r.Versions[0].Method != "GET" {
		t.Fatalf("err %v %v, request %+v", err, findErr, r)
	}
	if _, statErr := os.Stat(filepath.Join(c.Root, "requests", "users", "create.req.yaml")); statErr != nil {
		t.Fatal(statErr)
	}
}

func TestNewRequest_Given_existing_or_bad_path_Then_FLW_WRITE_002(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]
	for _, path := range []string{"auth/login", "../escape", "", "a//b", ".hidden"} {
		t.Run(path, func(t *testing.T) {
			_, err := w.Requests().New(c.Manifest.ID, path)

			if codes := codesOfErr(err); !slices.Equal(codes, []diag.Code{diag.CodeWriteRequestPath}) {
				t.Fatalf("got %v", err)
			}
		})
	}
}

// Load problems of a file must follow its reloads: before, Validate kept
// the problems found at open time and never saw ones found on reload.
func TestReload_should_replace_the_files_load_problems(t *testing.T) {
	w := demoWorkspace(t)
	r := requestOf(t, w, loginTarget(t, w))
	original, _ := os.ReadFile(r.File)
	if err := os.WriteFile(r.File, []byte("id: [unclosed\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	hasYAMLError := func() bool {
		return slices.ContainsFunc(w.Maintenance().Validate(), func(d diag.Diagnostic) bool { return d.File == r.File && d.Code == diag.CodeYAMLSyntax })
	}

	change := Change{Root: w.Collections().List()[0].Root, File: r.File, Op: store.ChangeModified}

	_, breakErr := w.Reload(change)
	afterBreak := hasYAMLError()
	if err := os.WriteFile(r.File, original, 0o644); err != nil {
		t.Fatal(err)
	}
	_, fixErr := w.Reload(change)
	afterFix := hasYAMLError()

	if breakErr != nil || fixErr != nil || !afterBreak || afterFix {
		t.Fatalf("reload %v / %v, error after break %v, after fix %v", breakErr, fixErr, afterBreak, afterFix)
	}
}

func TestNewEnvironment_should_create_an_empty_environment_and_reject_bad_or_taken_names(t *testing.T) {
	w := demoWorkspace(t)

	file, err := w.Environments().New("qa-box")
	_, bad := w.Environments().New("../x")
	_, dup := w.Environments().New("qa-box")

	if err != nil || filepath.Base(file) != "qa-box.yaml" {
		t.Fatalf("file %q err %v", file, err)
	}
	reloaded := w.Collections().List()[0]
	if !slices.ContainsFunc(reloaded.Environments, func(e model.Environment) bool { return e.File == file && e.Name == "qa-box" && len(e.Vars) == 0 }) {
		t.Fatalf("environments %+v", reloaded.Environments)
	}
	for _, e := range []error{bad, dup} {
		if codes := codesOfErr(e); !slices.Equal(codes, []diag.Code{diag.CodeWriteRequestPath}) {
			t.Fatalf("got %v", e)
		}
	}
}

func TestNewFolder_should_create_a_folder_that_loads_even_when_empty_and_refuse_bad_or_taken_paths(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]

	err := w.Collections().NewFolder(c.Manifest.ID, "requests", "billing/invoices")
	again := w.Collections().NewFolder(c.Manifest.ID, "requests", "billing/invoices")
	bad := w.Collections().NewFolder(c.Manifest.ID, "requests", "../x")
	unknownTree := w.Collections().NewFolder(c.Manifest.ID, "secrets", "a")
	flows := w.Collections().NewFolder(c.Manifest.ID, "flows", "nightly")

	got := w.Collections().List()[0].Folders
	has := func(dir string) bool {
		return slices.ContainsFunc(got, func(f model.Folder) bool { return f.Dir == dir })
	}
	if err != nil || flows != nil || !has("requests/billing/invoices") || !has("flows/nightly") {
		t.Fatalf("err %v flows %v folders %+v", err, flows, got)
	}
	for _, e := range []error{again, bad, unknownTree} {
		if !slices.Equal(codesOfErr(e), []diag.Code{diag.CodeWriteRequestPath}) {
			t.Fatalf("got %v", e)
		}
	}
}

func TestMoveFolder_should_move_the_folder_with_its_requests_and_keep_their_ids(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]
	login := requestIDAt(t, w, "auth/login")

	err := w.Collections().MoveFolder(c.Manifest.ID, "requests", "auth", "identity/auth")
	again := w.Collections().MoveFolder(c.Manifest.ID, "requests", "auth", "x")
	intoItself := w.Collections().MoveFolder(c.Manifest.ID, "requests", "identity", "identity/inner")

	moved, found := w.Requests().Find("identity/auth/login", "")
	if err != nil || found != nil || moved.Request != login {
		t.Fatalf("err %v find %v moved %+v want id %s", err, found, moved, login)
	}
	for _, e := range []error{again, intoItself} {
		// Before: a failed move said "cannot create request", the code of a create.
		if !slices.Equal(codesOfErr(e), []diag.Code{diag.CodeWriteMovePath}) {
			t.Fatalf("got %v", e)
		}
	}
}

func TestDeleteFolder_should_remove_the_folder_and_everything_in_it(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]

	err := w.deleteFolder(c.Manifest.ID, "requests", "auth")

	_, found := w.Requests().Find("auth/login", "")
	bad := w.deleteFolder(c.Manifest.ID, "requests", "../x")
	if err != nil || found == nil || !slices.Equal(codesOfErr(bad), []diag.Code{diag.CodeWriteFolderPath}) {
		t.Fatalf("err %v find %v bad %v", err, found, bad)
	}
}

func TestNewFolder_Given_the_same_name_in_requests_and_flows_Then_both_exist_and_deleting_one_keeps_the_other(t *testing.T) {
	// Before: nothing said that "requests/billing" and "flows/billing" are separate folders.
	w := demoWorkspace(t)
	c := w.Collections().List()[0]
	has := func(dir string) bool {
		return slices.ContainsFunc(w.Collections().List()[0].Folders, func(f model.Folder) bool { return f.Dir == dir })
	}

	inRequests := w.Collections().NewFolder(c.Manifest.ID, "requests", "billing")
	inFlows := w.Collections().NewFolder(c.Manifest.ID, "flows", "billing")
	bothMade := has("requests/billing") && has("flows/billing")
	deleted := w.deleteFolder(c.Manifest.ID, "requests", "billing")

	if inRequests != nil || inFlows != nil || !bothMade {
		t.Fatalf("requests %v flows %v folders %+v", inRequests, inFlows, w.Collections().List()[0].Folders)
	}
	if deleted != nil || has("requests/billing") || !has("flows/billing") {
		t.Fatalf("delete %v folders %+v, want only flows/billing left", deleted, w.Collections().List()[0].Folders)
	}
}

func requestIDAt(t *testing.T, w *Workspace, ref string) model.ID {
	t.Helper()
	target, err := w.Requests().Find(ref, "")
	if err != nil {
		t.Fatal(err)
	}
	return target.Request
}

func TestSetFolderOrder_should_keep_the_order_in_the_folder_file_and_load_it_back(t *testing.T) {
	w := demoWorkspace(t)
	id := w.Collections().List()[0].Manifest.ID

	err := w.Collections().SetFolderOrder(id, "requests", "auth", []string{"verify", "login"}, SaveOptions{})
	errTop := w.Collections().SetFolderOrder(id, "requests", "", []string{"onboarding", "auth"}, SaveOptions{})

	if err != nil || errTop != nil {
		t.Fatalf("errors %v %v", err, errTop)
	}
	var auth, top *model.Folder
	for _, f := range w.Collections().List()[0].Folders {
		switch f.Dir {
		case "requests/auth":
			auth = &f
		case "requests":
			top = &f
		}
	}
	if auth == nil || len(auth.Order) != 2 || auth.Order[0] != "verify" || top == nil || top.Order[0] != "onboarding" {
		t.Fatalf("folders %+v", w.Collections().List()[0].Folders)
	}
	text, _ := os.ReadFile(filepath.Join(w.Collections().List()[0].Root, "requests", "auth", "_folder.yaml"))
	if !strings.Contains(string(text), "- verify") {
		t.Fatalf("the folder file:\n%s", text)
	}
}

func TestSetFolderOrder_Given_a_bad_tree_or_name_Then_refuses_and_writes_nothing(t *testing.T) {
	w := demoWorkspace(t)
	id := w.Collections().List()[0].Manifest.ID

	errTree := w.Collections().SetFolderOrder(id, "environments", "", []string{"a"}, SaveOptions{})
	errName := w.Collections().SetFolderOrder(id, "requests", "auth", []string{"../x"}, SaveOptions{})
	errDir := w.Collections().SetFolderOrder(id, "requests", "../escape", []string{"a"}, SaveOptions{})

	if errTree == nil || errName == nil || errDir == nil {
		t.Fatalf("errors %v %v %v", errTree, errName, errDir)
	}
}

func TestNewEnvironment_should_colour_a_prod_environment_red_and_leave_others_plain(t *testing.T) {
	w := demoWorkspace(t)

	_, errProd := w.Environments().New("Production")
	_, errQA := w.Environments().New("qa-box")

	if errProd != nil || errQA != nil {
		t.Fatal(errProd, errQA)
	}
	colours := map[string]string{}
	for _, e := range w.Collections().List()[0].Environments {
		colours[e.Name] = e.Colour
	}
	if colours["Production"] != "red" || colours["qa-box"] != "" {
		t.Fatalf("colours %v", colours)
	}
}

// Before: a new request named "Test postgres" was refused with FLW-WRITE-002, because the name was used as the
// file name as typed.
func TestNewRequest_Given_a_name_with_spaces_When_created_Then_the_file_is_a_plain_name_and_the_request_keeps_the_name(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]

	target, err := w.Requests().NewDataset(c.Manifest.ID, "db/Test postgres (v2)", model.DriverPostgres)

	if err != nil {
		t.Fatal(err)
	}
	_, r, _ := w.requestFor(target)
	if r.Name != "Test postgres (v2)" || r.Path != "db/Test-postgres-v2" {
		t.Fatalf("name %q path %q", r.Name, r.Path)
	}
	if _, err := w.Requests().New(c.Manifest.ID, "bad folder/x"); err == nil {
		t.Fatal("a folder with a space was accepted")
	}
	if _, err := w.Requests().New(c.Manifest.ID, "db/???"); err == nil {
		t.Fatal("a name with nothing to make a file name from was accepted")
	}
}

// Before: only ASCII letters were file-name letters, so "Café menu" became "Caf-menu" and a name in Japanese had no
// file name at all.
func TestPathForName_Given_letters_of_any_script_Then_they_stay_in_the_file_name(t *testing.T) {
	tests := []struct{ in, path, name string }{
		{"db/Café menu", "db/Café-menu", "Café menu"},
		{"e\u0301cole", "\u00e9cole", "\u00e9cole"}, // typed with a combining accent: one normalised spelling
		{"日本語 テスト", "日本語-テスト", "日本語 テスト"},
		{"notes.", "notes", "notes."}, // a name may not end in a dot
	}
	for _, tt := range tests {
		path, name := pathForName(tt.in)
		if path != tt.path || name != tt.name {
			t.Errorf("pathForName(%q) = %q, %q; want %q, %q", tt.in, path, name, tt.path, tt.name)
		}
	}
}

// Before: a flow called "Sign up journey" was refused (FLW-WRITE-002) though a request of that name was accepted.
func TestNewFlow_Given_a_name_with_spaces_Then_the_file_is_dashed_and_the_name_kept(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]

	target, err := w.Flows().New(c.Manifest.ID, "Sign up journey")

	if err != nil {
		t.Fatal(err)
	}
	_, f, _ := w.flowFor(target)
	if f.Name != "Sign up journey" || f.Path != "Sign-up-journey" {
		t.Fatalf("name %q path %q", f.Name, f.Path)
	}
}

func TestNewFolder_Given_a_name_with_spaces_Then_the_folder_takes_the_file_safe_form(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]

	err := w.Collections().NewFolder(c.Manifest.ID, "requests", "Test data/Edge cases")

	if err != nil {
		t.Fatal(err)
	}
	if _, statErr := os.Stat(filepath.Join(c.Root, "requests", "Test-data", "Edge-cases", "_folder.yaml")); statErr != nil {
		t.Fatal(statErr)
	}
}

func TestSaveRequest_Given_the_file_changed_on_disk_since_it_was_opened_Then_FLW_WRITE_005_and_the_change_is_kept(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	target := loginTarget(t, w)
	r := requestOf(t, w, target)
	opened, _ := os.ReadFile(r.File)
	outside := string(opened) + "\n"
	if err := os.WriteFile(r.File, []byte(outside), 0o644); err != nil {
		t.Fatal(err)
	}
	r.Description = "Mine."

	// Act
	stale := w.Requests().Save(target, r, SaveOptions{Expect: FileSum(opened)})
	afterRefusal, _ := os.ReadFile(r.File)
	overwrite := w.Requests().Save(target, r, SaveOptions{})
	afterOverwrite, _ := os.ReadFile(r.File)

	// Assert
	if codes := codesOfErr(stale); !slices.Equal(codes, []diag.Code{diag.CodeWriteChangedOnDisk}) || string(afterRefusal) != outside {
		t.Fatalf("stale save: %v, file kept %v", stale, string(afterRefusal) == outside)
	}
	if overwrite != nil || !strings.Contains(string(afterOverwrite), "Mine.") {
		t.Fatalf("a save without Expect is an overwrite on purpose: %v\n%s", overwrite, afterOverwrite)
	}
}

func TestMoveRequest_and_DeleteRequest_Given_a_flow_uses_it_Then_the_flow_is_left_alone_and_validation_names_the_gap(t *testing.T) {
	// Arrange
	w := demoWorkspace(t)
	target := loginTarget(t, w)
	if diags := w.Maintenance().Validate(); diags.HasErrors() {
		t.Fatalf("the example starts invalid: %v", codesOf(diags))
	}

	// Act
	moved, moveErr := w.Requests().Move(target, target.Collection, "auth/sign-in")
	afterMove := w.Maintenance().Validate()
	deleteErr := w.Requests().Delete(moved)
	afterDelete := w.Maintenance().Validate()

	// Assert
	if moveErr != nil || deleteErr != nil {
		t.Fatalf("move %v, delete %v", moveErr, deleteErr)
	}
	for name, diags := range map[string]diag.List{"move": afterMove, "delete": afterDelete} {
		if !slices.ContainsFunc(diags, func(d diag.Diagnostic) bool {
			return d.Code == diag.CodeRefStalePath || d.Code == diag.CodeRefUnknownRequest
		}) {
			t.Errorf("after the %s no reference to the request is reported: %v", name, codesOf(diags))
		}
	}
}

func TestNewFileRequest_Given_a_format_Then_the_request_is_a_file_query_and_a_database_is_refused(t *testing.T) {
	w := demoWorkspace(t)
	c := w.Collections().List()[0]

	target, err := w.Requests().NewFile(c.Manifest.ID, "reports/sales", model.FormatXLSX)

	if err != nil {
		t.Fatal(err)
	}
	_, r, _ := w.requestFor(target)
	v := r.Versions[0]
	if v.Family() != model.FamilyFile || v.File.Format != "xlsx" || v.File.Path != "data.xlsx" || v.Dataset != nil {
		t.Fatalf("version %+v", v)
	}
	if _, err := w.Requests().NewFile(c.Manifest.ID, "reports/x", model.DriverPostgres); err == nil {
		t.Fatal("a database was accepted as a file format")
	}
	if _, err := w.Requests().NewDataset(c.Manifest.ID, "reports/y", model.FormatCSV); err == nil {
		t.Fatal("a file format was accepted as a database driver")
	}
}
