// SPDX-License-Identifier: Apache-2.0

package pubsub

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

const testKey = `{"type":"service_account","project_id":"p","client_email":"a@p.iam.gserviceaccount.com","private_key":"x"}`

func TestExplicitCredentials_Given_a_path_outside_the_collection_Then_it_is_refused_unless_allowed(t *testing.T) {
	// Before: credentials_json naming any file was read as written, so a cloned collection could use a key kept
	// elsewhere on the machine.
	base := t.TempDir()
	root := filepath.Join(base, "col")
	if err := os.MkdirAll(root, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(base, "key.json"), []byte(testKey), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "inside.json"), []byte(testKey), 0o600); err != nil {
		t.Fatal(err)
	}

	for _, p := range []string{"../key.json", filepath.Join(base, "key.json")} {
		_, err := explicitCredentials(p, root, false)

		if err == nil || !strings.Contains(err.Error(), "outside the collection folder") {
			t.Errorf("%s: got %v, want refused", p, err)
		}
		if _, err := explicitCredentials(p, root, true); err != nil {
			t.Errorf("%s with files.allow_outside_collection: %v", p, err)
		}
	}
	if _, err := explicitCredentials("inside.json", root, false); err != nil {
		t.Errorf("inside the collection: %v", err)
	}
	if _, err := explicitCredentials(testKey, root, false); err != nil {
		t.Errorf("inline JSON: %v", err)
	}
}
