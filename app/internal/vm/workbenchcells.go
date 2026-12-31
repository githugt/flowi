// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"slices"

	flowi "github.com/githugt/flowi/lib"
)

// BoolWords writes a column that holds true and false as those words: the database hands them back as 1 and 0. columns
// are the answer's, and a name is such a column only when every table that has it holds true and false in it.
func BoolWords(columns []string, rows [][]string, tables []flowi.WorkbenchTable) {
	kinds := map[string][]string{}
	for _, t := range tables {
		for i, c := range t.Columns {
			if i < len(t.Kinds) {
				kinds[c] = append(kinds[c], t.Kinds[i])
				kinds[t.Name+"_"+c] = append(kinds[t.Name+"_"+c], t.Kinds[i]) // a joined column's name in the answer
			}
		}
	}
	words := map[string]string{"1": "true", "0": "false"}
	for c, name := range columns {
		held := kinds[name]
		if len(held) == 0 || slices.ContainsFunc(held, func(k string) bool { return k != "bool" }) {
			continue
		}
		for _, row := range rows {
			if c < len(row) {
				if word, ok := words[row[c]]; ok {
					row[c] = word
				}
			}
		}
	}
}
