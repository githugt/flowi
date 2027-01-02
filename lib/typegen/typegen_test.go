// SPDX-License-Identifier: Apache-2.0

package typegen_test

import (
	"encoding/json"
	"errors"
	"go/format"
	"strings"
	"testing"

	"github.com/githugt/flowi/lib/typegen"
)

const order = `{"id": 7, "total": 12.5, "customer_id": "c-1", "note": null,
  "items": [{"sku": "a", "qty": 1}, {"sku": "b", "qty": 2, "gift": true}], "tags": []}`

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

func generate(t *testing.T, lang, body string) string {
	t.Helper()
	out, err := typegen.Generate(lang, "get order", decode(t, body))
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func TestGenerate_Given_an_object_Then_each_language_declares_it_and_what_it_holds(t *testing.T) {
	// Before: types for a response were written by hand from the body.
	want := map[string]string{
		typegen.TypeScript: `export interface GetOrder {
  customer_id: string
  id: number
  items: Item[]
  note: unknown
  tags: unknown[]
  total: number
}

export interface Item {
  gift?: boolean
  qty: number
  sku: string
}
`,
		typegen.Go: "type GetOrder struct {\n\tCustomerID string `json:\"customer_id\"`\n\tID int64 `json:\"id\"`\n\tItems []Item `json:\"items\"`\n\tNote any `json:\"note\"`\n\tTags []any `json:\"tags\"`\n\tTotal float64 `json:\"total\"`\n}\n\ntype Item struct {\n\tGift *bool `json:\"gift,omitempty\"`\n\tQty int64 `json:\"qty\"`\n\tSku string `json:\"sku\"`\n}\n",
		typegen.Kotlin: `@Serializable
data class GetOrder(
    @SerialName("customer_id") val customerId: String,
    val id: Long,
    val items: List<Item>,
    val note: JsonElement?,
    val tags: List<JsonElement>,
    val total: Double,
)

@Serializable
data class Item(
    val gift: Boolean? = null,
    val qty: Long,
    val sku: String,
)
`,
	}
	for lang, text := range want {
		if got := generate(t, lang, order); got != text {
			t.Errorf("%s:\n%s\nwant\n%s", lang, got, text)
		}
	}
}

func TestGenerate_Given_keys_a_server_made_awkward_Then_none_reaches_the_code_unescaped(t *testing.T) {
	body := `{"a\"b": 1, "x-y": 2, "x_y": 3, "9lives": "${secret}", "$ref": true, "when": 1, "back` + "`" + `tick\n}": 1}`

	ts, goCode, kt := generate(t, typegen.TypeScript, body), generate(t, typegen.Go, body), generate(t, typegen.Kotlin, body)

	if !strings.Contains(ts, `"a\"b": number`) || !strings.Contains(ts, `"x-y": number`) || !strings.Contains(ts, `"9lives": string`) {
		t.Errorf("typescript:\n%s", ts)
	}
	if _, err := format.Source([]byte("package p\n" + goCode)); err != nil {
		t.Errorf("go does not parse: %v\n%s", err, goCode)
	}
	if !strings.Contains(goCode, "XY int64") && !strings.Contains(goCode, "XY2 int64") {
		t.Errorf("go: two keys of one name need two fields:\n%s", goCode)
	}
	if !strings.Contains(kt, `@SerialName("\$ref")`) || !strings.Contains(kt, "val `when`: Long") || strings.Contains(kt, "tick\n}") {
		t.Errorf("kotlin:\n%s", kt)
	}
}

func TestGenerate_Given_a_list_or_a_value_as_the_body_Then_the_name_is_an_alias_of_it(t *testing.T) {
	cases := []struct{ lang, body, want string }{
		{typegen.TypeScript, `[{"a": 1}, {"a": null}]`, "export type GetOrder = GetOrderItem[]\n\nexport interface GetOrderItem {\n  a: number | null\n}\n"},
		{typegen.TypeScript, `[1, "two"]`, "export type GetOrder = (number | string)[]\n"},
		{typegen.Go, `[1, "two"]`, "type GetOrder []any\n"},
		{typegen.Go, `{}`, "type GetOrder map[string]any\n"},
		{typegen.Kotlin, `"ok"`, "typealias GetOrder = String\n"},
	}
	for _, c := range cases {
		if got := generate(t, c.lang, c.body); got != c.want {
			t.Errorf("%s of %s:\n%q\nwant\n%q", c.lang, c.body, got, c.want)
		}
	}
}

func TestGenerate_Given_two_objects_under_one_name_Then_like_ones_share_a_type_and_unlike_ones_do_not(t *testing.T) {
	got := generate(t, typegen.TypeScript, `{"a": {"owner": {"id": 1}}, "b": {"owner": {"id": 2}}, "c": {"owner": {"name": "x"}}}`)

	if strings.Count(got, "interface Owner {") != 1 || !strings.Contains(got, "interface Owner2 {") {
		t.Fatalf("got:\n%s", got)
	}
}

func TestGenerate_Given_a_language_it_does_not_write_Then_it_says_which_it_does(t *testing.T) {
	if _, err := typegen.Generate("cobol", "x", 1); !errors.Is(err, typegen.ErrLanguage) {
		t.Fatalf("err %v", err)
	}
}
