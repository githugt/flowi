// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"

	"github.com/githugt/flowi/app/internal/bridge"
)

func TestManagerService_CheckSpecChanges_Given_a_newer_spec_at_an_address_Then_it_is_downloaded_and_compared(t *testing.T) {
	up := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "application/yaml")
		_, _ = w.Write([]byte("openapi: 3.0.3\n"))
	}))
	t.Cleanup(up.Close)
	specs := &fakeSpecs{sync: breakingSync()}
	_, _, _, app, _ := openLoginOptions(t, bridge.WithSpecOverlays(specs))

	_, err := app.Manager().CheckSpecChanges("C1", "pets", up.URL+"/pets.yaml")

	if err != nil || len(specs.synced) != 1 || string(specs.synced[0]) != "openapi: 3.0.3\n" {
		t.Fatalf("err %v synced %q", err, specs.synced)
	}
}

func TestManagerService_CheckSpecChanges_Given_a_source_that_cannot_be_read_Then_the_error_says_where_and_nothing_is_compared(t *testing.T) {
	notFound := httptest.NewServer(http.NotFoundHandler())
	t.Cleanup(notFound.Close)
	page := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html")
		_, _ = w.Write([]byte("<html>sign in</html>"))
	}))
	t.Cleanup(page.Close)
	cases := []struct{ name, source, want string }{
		{"a file that is not there", filepath.Join(t.TempDir(), "gone.yaml"), "reading "},
		{"an address that answers 404", notFound.URL + "/pets.yaml", "404"},
		{"an address that answers with a web page", page.URL + "/pets.yaml", "web page"},
		{"an address nobody listens at", "http://127.0.0.1:1/pets.yaml", "downloading http://127.0.0.1:1/pets.yaml"},
	}
	for _, c := range cases {
		specs := &fakeSpecs{sync: breakingSync()}
		_, _, _, app, _ := openLoginOptions(t, bridge.WithSpecOverlays(specs))

		_, err := app.Manager().CheckSpecChanges("C1", "pets", c.source)

		if err == nil || !strings.Contains(err.Error(), c.want) || len(specs.synced) != 0 {
			t.Errorf("%s: err %v, compared %d", c.name, err, len(specs.synced))
		}
	}
}

func TestManagerService_CheckSpecChanges_Given_an_address_with_a_password_that_fails_Then_the_error_does_not_show_the_password(t *testing.T) {
	// Before: the error named the address as it was typed, so a password in it was shown in the dialog and could be copied
	// into a chat or a log with the error.
	specs := &fakeSpecs{sync: breakingSync()}
	_, _, _, app, _ := openLoginOptions(t, bridge.WithSpecOverlays(specs))

	_, err := app.Manager().CheckSpecChanges("C1", "pets", "http://svc:pw-1234567@127.0.0.1:1/pets.yaml")

	if err == nil || strings.Contains(err.Error(), "pw-1234567") {
		t.Fatalf("err %v", err)
	}
}
