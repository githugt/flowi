// SPDX-License-Identifier: Apache-2.0

package arazzo

import (
	"reflect"
	"testing"

	"github.com/goccy/go-yaml"
)

func TestPlain_should_give_the_same_maps_a_plain_parse_does(t *testing.T) {
	// Before: DecodeFlow parsed each document twice, once into maps and once in order; it now parses once, in
	// order, and this turns the result into the maps the first parse gave.
	src := []byte("workflows:\n  - workflowId: w\n    steps:\n      - stepId: a\n        parameters: [{name: x, value: 1}]\n    7: seven\n")
	var want map[string]any
	if err := yaml.Unmarshal(src, &want); err != nil {
		t.Fatal(err)
	}
	doc, err := parseOrdered(src)
	if err != nil {
		t.Fatal(err)
	}

	got := plain(valueOf(doc, "workflows"))

	if !reflect.DeepEqual(got, want["workflows"]) {
		t.Fatalf("got  %#v\nwant %#v", got, want["workflows"])
	}
}
