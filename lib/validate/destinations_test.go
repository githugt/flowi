// SPDX-License-Identifier: Apache-2.0

package validate

import (
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/diag"
	"github.com/githugt/flowi/lib/model"
)

func reportNode(id, destination string) model.Node {
	return model.Node{ID: id, Type: "report", Params: []model.Field{{Key: "destination", Value: destination}}}
}

// Before: a Report step could name a destination that did not exist, and the run found out when it reached the step.
func TestValidate_Given_a_report_step_naming_no_destination_Then_FLW_DEST_002_with_the_known_names(t *testing.T) {
	// Arrange
	f := newFixture(t)
	c := f.collection("app")
	c.Manifest.Destinations = []model.Destination{{Name: "team", Kind: model.DestSlack, URL: "{{secret.hook}}"}}
	f.flow(&c, "checkout", reportNode("tell", "pagers"))

	// Act
	got := Validate(Target{Collections: []model.Collection{c}})

	// Assert
	d := only(t, got, diag.CodeDestUnknown)
	if !strings.HasSuffix(d.Path, "destination") || d.Args["known"] != "team" {
		t.Errorf("path %q, known %q", d.Path, d.Args["known"])
	}
}

func TestValidate_Given_a_report_step_naming_a_destination_or_a_template_Then_nothing_is_reported(t *testing.T) {
	// Arrange
	f := newFixture(t)
	c := f.collection("app")
	c.Manifest.Destinations = []model.Destination{{Name: "team", Kind: model.DestSlack, URL: "{{secret.hook}}"}}
	f.flow(&c, "checkout", reportNode("a", "team"), reportNode("b", "{{vars.where}}"))

	// Act
	got := Validate(Target{Collections: []model.Collection{c}})

	// Assert
	for _, d := range got {
		if d.Code == diag.CodeDestUnknown {
			t.Errorf("unexpected %s: %s", d.Code, d.Path)
		}
	}
}

func TestValidate_Given_destinations_that_cannot_be_used_Then_each_is_reported_in_place(t *testing.T) {
	// Arrange
	f := newFixture(t)
	c := f.collection("app")
	f.request(&c, "reports/log-run", "1")
	c.Manifest.Destinations = []model.Destination{
		{Name: "ok", Kind: model.DestSlack, URL: "{{secret.hook}}"},
		{Name: "ok", Kind: model.DestSlack, URL: "{{secret.hook}}"},
		{Name: "typo", Kind: model.DestSlack, URL: "hooks.slack.test/abc"},
		{Name: "log", Kind: model.DestRequest, Request: "reports/gone"},
		{Name: "fine-log", Kind: model.DestRequest, Request: "reports/log-run"},
	}

	// Act
	got := Validate(Target{Collections: []model.Collection{c}})

	// Assert
	var paths []string
	for _, d := range got {
		if d.Code == diag.CodeDestInvalid {
			paths = append(paths, d.Path)
		}
	}
	want := []string{"$.destinations[1]", "$.destinations[2]", "$.destinations[3]"}
	if strings.Join(paths, " ") != strings.Join(want, " ") {
		t.Errorf("paths %v, want %v", paths, want)
	}
}

func TestValidate_Given_a_credential_written_out_in_a_destination_Then_FLW_DEST_004_names_the_field(t *testing.T) {
	// Before: nothing noticed a Slack hook typed into flowi.yaml, which is committed and shared.
	f := newFixture(t)
	c := f.collection("app")
	c.Manifest.Destinations = []model.Destination{
		{Name: "chat", Kind: model.DestSlack, URL: "https://hooks.example/fake-token"},
		{Name: "page", Kind: model.DestPagerDuty, Key: "fake-key"},
		{Name: "safe", Kind: model.DestSlack, URL: "{{secret.slack_hook}}"},
		{Name: "own", Kind: model.DestWebhook, URL: "https://ci.example/hook"},
		{Name: "keyed", Kind: model.DestWebhook, URL: "https://ci.example/hook", Headers: []model.KeyValue{
			{Key: "X-Api-Key", Value: "fake-key"}, {Key: "Authorization", Value: "Bearer {{secret.hook}}"}, {Key: "X-Source", Value: "flowi"},
		}},
	}

	got := Validate(Target{Collections: []model.Collection{c}})

	var paths []string
	for _, d := range got {
		if d.Code == diag.CodeDestLiteral {
			paths = append(paths, d.Path)
		}
	}
	if strings.Join(paths, " ") != "$.destinations[0].url $.destinations[1].key $.destinations[4].headers.X-Api-Key" {
		t.Errorf("paths %v", paths)
	}
}
