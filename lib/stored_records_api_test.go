// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoredRecords_Given_saved_responses_and_an_unreadable_file_When_read_Then_the_records_come_back_with_their_request_path(t *testing.T) {
	// Arrange
	w, c := petsCollection(t)
	target, err := w.Requests().New(c, "pets/get")
	if err != nil {
		t.Fatal(err)
	}
	dir := filepath.Join(w.Collections().DataDir(c), "responses", string(target.Request), "1")
	if err := os.MkdirAll(dir, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "last.json"), []byte(`{"status":201,"body":{"json":{"id":"abc123"}}}`), 0o600); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(dir, "broken.json"), []byte(`{not json`), 0o600); err != nil {
		t.Fatal(err)
	}

	// Act
	got, err := w.Responses().Records(c)

	// Assert
	if err != nil || len(got) != 1 || got[0].RequestPath != "pets/get" || got[0].Status != 201 {
		t.Fatalf("records %+v err %v", got, err)
	}
}
