// SPDX-License-Identifier: Apache-2.0

package fuzzcases

import (
	"encoding/json"
	"slices"
	"strings"
	"testing"
)

func decode(t *testing.T, text string) any {
	t.Helper()
	dec := json.NewDecoder(strings.NewReader(text))
	dec.UseNumber()
	var v any
	if err := dec.Decode(&v); err != nil {
		t.Fatal(err)
	}
	return v
}

func pathsOf(cs []Case) []string {
	var out []string
	for _, c := range cs {
		if !slices.Contains(out, c.Path) {
			out = append(out, c.Path)
		}
	}
	return out
}

func TestPlan_Given_no_places_Then_it_is_the_cases_for_every_field_and_lists_the_fields(t *testing.T) {
	// Before: the person could only say how many bad bodies to send, not where they went or what the list was.
	base := decode(t, `{"name":"ada","age":3,"tags":["x"]}`)

	got, err := Plan(base, nil, nil)

	if err != nil {
		t.Fatal(err)
	}
	if want := len(Cases(base, nil, 100000)); len(got.Cases) != want {
		t.Fatalf("%d cases, Cases says %d", len(got.Cases), want)
	}
	var fields []string
	for _, f := range got.Fields {
		fields = append(fields, f.Path+":"+f.Kind)
		if f.Tries == 0 {
			t.Errorf("%s has no tries", f.Path)
		}
	}
	for _, want := range []string{"age:number", "name:text", "tags:list", "tags[0]:text", "body:object"} {
		if !slices.Contains(fields, want) {
			t.Errorf("no field %s in %v", want, fields)
		}
	}
	for _, c := range got.Cases {
		if c.Path == "" || c.What == "" || c.Shown == "" || c.Name != c.Path+": "+c.What || c.Mine {
			t.Fatalf("case %+v", c)
		}
	}
}

func TestPlan_Given_a_skipped_place_Then_it_and_what_is_under_it_get_nothing(t *testing.T) {
	base := decode(t, `{"owner":{"email":"a@b.c","id":1},"name":"ada"}`)

	got, _ := Plan(base, nil, []Place{{Path: "owner", Skip: true}})

	for _, p := range pathsOf(got.Cases) {
		if p == "owner" || strings.HasPrefix(p, "owner.") {
			t.Errorf("%s was skipped", p)
		}
	}
	if !slices.Contains(pathsOf(got.Cases), "name") {
		t.Error("name is still tried")
	}
	all, _ := Plan(base, nil, nil)
	if len(got.Fields) != len(all.Fields) {
		t.Error("the field list does not shrink: the form needs every place to offer")
	}
}

func TestPlan_Given_own_values_Then_they_follow_the_built_in_ones_or_replace_them(t *testing.T) {
	base := decode(t, `{"age":3,"name":"ada"}`)

	added, err := Plan(base, nil, []Place{{Path: "age", Values: []string{"-1", "null", `"7"`, "forty"}}})
	only, _ := Plan(base, nil, []Place{{Path: "age", Values: []string{"-1"}, Only: true}})

	if err != nil {
		t.Fatal(err)
	}
	var mine []Case
	for _, c := range added.Cases {
		if c.Mine {
			mine = append(mine, c)
		}
	}
	if len(mine) != 4 || mine[0].Shown != "-1" || mine[1].Shown != "null" || mine[2].Shown != `"7"` || mine[3].Shown != `"forty"` {
		t.Fatalf("mine %+v", mine)
	}
	if b := mine[2].Body.(map[string]any)["age"]; b != "7" {
		t.Errorf("a quoted number is text: %#v", b)
	}
	if b := mine[0].Body.(map[string]any)["age"]; b != json.Number("-1") {
		t.Errorf("a bare number is a number: %#v", b)
	}
	var ageCases int
	for _, c := range only.Cases {
		if c.Path == "age" {
			ageCases++
			if !c.Mine {
				t.Errorf("only mine: %+v", c)
			}
		}
	}
	if ageCases != 1 {
		t.Errorf("%d cases for age", ageCases)
	}
}

