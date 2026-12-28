// SPDX-License-Identifier: Apache-2.0

package analysis

import (
	"slices"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/model"
)

func fmtField(typ, format string, enum ...any) map[string]any {
	f := typed(typ)
	if format != "" {
		f["format"] = format
	}
	if len(enum) > 0 {
		f["enum"] = enum
	}
	return f
}

// Before: a response field was suggested for an input by its name alone, so a uuid was offered for a date and a text
// status for a number.
func TestComputeLinks_Given_the_request_schema_describes_the_input_When_a_field_does_not_fit_Then_it_is_not_suggested(t *testing.T) {
	// Arrange
	in := linksFixture()
	in.Collection.Requests = append(in.Collection.Requests,
		linkRequest("r7", "reports/run", "POST", "{{env.base}}/reports"),
		linkRequest("r8", "a/make", "POST", "{{env.base}}/a"),
		linkRequest("r9", "b/make", "POST", "{{env.base}}/b"),
		linkRequest("r10", "c/make", "POST", "{{env.base}}/c"),
		linkRequest("r11", "d/make", "POST", "{{env.base}}/d"),
	)
	in.Collection.Requests[len(in.Collection.Requests)-5].Versions[0].Body = model.Body{JSON: `{"since": "{{since}}"}`}
	in.Schemas = append(in.Schemas,
		StoredSchema{Request: "reports/run", Kind: "request", Schema: obj(map[string]any{"since": fmtField("string", "date")})},
		created("a/make", map[string]any{"since": fmtField("string", "uuid")}), // a different format: ruled out
		created("b/make", map[string]any{"since": fmtField("string", "date")}), // the same format: backed
		created("c/make", map[string]any{"since": fmtField("number", "")}),     // a different type: ruled out
		created("d/make", map[string]any{"since": fmtField("string", "")}),     // says nothing more: stays
	)

	// Act
	got := inputOf(t, ComputeLinks(in), "reports/run", "since")

	// Assert
	var from []string
	for _, c := range got.Candidates {
		from = append(from, c.From)
	}
	if slices.Contains(from, "a/make") || slices.Contains(from, "c/make") || !slices.Contains(from, "b/make") || !slices.Contains(from, "d/make") {
		t.Fatalf("candidates %v", from)
	}
	if from[0] != "b/make" || !slices.ContainsFunc(got.Candidates[0].Reasons, func(r string) bool { return strings.Contains(r, "both are date") }) {
		t.Errorf("the one with the same format comes first and says why: %+v", got.Candidates)
	}
}

func TestFieldFits_Given_enums_and_schema_titles_Then_shared_values_back_it_and_none_in_common_rule_it_out(t *testing.T) {
	src := SourceField{Type: "string", Enum: []string{"open", "closed"}, Schema: "Order"}

	ok, bonus, why := fieldFits(src, leaf{typ: "string", enum: []string{"closed", "void"}, schema: "Order"})
	noOverlap, _, _ := fieldFits(src, leaf{typ: "string", enum: []string{"a", "b"}})
	mixed, _, _ := fieldFits(SourceField{Type: "number|string"}, leaf{typ: "string"})

	if !ok || bonus != 2 || len(why) != 2 || noOverlap || !mixed {
		t.Fatalf("ok %v bonus %d why %v noOverlap %v mixed %v", ok, bonus, why, noOverlap, mixed)
	}
}
