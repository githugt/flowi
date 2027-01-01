// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"fmt"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"
)

// newExportDocsCommand is `flowi export docs`: the collection as a documentation site of plain HTML pages.
func newExportDocsCommand(i do.Injector) *cobra.Command {
	var collection, out string
	cmd := &cobra.Command{
		Use:   "docs --out <folder>",
		Short: "Write the collection as a documentation site for people who do not have Flowi",
		Long: "Write an index, a page for each request (what it sends, what it checks, and the examples pinned to it), a page for\n" +
			"each flow (its steps in order) and a page for each notebook, as plain HTML with the style inline: no script and\n" +
			"nothing to fetch, so the folder can go on any file server or be opened from disk.\n\n" +
			"Only what is written in the collection goes into a page: never an environment's values, a secret or a saved\n" +
			"response. A header, query parameter or body field named like a credential shows (redacted) unless it is a\n" +
			"{{template}}. Pages of the same path in the folder are overwritten; other files are left alone.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			if out == "" {
				return &UsageError{Err: fmt.Errorf("docs needs --out <folder> to write the site to")}
			}
			env := do.MustInvoke[Env](i)
			s, err := session(cmd, i)
			if err != nil {
				return err
			}
			c, err := s.Workspace.Collections().Find(collection)
			if err != nil {
				return err
			}
			site, err := s.Workspace.Exports().Docs(c)
			if err != nil {
				return err
			}
			dir := absPath(env.Cwd, out)
			if err := site.WriteTo(dir); err != nil {
				return err
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Wrote %d pages to %s\n", len(site.Files), dir)
			return nil
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&collection, "collection", "", "collection (name or id) to look in (default: the only one mounted)")
	fl.StringVarP(&out, "out", "o", "", "the folder to write the site to")
	return cmd
}
