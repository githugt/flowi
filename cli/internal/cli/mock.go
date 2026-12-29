// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"fmt"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"
)

type mockFlags struct {
	collection, spec string
	apply            bool
}

func newMockCommand(i do.Injector) *cobra.Command {
	var f mockFlags
	cmd := &cobra.Command{
		Use:   "mock",
		Short: "Pin an example answer for each response an OpenAPI description documents, so 'flowi serve' can mock the API",
		Long: "Read the OpenAPI description the collection kept and plan a pinned example for each documented response of\n" +
			"each operation: the example the description gives for it, else one made from its schema (a value that fits its\n" +
			"type, format, bounds and enum; the same every time). 'flowi serve' answers calls from pinned examples, so the API\n" +
			"can be used by a front end before any back end exists, and is mocked again from the description after a\n" +
			"'flowi sync'.\n\n" +
			"Nothing is written unless you pass --apply. An example that already exists is never replaced, so one you wrote\n" +
			"or edited stays what is served.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := session(cmd, i)
			if err != nil {
				return err
			}
			collection, err := s.Workspace.Collections().Find(f.collection)
			if err != nil {
				return err
			}
			plan, err := s.Workspace.Specs().Mock(collection, f.spec)
			if err != nil {
				return err
			}
			out := cmd.OutOrStdout()
			for _, e := range plan.Examples {
				fmt.Fprintf(out, "+ %s  %d  %s\n", e.Request, e.Status, e.File)
			}
			for _, e := range plan.Kept {
				fmt.Fprintf(out, "= %s  %d  %s (already there, kept)\n", e.Request, e.Status, e.File)
			}
			for _, p := range plan.NoRequest {
				fmt.Fprintf(out, "! %s has no request in the collection: import or sync the description first\n", p)
			}
			if !f.apply {
				fmt.Fprintf(out, "%d examples would be written. Run again with --apply to write them.\n", len(plan.Examples))
				return nil
			}
			if err := s.Workspace.Specs().ApplyMock(plan); err != nil {
				return err
			}
			fmt.Fprintf(out, "Wrote %d examples. Run 'flowi serve' to answer calls with them.\n", len(plan.Examples))
			return nil
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&f.collection, "collection", "", "collection (name or id) to look in (default: the only one mounted)")
	fl.StringVar(&f.spec, "spec", "", "the name of the kept description (default: the only one)")
	fl.BoolVar(&f.apply, "apply", false, "write the examples")
	return cmd
}
