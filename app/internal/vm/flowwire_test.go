// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/engine"

	"github.com/githugt/flowi/app/internal/vm"
)

// Before: a link from a step in a branch to one outside it was accepted and never drawn.
func TestFlowDoc_CanWait_Should_accept_only_an_earlier_step_of_the_same_list(t *testing.T) {
	d, _, _ := newFlowDoc(t) // a, b, p{b1: x, b2: y}

	cases := []struct {
		from, to string
		ok       bool
		reason   string
	}{
		{"a", "b", true, ""},
		{"a", "p", true, ""},
		{"b", "a", false, "b comes after a"},
		{"a", "a", false, "cannot wait for itself"},
		{"a", "x", false, "different lists"},
		{"x", "b", false, "different lists"},
		{"x", "y", false, "different lists"},
		{"a", "nope", false, "there is no step nope"},
	}
	for _, c := range cases {
		ok, why := d.CanWait(c.from, c.to)
		if ok != c.ok || (c.reason != "" && !strings.Contains(why, c.reason)) {
			t.Errorf("%s → %s: ok %v, %q", c.from, c.to, ok, why)
		}
	}
}

func TestFlowDoc_WireTargets_Should_list_every_step_including_those_in_branches(t *testing.T) {
	d, _, _ := newFlowDoc(t)

	got := map[string]bool{}
	for _, tg := range d.WireTargets("a", vm.WireWait) {
		got[tg.ID] = tg.OK
	}
	data := map[string]bool{}
	for _, tg := range d.WireTargets("a", vm.WireData) {
		data[tg.ID] = tg.OK
	}

	if len(got) != 5 || !got["b"] || !got["p"] || got["x"] || got["y"] || got["a"] {
		t.Fatalf("wait targets %v", got)
	}
	if !data["b"] || !data["x"] || data["a"] { // a value, unlike an arrow, reaches into a branch that comes after
		t.Fatalf("data targets %v", data)
	}
}

func wireDetail() vm.NodeDetail {
	return vm.NodeDetail{
		Outputs: map[string]any{"count": float64(3)},
		Record: &engine.Record{
			Status: 201,
			Header: []engine.Header{{Name: "ETag", Value: `"v1"`}, {Name: "Authorization", Value: "Bearer s3cret-token-value"}, {Name: "Set-Cookie", Value: "sid=abc123"}},
			Body:   engine.Body{JSON: map[string]any{"items": []any{map[string]any{"id": "a1"}, map[string]any{"id": "b2"}}, "token": "tok-1"}},
		},
	}
}

func TestPreviewWire_Given_a_step_that_has_not_run_Then_there_is_nothing_to_show(t *testing.T) {
	got := vm.PreviewWire(wireDetail(), false, "body")

	if got.Ran || got.Found || got.Text != "" || len(got.Children) != 0 {
		t.Fatalf("got %+v", got)
	}
}

func TestPreviewWire_Given_a_run_When_a_path_is_read_Then_lists_headers_and_outputs_are_reachable(t *testing.T) {
	cases := map[string]string{
		"status":           "201",
		"count":            "3",
		"body.token":       "tok-1",
		"body.items[1].id": "b2",
		"body.items.0.id":  "a1",
		"headers.etag":     `"v1"`,
		"headers.ETAG":     `"v1"`, // header names do not care about case
	}
	for path, want := range cases {
		t.Run(path, func(t *testing.T) {
			got := vm.PreviewWire(wireDetail(), true, path)

			if !got.Ran || !got.Found || got.Text != want {
				t.Fatalf("got %+v, want text %q", got, want)
			}
		})
	}
}

func TestPreviewWire_Given_a_path_with_nothing_there_Then_it_says_not_found_and_shows_no_children(t *testing.T) {
	for _, path := range []string{"body.nope", "body.items[2]", "body.items[-1]", "body.items.x", "status.deeper", "body.token.deeper"} {
		t.Run(path, func(t *testing.T) {
			got := vm.PreviewWire(wireDetail(), true, path)

			if !got.Ran || got.Found || got.Text != "" || len(got.Children) != 0 {
				t.Fatalf("got %+v", got)
			}
		})
	}
}

func TestPreviewWire_Given_credential_headers_Then_their_values_are_never_shown(t *testing.T) {
	// The dialog shows what a wire would pass: a credential header must not be shown whole there.
	auth := vm.PreviewWire(wireDetail(), true, "headers.authorization")
	cookie := vm.PreviewWire(wireDetail(), true, "headers.set-cookie")
	all := vm.PreviewWire(wireDetail(), true, "headers")

	shown := auth.Text + "|" + cookie.Text + "|" + all.Text
	for _, c := range all.Children {
		shown += "|" + c.Sample
	}
	if strings.Contains(shown, "s3cret-token-value") || strings.Contains(shown, "abc123") {
		t.Fatalf("a credential reached the preview: %s", shown)
	}
	if !strings.Contains(auth.Text, "Bearer") || !strings.Contains(auth.Text, "••") {
		t.Fatalf("the scheme stays and the secret is hidden: %q", auth.Text)
	}
}

func TestPreviewWire_Given_a_container_Then_children_are_sorted_branches_are_marked_and_the_list_is_capped(t *testing.T) {
	big := map[string]any{}
	for i := 0; i < 45; i++ {
		big["k"+string(rune('a'+i%26))+string(rune('a'+i/26))] = float64(i)
	}
	d := vm.NodeDetail{Outputs: map[string]any{"big": big, "long": strings.Repeat("é", 500), "empty": map[string]any{}}}

	root := vm.PreviewWire(d, true, "")
	bigView := vm.PreviewWire(d, true, "big")
	long := vm.PreviewWire(d, true, "long")
	body := vm.PreviewWire(wireDetail(), true, "body")

	if len(bigView.Children) != 30 || bigView.Children[0].Path != "big.kaa" {
		t.Fatalf("children of a big map: %d, first %+v", len(bigView.Children), bigView.Children[0])
	}
	if got := []rune(long.Text); len(got) != 201 || got[200] != '…' {
		t.Fatalf("a long text is cut to 200 characters and an ellipsis: %d", len(got))
	}
	for _, c := range root.Children {
		if c.Name == "big" && (!c.Branch || c.Sample != "45 keys") || c.Name == "empty" && c.Branch {
			t.Errorf("child %+v", c)
		}
	}
	if len(body.Children) != 2 || body.Children[0].Name != "items" || body.Children[0].Sample != "2 items" || !body.Children[0].Branch || body.Children[1].Sample != "tok-1" {
		t.Fatalf("children of the body: %+v", body.Children)
	}
}
