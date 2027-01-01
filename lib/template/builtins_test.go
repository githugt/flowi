// SPDX-License-Identifier: Apache-2.0

package template

import "testing"

// Before: the set of functions and operators a check can use was whatever the expression library allowed, and no test
// named them, so an upgrade or an option could take one away unnoticed.
func TestCheck_Given_the_functions_and_operators_checks_are_written_with_Then_each_one_works(t *testing.T) {
	s := scope(map[string]any{"vars": map[string]any{"list": []any{1, 2, 3}, "name": " Ada "}})
	for _, src := range []string{
		`len(vars.list) == 3`, `all(vars.list, # > 0)`, `any(vars.list, # == 2)`, `none(vars.list, # > 9)`, `one(vars.list, # == 1)`,
		`count(vars.list, # > 1) == 2`, `sum(vars.list) == 6`, `max(vars.list) == 3`, `min(vars.list) == 1`,
		`first(vars.list) == 1`, `last(vars.list) == 3`, `len(filter(vars.list, # > 1)) == 2`, `map(vars.list, # * 2)[2] == 6`,
		`trim(vars.name) == "Ada"`, `upper("a") == "A"`, `lower("A") == "a"`, `split("a,b", ",")[1] == "b"`,
		`int("4") == 4`, `float("1.5") == 1.5`, `string(4) == "4"`, `vars.name contains "Ada"`,
		`trim(vars.name) startsWith "A"`, `trim(vars.name) endsWith "a"`, `trim(vars.name) matches "^A.a$"`, `2 in vars.list`,
	} {
		ok, result, err := Check(src, s)

		if err != nil || !ok {
			t.Errorf("%s: %v %v (%+v)", src, ok, err, result)
		}
	}
}
