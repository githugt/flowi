// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/spf13/cobra"
)

func TestPrintDestinations_Given_none_When_printed_Then_says_where_to_add_one(t *testing.T) {
	// Arrange
	var buf bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)

	// Act
	printDestinations(cmd, nil)

	// Assert
	if !strings.Contains(buf.String(), "No destinations") || !strings.Contains(buf.String(), "flowi.yaml") {
		t.Errorf("output %q", buf.String())
	}
}

func TestPrintDestinations_Given_destinations_When_printed_Then_one_line_each_with_the_kind(t *testing.T) {
	// Arrange
	var buf bytes.Buffer
	cmd := &cobra.Command{}
	cmd.SetOut(&buf)

	// Act
	printDestinations(cmd, []jsonDestination{
		{Collection: "shop", Name: "team", Kind: "slack"},
		{Collection: "shop", Name: "oncall", Kind: "pagerduty", Description: "Wakes the on-call"},
	})

	// Assert
	want := "shop: team  (slack)\nshop: oncall  (pagerduty)\n    Wakes the on-call\n"
	if buf.String() != want {
		t.Errorf("output %q, want %q", buf.String(), want)
	}
}

func TestJSONDestination_When_encoded_Then_holds_no_address_and_no_key(t *testing.T) {
	// Before: a listing that included an address would have put a Slack hook, which is a credential, into a ticket.
	data, err := json.Marshal(jsonDestination{Collection: "shop", Name: "team", Kind: "slack"})

	if err != nil {
		t.Fatal(err)
	}
	for _, field := range []string{`"url"`, `"key"`} {
		if strings.Contains(string(data), field) {
			t.Errorf("%s is in %s", field, data)
		}
	}
}