func TestPlan_Given_a_place_the_body_does_not_have_Then_it_is_added_when_its_parent_exists(t *testing.T) {
	base := decode(t, `{"owner":{"id":1},"tags":["x"]}`)

	got, err := Plan(base, nil, []Place{{Path: "owner.admin", Values: []string{"true"}}, {Path: "isAdmin", Values: []string{"true"}}})
	_, orphan := Plan(base, nil, []Place{{Path: "nothing.here", Values: []string{"1"}}})
	_, pastList := Plan(base, nil, []Place{{Path: "tags[5]", Values: []string{"1"}}})
	_, underText := Plan(decode(t, `{"a":"x"}`), nil, []Place{{Path: "a.b", Values: []string{"1"}}})

	if err != nil {
		t.Fatal(err)
	}
	var added []string
	for _, c := range got.Cases {
		if c.Mine {
			added = append(added, c.Path)
			if c.Path == "owner.admin" && c.Body.(map[string]any)["owner"].(map[string]any)["admin"] != true {
				t.Errorf("%+v", c.Body)
			}
		}
	}
	if !slices.Equal(added, []string{"owner.admin", "isAdmin"}) {
		t.Errorf("added %v", added)
	}
	for name, err := range map[string]error{"orphan": orphan, "past the list": pastList, "under a text": underText} {
		if err == nil {
			t.Errorf("%s: no problem said", name)
		}
	}
}

func TestPlan_Given_a_bad_place_or_value_Then_the_problem_names_it(t *testing.T) {
	base := decode(t, `{"a":"x"}`)

	_, badPath := Plan(base, nil, []Place{{Path: "a..b", Values: []string{"1"}}})
	_, badTemplate := Plan(base, nil, []Place{{Path: "a", Values: []string{"${nope}"}}})
	_, tooBig := Plan(base, nil, []Place{{Path: "a", Values: []string{"${long:99999999}"}}})

	for name, err := range map[string]error{"path": badPath, "template": badTemplate, "size": tooBig} {
		if err == nil {
			t.Errorf("%s: no problem", name)
		}
	}
	if badTemplate != nil && !strings.Contains(badTemplate.Error(), "${nope}") {
		t.Errorf("%v", badTemplate)
	}
}

func TestParseValue(t *testing.T) {
	cases := []struct {
		in   string
		want any
	}{
		{"null", nil},
		{"12", json.Number("12")},
		{"-1.5", json.Number("-1.5")},
		{"true", true},
		{`"12"`, "12"},
		{"hello world", "hello world"},
		{"12 apples", "12 apples"},
		{"<script>alert(1)</script>", "<script>alert(1)</script>"},
		{"${long:3}", "aaa"},
		{"x${repeat:ab:2}y", "xababy"},
		{"a${crlf}b", "a\r\nb"},
		{`"${nul}"`, "\x00"},
		{"${rtl}${emoji}", "\u202e\U0001F4A9"},
	}
	for _, c := range cases {
		got, err := ParseValue(c.in)
		if err != nil || got != c.want {
			t.Errorf("%q: got %#v, %v; want %#v", c.in, got, err, c.want)
		}
	}
	if v, _ := ParseValue("[1,2]"); len(v.([]any)) != 2 {
		t.Error("a list is a list")
	}
	if v, _ := ParseValue(`{"a":1}`); v.(map[string]any)["a"] != json.Number("1") {
		t.Error("an object is an object")
	}
	for _, bad := range []string{"${long}", "${long:-1}", "${repeat:ab}", "${nul:1}", "${long:2000000}", "${repeat:abcdef:999999}"} {
		if _, err := ParseValue(bad); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
}

func TestParsePath(t *testing.T) {
	cases := map[string][]any{
		"":              nil,
		"body":          nil,
		"name":          {"name"},
		"owner.email":   {"owner", "email"},
		"tags[0]":       {"tags", 0},
		"items[1].name": {"items", 1, "name"},
		"[0].id":        {0, "id"},
		"a[0][1]":       {"a", 0, 1},
	}
	for in, want := range cases {
		got, err := ParsePath(in)
		if err != nil || !slices.Equal(got, want) {
			t.Errorf("%q: %v %v, want %v", in, got, err, want)
		}
	}
	for _, bad := range []string{".a", "a.", "a..b", "a[x]", "a[", "a[-1]", "a[0]b"} {
		if _, err := ParsePath(bad); err == nil {
			t.Errorf("%q should be refused", bad)
		}
	}
	if got, err := ParsePath("  owner.email "); err != nil || !slices.Equal(got, []any{"owner", "email"}) {
		t.Errorf("spaces around a place are not part of it: %v %v", got, err)
	}
	if pathText([]any{"items", 1, "name"}) != "items[1].name" {
		t.Error("a path reads back as it was written")
	}
}
