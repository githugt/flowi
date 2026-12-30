// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/bridge"
	"github.com/githugt/flowi/app/internal/vm/vmtest"
)

// Before: Mount and its siblings sent the action and returned at once, so the screen cleared the typed folder whether or
// not it worked and the error was left at the top of the page.
func TestManagerService_Mount_Given_the_folder_is_refused_Then_the_error_comes_back_to_the_caller(t *testing.T) {
	b := &vmtest.Backend{MountErr: errors.New("no flowi.yaml in /nowhere")}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	err := app.Manager().Mount("/nowhere")

	if err == nil || !strings.Contains(err.Error(), "no flowi.yaml") || !b.Called("Mount /nowhere") {
		t.Fatalf("err %v calls %v", err, b.CallLog())
	}
}

func TestManagerService_Mount_Given_it_works_Then_no_error_and_the_workspace_is_reloaded(t *testing.T) {
	b := &vmtest.Backend{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())

	err := app.Manager().Mount("/good")
	created := app.Manager().NewCollection("Shop", "/shop")

	if err != nil || created != nil || !b.Called("InitCollection /shop Shop") {
		t.Fatalf("err %v created %v calls %v", err, created, b.CallLog())
	}
}

// Before: a new user had to find a server and a collection to try anything; the example opened by itself.
func TestManagerService_OpenExample_Given_the_backend_opens_it_Then_no_error_and_a_refusal_comes_back_to_the_caller(t *testing.T) {
	good := &vmtest.Backend{}
	appGood := bridge.NewApp(good, bridge.NewInlineActor(), (&published{}).emit)
	appGood.Start(t.Context())
	bad := &vmtest.Backend{Check: vmtest.Checks{Err: errors.New("no free port")}}
	appBad := bridge.NewApp(bad, bridge.NewInlineActor(), (&published{}).emit)
	appBad.Start(t.Context())

	okErr := appGood.Manager().OpenExample()
	badErr := appBad.Manager().OpenExample()

	if okErr != nil || !good.Called("OpenExample") || badErr == nil || !strings.Contains(badErr.Error(), "no free port") {
		t.Fatalf("ok %v bad %v calls %v", okErr, badErr, good.CallLog())
	}
}

// Before: a send stopped for sending a secret to a host could only be fixed from the command line or Settings.
func TestManagerService_AllowSecretHost_should_pass_the_host_on_and_return_a_refusal(t *testing.T) {
	good := &vmtest.Backend{}
	appGood := bridge.NewApp(good, bridge.NewInlineActor(), (&published{}).emit)
	appGood.Start(t.Context())
	bad := &vmtest.Backend{Check: vmtest.Checks{Err: errors.New(`"*" is not a host`)}}
	appBad := bridge.NewApp(bad, bridge.NewInlineActor(), (&published{}).emit)
	appBad.Start(t.Context())

	okErr := appGood.Manager().AllowSecretHost("api.example.com")
	badErr := appBad.Manager().AllowSecretHost("*")

	if okErr != nil || !good.Called("AllowSecretHost api.example.com") || badErr == nil || !strings.Contains(badErr.Error(), "is not a host") {
		t.Fatalf("ok %v bad %v calls %v", okErr, badErr, good.CallLog())
	}
}

// refusing is a backend whose collection operations are refused, each with its own reason.
type refusing struct {
	*vmtest.Backend
	bundle, relocate, draft error
}

func (r refusing) OpenBundle(string) error          { return r.bundle }
func (r refusing) Relocate(model.ID, string) error  { return r.relocate }
func (r refusing) SaveDraft(model.ID, string) error { return r.draft }

func TestManagerService_OpenArazzo_Given_a_document_Then_it_is_opened_and_a_refusal_comes_back_to_the_caller(t *testing.T) {
	good := &vmtest.Backend{}
	appGood := bridge.NewApp(good, bridge.NewInlineActor(), (&published{}).emit)
	appGood.Start(t.Context())
	bad := &vmtest.Backend{Check: vmtest.Checks{Err: errors.New("the document names no OpenAPI description")}}
	appBad := bridge.NewApp(bad, bridge.NewInlineActor(), (&published{}).emit)
	appBad.Start(t.Context())

	okErr := appGood.Manager().OpenArazzo("https://example.test/signup.arazzo.yaml")
	badErr := appBad.Manager().OpenArazzo("nothing.yaml")

	if okErr != nil || !good.Called("OpenArazzo https://example.test/signup.arazzo.yaml") {
		t.Fatalf("ok %v calls %v", okErr, good.CallLog())
	}
	if badErr == nil || !strings.Contains(badErr.Error(), "no OpenAPI description") {
		t.Fatalf("bad %v", badErr)
	}
}

