// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"os"
	"path"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/flowioverlay"
	"github.com/githugt/flowi/lib/store"
)

// The page docs/collection-layout.md is the written contract of what Flowi puts on disk: collections in git,
// other people's collections, editors and CI scripts depend on these names. This test fails when the code starts using
// a file kind or folder the page does not mention, so a change to the layout is a decision with that page open,
// not an accident. It checks the names the code uses, not the prose; it cannot tell that the prose is still right.
//
// The test reads the page from the repository, so it is skipped where the module is built on its own.
//
// Before: the contract was the README's "Folder structure" section; it moved to its own page so the README can be short.
func TestCollectionLayoutDoc_should_document_every_file_kind_and_folder_of_the_layout(t *testing.T) {
	data, err := os.ReadFile("../docs/collection-layout.md")
	if err != nil {
		t.Skipf("no layout page beside the module: %v", err)
	}
	section := string(data)

	names := []string{
		// A collection: files and suffixes the loader reads (store/discover.go).
		"flowi.yaml", "_folder.yaml", ".req.yaml", flowSuffix, blueprintSuffix, authSuffix, ".layout.yaml", flowioverlay.Suffix,
		".examples", ".schemas", IgnoredProblemsFile, SpecLintFile, path.Base(store.GeneratedDescription), path.Base(store.GeneratedAsyncDescription),
		"requests/", "flows/", "environments/", "auths/", "blueprints/", "overlays/", "descriptions/", "protos/",
		".overlay.yaml", ".edits.overlay.yaml", ".files/", recordedFolder, grpcFolder,
		// The workspace.
		"settings.yaml", "workspace.yaml", "vault.enc", "drafts/", scratchDir, "trash/", "kept/", "session/", "users/default/",
		// What runs produce.
		"data/", editsDirName + "/", "responses/", "runs/", "cookies/", "access/", "activity/", "downloads/",
	}
	for _, n := range names {
		if !strings.Contains(section, n) {
			t.Errorf("docs/collection-layout.md does not mention %q", n)
		}
	}
}
