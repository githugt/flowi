// SPDX-License-Identifier: AGPL-3.0-or-later

package bridge_test

import (
	"slices"
	"testing"
)

func TestRequestService_AddCheck_Given_a_check_the_list_lacks_Then_it_is_added_and_the_request_saved(t *testing.T) {
	// Before: the run inspector could name the check that would have caught a failure earlier, but adding it meant opening
	// the request and typing it in the Assert tab.
	// Arrange
	reqs, v, _, b := openLogin(t)

	// Act
	added, err := reqs.AddCheck(v.Node, "body.stock > 0")
	again, err2 := reqs.AddCheck(v.Node, "body.stock > 0")

	// Assert
	if err != nil || err2 != nil || !added || again {
		t.Fatalf("added %v again %v errors %v %v", added, again, err, err2)
	}
	if len(b.Saved) == 0 || !slices.Contains(b.Saved[len(b.Saved)-1].Versions[0].Assert, "body.stock > 0") {
		t.Errorf("saved %+v", b.Saved)
	}
	last := b.Saved[len(b.Saved)-1].Versions[0].Assert
	if n := len(slices.DeleteFunc(slices.Clone(last), func(l string) bool { return l != "body.stock > 0" })); n != 1 {
		t.Errorf("the check was listed %d times", n)
	}
}

func TestRequestService_AddCheck_Given_a_blank_line_or_an_unknown_request_Then_it_says_what_is_wrong(t *testing.T) {
	// Arrange
	reqs, v, _, _ := openLogin(t)

	// Act
	_, blank := reqs.AddCheck(v.Node, "  ")
	_, unknown := reqs.AddCheck("no-such-node", "status == 200")

	// Assert
	if blank == nil || unknown == nil {
		t.Errorf("blank %v unknown %v", blank, unknown)
	}
}
