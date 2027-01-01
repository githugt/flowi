// SPDX-License-Identifier: AGPL-3.0-or-later

package vm

import (
	"cmp"
	"slices"
	"strings"

	flowi "github.com/githugt/flowi/lib"
)

// SecretGridRow is one secret name against every environment of the grid.
type SecretGridRow struct {
	Name string
	// Cells are in the order of the grid's environments; nil means that environment does not declare the secret.
	Cells []*flowi.SecretInfo
}

// SecretGrid lines secrets up by name against the environments that declare any, both in the order they came.
func SecretGrid(infos []flowi.SecretInfo) (envs []string, rows []SecretGridRow) {
	for _, i := range infos {
		if !slices.Contains(envs, i.Environment) {
			envs = append(envs, i.Environment)
		}
	}
	at := map[string]int{}
	for _, i := range infos {
		n, ok := at[i.Name]
		if !ok {
			n = len(rows)
			at[i.Name] = n
			rows = append(rows, SecretGridRow{Name: i.Name, Cells: make([]*flowi.SecretInfo, len(envs))})
		}
		rows[n].Cells[slices.Index(envs, i.Environment)] = &i
	}
	return envs, rows
}

// EnvColourName is the colour an environment is drawn in: the one its file gives, else one its name suggests, so that
// production is not taken for local.
func EnvColourName(name, chosen string) string {
	n := strings.ToLower(name)
	guess := ""
	switch {
	case strings.Contains(n, "prod") || n == "live":
		guess = "red"
	case strings.Contains(n, "stag"):
		guess = "blue"
	case strings.Contains(n, "local") || strings.Contains(n, "dev"):
		guess = "green"
	case strings.Contains(n, "qa") || strings.Contains(n, "test"):
		guess = "purple"
	}
	return cmp.Or(chosen, guess, "gray")
}
