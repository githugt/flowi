// SPDX-License-Identifier: AGPL-3.0-or-later

package vm_test

import (
	"slices"
	"strings"
	"testing"

	"github.com/stretchr/testify/assert"

	"github.com/githugt/flowi/lib/model"

	"github.com/githugt/flowi/app/internal/vm"
)

func TestDestinationKinds_Given_every_library_kind_Then_the_screen_knows_how_to_ask_for_it(t *testing.T) {
	// Before: a kind the library gained would have no fields on the screen and could not be filled in.
	var got []string
	for _, k := range vm.DestinationKinds() {
		got = append(got, k.Kind)
		if k.Label == "" || k.Hint == "" || len(k.Fields) == 0 {
			t.Errorf("kind %s is incomplete: %+v", k.Kind, k)
		}
	}

	if want := model.DestinationKinds(); !slices.Equal(got, want) {
		t.Errorf("kinds %v, want the library's %v", got, want)
	}
}

func TestDestinationKinds_Given_a_kind_Then_it_asks_only_for_what_it_uses(t *testing.T) {
	fields := map[string][]string{}
	for _, k := range vm.DestinationKinds() {
		fields[k.Kind] = k.Fields
	}

	if !slices.Equal(fields[model.DestSlack], []string{"url"}) || !slices.Equal(fields[model.DestRequest], []string{"request"}) {
		t.Errorf("fields %v", fields)
	}
	if !slices.Contains(fields[model.DestPagerDuty], "key") || !slices.Contains(fields[model.DestPagerDuty], "severity") {
		t.Errorf("PagerDuty needs a key and a severity: %v", fields[model.DestPagerDuty])
	}
}

func TestDestinationUses_Given_flows_with_report_steps_Then_each_use_names_the_flow_and_the_step(t *testing.T) {
	// Arrange
	step := func(id, dest string) model.Node {
		return model.Node{ID: id, Name: "Tell " + id, Type: "report", Params: []model.Field{{Key: "destination", Value: dest}}}
	}
	c := model.Collection{Flows: []model.Flow{
		{Path: "checkout", Nodes: []model.Node{step("a", "team"), step("b", "oncall")}},
		{Path: "nightly", Nodes: []model.Node{{ID: "loop", Type: "batch", Branches: []model.Branch{{ID: "x", Nodes: []model.Node{step("c", "team")}}}}}},
	}}

	// Act
	got := vm.DestinationUses(c, "team")

	// Assert
	if len(got) != 2 || !strings.HasPrefix(got[0], "checkout (") || !strings.HasPrefix(got[1], "nightly (") {
		t.Errorf("uses %v", got)
	}
}

func TestDestinationNote_Given_a_credential_written_out_Then_it_says_to_use_a_secret(t *testing.T) {
	tests := []struct {
		name string
		d    model.Destination
		want bool
	}{
		{"slack address written out", model.Destination{Kind: model.DestSlack, URL: "https://hooks.example/fake-token"}, true},
		{"slack from a secret", model.Destination{Kind: model.DestSlack, URL: "{{secret.slack_hook}}"}, false},
		{"pagerduty key written out", model.Destination{Kind: model.DestPagerDuty, Key: "fake-key"}, true},
		{"a webhook of your own", model.Destination{Kind: model.DestWebhook, URL: "https://ci.example/hook"}, false},
		{"a webhook token written out", model.Destination{Kind: model.DestWebhook, URL: "https://ci.example/hook", Headers: []model.KeyValue{{Key: "Authorization", Value: "Bearer fake-token"}}}, true},
		{"a webhook token from a secret", model.Destination{Kind: model.DestWebhook, Headers: []model.KeyValue{{Key: "Authorization", Value: "Bearer {{secret.hook}}"}}}, false},
		{"a plain header", model.Destination{Kind: model.DestWebhook, Headers: []model.KeyValue{{Key: "X-Source", Value: "flowi"}}}, false},
		{"nothing yet", model.Destination{Kind: model.DestSlack}, false},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			// Act
			got := vm.DestinationNote(tc.d)

			// Assert
			if (got != "") != tc.want {
				t.Errorf("note %q, want a note: %v", got, tc.want)
			}
		})
	}
}

func TestDestinationFlows_Given_two_steps_of_one_flow_When_counted_Then_the_flow_counts_once(t *testing.T) {
	step := func(id string) model.Node {
		return model.Node{ID: id, Type: "report", Params: []model.Field{{Key: "destination", Value: "team"}}}
	}
	c := model.Collection{Flows: []model.Flow{{Path: "a", Nodes: []model.Node{step("one"), step("two")}}, {Path: "b"}}}

	assert.Equal(t, 1, vm.DestinationFlows(c, "team"))
}

func TestParseHeaders_Given_lines_Then_each_is_a_name_and_value_and_a_bad_line_is_not_repeated(t *testing.T) {
	got, err := vm.ParseHeaders("Authorization: Bearer {{secret.hook}}\n\n X-Url : http://a.example \n")
	want := []model.KeyValue{{Key: "Authorization", Value: "Bearer {{secret.hook}}"}, {Key: "X-Url", Value: "http://a.example"}}

	if err != nil || !slices.Equal(got, want) || vm.FormatHeaders(got) != "Authorization: Bearer {{secret.hook}}\nX-Url: http://a.example" {
		t.Fatalf("%+v, %v", got, err)
	}
	// A line with no colon may be a token pasted on its own, so the message must not quote it.
	if _, err := vm.ParseHeaders("X-A: 1\nfake-token"); err == nil || !strings.Contains(err.Error(), "line 2") || strings.Contains(err.Error(), "fake-token") {
		t.Fatalf("%v", err)
	}
}

// Before: a hook or a token typed into a destination was written into flowi.yaml, and only a note said so afterwards.
func TestDestinationPlainSecrets_Given_typed_credentials_Then_only_new_ones_are_asked_about(t *testing.T) {
	saved := model.Destination{Name: "own", Kind: model.DestWebhook, Headers: []model.KeyValue{{Key: "X-Api-Key", Value: "fake-old"}}}
	draft := model.Destination{Name: "own", Kind: model.DestWebhook, URL: "https://ci.example/hook", Headers: []model.KeyValue{
		{Key: "X-Api-Key", Value: "fake-old"}, {Key: "Authorization", Value: "Bearer fake-token"}, {Key: "X-Source", Value: "flowi"},
	}}

	got := vm.DestinationPlainSecrets(draft, saved)
	chat := vm.DestinationPlainSecrets(model.Destination{Name: "team", Kind: model.DestSlack, URL: "https://hooks.example/fake"}, model.Destination{})

	if len(got) != 1 || got[0].ID != "header:Authorization" || got[0].Literal != "fake-token" || got[0].Prefix != "Bearer " {
		t.Errorf("webhook %+v", got)
	}
	if len(chat) != 1 || chat[0].ID != "url" {
		t.Errorf("chat %+v", chat)
	}
}
