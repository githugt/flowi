// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"bytes"
	"strings"
	"testing"

	"github.com/samber/do/v2"

	"github.com/githugt/flowi/lib/analysis"
)

// Before: the lines that name what failed the --fail-undocumented gate were never checked.
func TestWriteUndocumented_Given_operations_with_and_without_undocumented_statuses_Then_only_the_first_are_named(t *testing.T) {
	var out bytes.Buffer

	writeUndocumented(&out, analysis.Coverage{Operations: []analysis.OperationCoverage{
		{Request: "orders/get", Version: "1", Undocumented: []int{418, 500}},
		{Request: "orders/list", Version: "1"},
	}})

	if got := out.String(); got != "undocumented: orders/get (version 1) answered 418, 500\n" {
		t.Errorf("got %q", got)
	}
}

func TestCompletion_Given_each_shell_When_asked_for_its_script_Then_one_for_flowi_is_printed(t *testing.T) {
	for _, shell := range []string{"bash", "zsh", "fish", "powershell"} {
		t.Run(shell, func(t *testing.T) {
			i := do.New()
			do.ProvideValue(i, Env{})
			do.ProvideValue(i, &GlobalOptions{ConfigDir: t.TempDir()})
			root := NewRootCommand(i)
			var out bytes.Buffer
			root.SetOut(&out)
			root.SetErr(&bytes.Buffer{})
			root.SetArgs([]string{"completion", shell})

			err := root.Execute()

			if err != nil || !strings.Contains(out.String(), "flowi") || len(out.String()) < 200 {
				t.Errorf("err %v, %d bytes", err, out.Len())
			}
		})
	}
}
