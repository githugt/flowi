// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"testing"
)

func TestGroup_Given_two_neighbouring_steps_Then_both_carry_the_name_and_undo_takes_it_off(t *testing.T) {
	// Arrange
	d, _, _ := newFlowDoc(t)

	// Act
	err := d.Group([]string{"b", "a"}, " session ")
	a, _ := d.Node("a")
	b, _ := d.Node("b")
	p, _ := d.Node("p")
	d.Undo()
	after, _ := d.Node("a")

	// Assert
	// Before: steps could only be wrapped in a container, which changes the run; there was no label to fold.
	if err != nil || a.Group != "session" || b.Group != "session" || p.Group != "" || after.Group != "" {
		t.Fatalf("err %v a %q b %q p %q after undo %q", err, a.Group, b.Group, p.Group, after.Group)
	}
}

func TestGroup_Given_steps_that_are_apart_Then_it_is_refused(t *testing.T) {
	// Arrange
	d, _, _ := newFlowDoc(t)

	// Act
	err := d.Group([]string{"a", "p"}, "")

	// Assert
	if err == nil {
		t.Fatal("a group of steps with one between them was made")
	}
}

func TestGroup_Given_no_name_Then_the_first_free_Group_n_is_used(t *testing.T) {
	// Arrange
	d, _, _ := newFlowDoc(t)
	_ = d.Group([]string{"a"}, "")

	// Act
	_ = d.Group([]string{"b"}, "")
	b, _ := d.Node("b")

	// Assert
	if b.Group != "Group 2" {
		t.Errorf("second group is %q", b.Group)
	}
}

func TestEditGroup_Given_a_colour_a_note_and_a_rename_Then_every_step_of_the_group_changes_and_ungroup_clears_it(t *testing.T) {
	// Arrange
	d, _, _ := newFlowDoc(t)
	_ = d.Group([]string{"a", "b"}, "one")

	// Act
	errColour := d.SetGroupColour("b", "teal")
	errNote := d.SetGroupNote("a", "  logs in first ")
	errName := d.RenameGroup("a", "two")
	a, _ := d.Node("a")
	b, _ := d.Node("b")
	errBad := d.SetGroupColour("a", "chartreuse")
	errUngroup := d.Ungroup("b")
	a2, _ := d.Node("a")

	// Assert
	if errColour != nil || errNote != nil || errName != nil || a.Group != "two" || b.Group != "two" || a.GroupColor != "teal" || b.GroupNote != "logs in first" {
		t.Fatalf("a %+v b %+v errs %v %v %v", a, b, errColour, errNote, errName)
	}
	if errBad == nil {
		t.Error("a colour that is not one of the colours was taken")
	}
	if errUngroup != nil || a2.Group != "" || a2.GroupColor != "" || a2.GroupNote != "" {
		t.Errorf("after ungroup %+v err %v", a2, errUngroup)
	}
}

func TestSetNote_Given_text_Then_the_step_has_it_trimmed_and_empty_takes_it_away(t *testing.T) {
	// Arrange
	d, _, _ := newFlowDoc(t)

	// Act
	err := d.SetNote("a", "  why this first  ")
	a, _ := d.Node("a")
	_ = d.SetNote("a", "")
	cleared, _ := d.Node("a")

	// Assert
	if err != nil || a.Note != "why this first" || cleared.Note != "" {
		t.Fatalf("err %v note %q cleared %q", err, a.Note, cleared.Note)
	}
}