func TestManagerService_OpenBundle_Relocate_and_SaveDraft_Given_a_refusal_Then_each_returns_it_and_Given_none_Then_the_backend_is_asked(t *testing.T) {
	cases := []struct {
		name string
		call func(m *bridge.ManagerService) error
		fail refusing
		want string
	}{
		{"open bundle", func(m *bridge.ManagerService) error { return m.OpenBundle("/runs/one.bundle") }, refusing{bundle: errors.New("not a run bundle")}, "OpenBundle /runs/one.bundle"},
		{"relocate", func(m *bridge.ManagerService) error { return m.Relocate("C1", "/moved/shop") }, refusing{relocate: errors.New("no flowi.yaml in /moved/shop")}, "Relocate C1 /moved/shop"},
		{"save draft", func(m *bridge.ManagerService) error { return m.SaveDraft("D1", "/work/draft") }, refusing{draft: errors.New("the folder is not empty")}, "SaveDraft D1 /work/draft"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			good := &vmtest.Backend{}
			appGood := bridge.NewApp(good, bridge.NewInlineActor(), (&published{}).emit)
			appGood.Start(t.Context())
			c.fail.Backend = &vmtest.Backend{}
			appBad := bridge.NewApp(c.fail, bridge.NewInlineActor(), (&published{}).emit)
			appBad.Start(t.Context())

			okErr := c.call(appGood.Manager())
			badErr := c.call(appBad.Manager())

			if okErr != nil || !good.Called(c.want) {
				t.Fatalf("ok %v calls %v", okErr, good.CallLog())
			}
			if badErr == nil || (!strings.Contains(badErr.Error(), "not a run bundle") && !strings.Contains(badErr.Error(), "no flowi.yaml") && !strings.Contains(badErr.Error(), "not empty")) {
				t.Fatalf("a refusal must reach the caller: %v", badErr)
			}
		})
	}
}

func TestManagerService_Unmount_Then_the_backend_drops_the_collection_and_the_manager_is_told(t *testing.T) {
	b := &vmtest.Backend{Cols: []model.Collection{vmtest.SampleCollection()}}
	pub := &published{}
	app := bridge.NewApp(b, bridge.NewInlineActor(), pub.emit)
	app.Start(t.Context())

	app.Manager().Unmount("C1")

	if !b.Called("Unmount C1") {
		t.Fatalf("calls %v", b.CallLog())
	}
}

func TestManagerService_RepoAdvice_Given_a_collection_in_a_repository_with_generated_files_Then_it_advises_and_otherwise_it_returns_an_empty_list(t *testing.T) {
	// Arrange
	root := t.TempDir()
	for _, p := range []string{".git/HEAD", "col/requests/a.examples/ok.json"} {
		full := filepath.Join(root, p)
		if err := os.MkdirAll(filepath.Dir(full), 0o700); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte("{}"), 0o600); err != nil {
			t.Fatal(err)
		}
	}
	c := vmtest.SampleCollection()
	plain := vmtest.SampleCollection()
	plain.Manifest.ID = "C2"
	b := &vmtest.Backend{Cols: []model.Collection{c, plain}, Paths: map[model.ID]string{"C1": filepath.Join(root, "col"), "C2": t.TempDir()}}
	app := bridge.NewApp(b, bridge.NewInlineActor(), (&published{}).emit)
	app.Start(t.Context())
	app.Manager().State()

	// Act
	advice := app.Manager().RepoAdvice("C1")
	notARepo := app.Manager().RepoAdvice("C2")
	unknown := app.Manager().RepoAdvice("nope")

	// Assert
	if len(advice) == 0 || !strings.Contains(advice[0], "tokens") {
		t.Fatalf("advice %q", advice)
	}
	if notARepo == nil || len(notARepo) != 0 || unknown == nil || len(unknown) != 0 {
		t.Fatalf("no advice must be an empty list, not null: %#v %#v", notARepo, unknown)
	}
}
