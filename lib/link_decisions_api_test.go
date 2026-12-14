// SPDX-License-Identifier: Apache-2.0

package flowi

import (
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"
)

func TestReadLinkDecisions_Given_a_written_file_When_read_back_Then_decisions_round_trip_and_odd_entries_are_dropped(t *testing.T) {
	// Arrange
	in := []LinkDecision{
		{Request: "orders/get", Input: "orderId", From: "orders/create", Field: "$.id"},
		{Request: "orders/get", Input: "orderId", From: "orders/list", Field: "$.items[].id", Rejected: true},
	}
	file := filepath.Join(t.TempDir(), LinkDecisionsFile)
	if err := os.WriteFile(file, append(renderLinkDecisions(in), []byte("  - request: lonely\n")...), 0o644); err != nil {
		t.Fatal(err)
	}

	// Act
	got, _ := readLinkDecisions(file)

	// Assert
	if !slices.Equal(got, in) {
		t.Fatalf("decisions = %+v, want %+v", got, in)
	}
}

func TestRenderLinkDecisions_Given_a_decision_When_rendered_Then_the_file_says_it_in_a_diff_friendly_way(t *testing.T) {
	// Arrange
	list := []LinkDecision{{Request: "a", Input: "x", From: "b", Field: "$.id", Rejected: true}}

	// Act
	text := string(renderLinkDecisions(list))

	// Assert
	for _, want := range []string{"links:\n", "  - request: a\n", "    field: $.id\n", "    decision: rejected\n"} {
		if !strings.Contains(text, want) {
			t.Fatalf("missing %q in\n%s", want, text)
		}
	}
}

func TestDecideLink_Given_a_candidate_decided_twice_When_listed_Then_the_later_word_replaces_the_earlier(t *testing.T) {
	// Arrange
	w, c := petsCollection(t)
	d := LinkDecision{Request: "pets/get", Input: "petId", From: "pets/add", Field: "$.id", Rejected: true}

	// Act
	err := w.Analysis().DecideLink(c, d)
	d.Rejected = false
	err2 := w.Analysis().DecideLink(c, d)
	got, err3 := w.Analysis().LinkDecisions(c)

	// Assert
	if err != nil || err2 != nil || err3 != nil {
		t.Fatalf("errors: %v %v %v", err, err2, err3)
	}
	if len(got) != 1 || got[0].Rejected {
		t.Fatalf("decisions = %+v", got)
	}
	if _, statErr := os.Stat(filepath.Join(collectionRoot(t, w, c), LinkDecisionsFile)); statErr != nil {
		t.Fatalf("file not written: %v", statErr)
	}
}

func TestForgetLinkDecision_Given_the_only_decision_When_forgotten_Then_the_file_is_removed(t *testing.T) {
	// Arrange
	w, c := petsCollection(t)
	d := LinkDecision{Request: "pets/get", Input: "petId", From: "pets/add", Field: "$.id"}
	if err := w.Analysis().DecideLink(c, d); err != nil {
		t.Fatal(err)
	}

	// Act
	err := w.Analysis().ForgetLinkDecision(c, d)

	// Assert
	if _, statErr := os.Stat(filepath.Join(collectionRoot(t, w, c), LinkDecisionsFile)); err != nil || !os.IsNotExist(statErr) {
		t.Fatalf("err %v, stat %v", err, statErr)
	}
}

func TestDecideLink_Given_an_incomplete_decision_When_made_Then_it_is_refused(t *testing.T) {
	// Arrange
	w, c := petsCollection(t)

	// Act
	err := w.Analysis().DecideLink(c, LinkDecision{Request: "pets/get", Input: "petId"})

	// Assert
	if !errors.Is(err, ErrLinkDecisionIncomplete) {
		t.Fatalf("err = %v", err)
	}
}
