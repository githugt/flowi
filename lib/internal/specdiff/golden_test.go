// SPDX-License-Identifier: Apache-2.0

package specdiff

import (
	"flag"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

var update = flag.Bool("update", false, "write the expected change lists of the real description pairs") //nolint:gochecknoglobals // the standard golden-file flag; flags must be package-level to register before the test runs

// realPairs are revisions of the Swagger Petstore description (Apache-2.0), kept unchanged in testdata/petstore. See the
// README there for where each came from.
func realPairs() []struct{ name, old, new string } {
	return []struct{ name, old, new string }{
		{"2025-03-to-2025-08", "petstore-f1ed336a08.yaml", "petstore-9fb97b14d3.yaml"},
		{"2024-03-to-2025-03", "petstore-8644aa6a16.yaml", "petstore-f1ed336a08.yaml"},
	}
}

func parseFile(t *testing.T, name string) Surface {
	t.Helper()
	data, err := os.ReadFile(filepath.Join("testdata", "petstore", name))
	if err != nil {
		t.Fatal(err)
	}
	s, err := Parse(data)
	if err != nil {
		t.Fatalf("%s: %v", name, err)
	}
	return s
}

// line is how a change is written in an expected list: severity, kind, operation and where in it.
func line(c Change) string {
	at := c.Name + c.Field
	return strings.Join([]string{c.Severity, c.Kind, c.Operation, at}, "\t")
}

func TestDiff_Given_real_description_pairs_Then_the_changes_are_the_ones_written_beside_them(t *testing.T) {
	// Before: n/a. Nothing compared two versions of an API description.
	for _, p := range realPairs() {
		t.Run(p.name, func(t *testing.T) {
			var got []string
			for _, c := range Diff(parseFile(t, p.old), parseFile(t, p.new)) {
				got = append(got, line(c))
			}
			file := filepath.Join("testdata", "petstore", p.name+".changes.txt")
			if *update {
				if err := os.WriteFile(file, []byte(strings.Join(got, "\n")+"\n"), 0o644); err != nil {
					t.Fatal(err)
				}
			}
			want, err := os.ReadFile(file)
			if err != nil {
				t.Fatal(err)
			}
			if strings.Join(got, "\n")+"\n" != string(want) {
				t.Errorf("changes differ from %s\n--- got\n%s\n--- want\n%s", file, strings.Join(got, "\n"), want)
			}
		})
	}
}

func TestDiff_Given_the_commit_that_made_status_and_tags_required_Then_two_breaking_changes_and_nothing_else(t *testing.T) {
	got := Diff(parseFile(t, "petstore-f1ed336a08.yaml"), parseFile(t, "petstore-9fb97b14d3.yaml"))

	if len(got) != 2 {
		t.Fatalf("want 2 changes, got %v", texts(got))
	}
	for i, want := range []struct{ op, name string }{{"GET /pet/findByStatus", "query:status"}, {"GET /pet/findByTags", "query:tags"}} {
		c := got[i]
		if c.Kind != ParamNowRequired || c.Severity != Breaking || c.Operation != want.op || c.Name != want.name {
			t.Errorf("change %d = %+v, want %s on %s %s", i, c, ParamNowRequired, want.op, want.name)
		}
	}
}

func TestDiff_Given_a_description_and_itself_Then_nothing_changed(t *testing.T) {
	// Before: n/a. A description compared with itself must be quiet, or every sync would show noise.
	for _, f := range []string{"petstore-8644aa6a16.yaml", "petstore-f1ed336a08.yaml", "petstore-9fb97b14d3.yaml"} {
		s := parseFile(t, f)
		if got := Diff(s, s); len(got) != 0 {
			t.Errorf("%s against itself: %v", f, texts(got))
		}
		if got := Diff(parseFile(t, f), parseFile(t, f)); len(got) != 0 {
			t.Errorf("%s parsed twice: %v", f, texts(got))
		}
	}
}

func TestApply_Given_the_changes_of_a_real_pair_Then_diffing_again_gives_none_and_the_surface_is_the_new_one(t *testing.T) {
	for _, p := range realPairs() {
		t.Run(p.name, func(t *testing.T) {
			before, after := parseFile(t, p.old), parseFile(t, p.new)

			got, err := Apply(before, Diff(before, after))
			if err != nil {
				t.Fatal(err)
			}

			if left := Diff(got, after); len(left) != 0 {
				t.Errorf("after applying the diff, %d changes are left: %v", len(left), texts(left))
			}
			if !reflect.DeepEqual(got, after) {
				t.Errorf("the applied surface is not the new one")
			}
		})
	}
}

func TestApply_Given_the_changes_of_every_kind_Then_diffing_again_gives_none(t *testing.T) {
	for _, c := range kindCases() {
		t.Run(c.kind, func(t *testing.T) {
			before, _ := Parse([]byte(c.old))
			after, _ := Parse([]byte(c.next))

			got, err := Apply(before, Diff(before, after))
			if err != nil {
				t.Fatal(err)
			}

			if left := Diff(got, after); len(left) != 0 {
				t.Errorf("changes left after applying: %v", texts(left))
			}
		})
	}
}

func TestApply_Given_a_surface_Then_it_is_not_changed(t *testing.T) {
	given, next := parseFile(t, "petstore-8644aa6a16.yaml"), parseFile(t, "petstore-f1ed336a08.yaml")
	untouched := parseFile(t, "petstore-8644aa6a16.yaml")

	if _, err := Apply(given, Diff(given, next)); err != nil {
		t.Fatal(err)
	}

	if !reflect.DeepEqual(given, untouched) {
		t.Error("Apply changed the surface it was given")
	}
}

func TestApply_Given_changes_made_from_another_surface_Then_it_is_an_error_not_a_guess(t *testing.T) {
	before, after := parseFile(t, "petstore-f1ed336a08.yaml"), parseFile(t, "petstore-9fb97b14d3.yaml")
	other := Surface{Operations: map[string]Operation{}}

	if _, err := Apply(other, Diff(before, after)); err == nil {
		t.Error("applying to a surface without the operations gave no error")
	}
}
