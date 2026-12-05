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

// The README's "Folder structure" section is the written contract of what Flowi puts on disk: collections in git,
// other people's collections, editors and CI scripts depend on these names. This test fails when the code starts using
// a file kind or folder the section does not mention, so a change to the layout is a decision with the README open,
// not an accident. It checks the names the code uses, not the prose; it cannot tell that the prose is still right.
//
// The test reads the README from the repository, so it is skipped where the module is built on its own.
func TestREADME_should_document_every_file_kind_and_folder_of_the_layout(t *testing.T) {
	data, err := os.ReadFile("../README.md")
	if err != nil {
		t.Skipf("no README beside the module: %v", err)
	}
	_, section, ok := strings.Cut(string(data), "## Folder structure")
	if !ok {
		t.Fatal("the README has no \"Folder structure\" section")
	}
	section, _, _ = strings.Cut(section, "\n## ")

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
			t.Errorf("the README's Folder structure section does not mention %q", n)
		}
	}
}
