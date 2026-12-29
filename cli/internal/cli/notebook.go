// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"fmt"
	"strings"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	flowi "github.com/githugt/flowi/lib"
)

type notebookFlags struct {
	collection, env, out string
	title, style         string
	steps                []string
	blocks               []int
	write, stop, html    bool
}

func newNotebookCommand(i do.Injector) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "notebook",
		Short: "List, run and export notebooks: Markdown pages with live request and flow blocks",
		Long: "A notebook is a Markdown page in the collection's notebooks/ folder, for a runbook, an onboarding guide or a\n" +
			"\"how do I call this\". A fenced block whose language is flowi runs a request or a flow:\n\n" +
			"  ```flowi\n  name: login\n  request: auth/login\n  with:\n    email: ada@example.com\n  ```\n\n" +
			"A later block can use what an earlier named one left: {{blocks.login.token}}. Credential-named values are never\n" +
			"written into the page.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(newNotebookLsCommand(i), newNotebookNewCommand(i), newNotebookRunCommand(i), newNotebookExportCommand(i))
	return cmd
}

func newNotebookLsCommand(i do.Injector) *cobra.Command {
	var f notebookFlags
	cmd := &cobra.Command{
		Use:   "ls",
		Short: "List the notebooks of a collection",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := session(cmd, i)
			if err != nil {
				return err
			}
			c, err := s.Workspace.Collections().Find(f.collection)
			if err != nil {
				return err
			}
			list, err := s.Workspace.Notebooks().List(c)
			if err != nil {
				return err
			}
			if do.MustInvoke[*GlobalOptions](i).Output == OutputJSON {
				return writeJSON(cmd.OutOrStdout(), nonNil(list))
			}
			for _, n := range list {
				fmt.Fprintf(cmd.OutOrStdout(), "%s\t%d blocks", n.Name, n.Blocks)
				if n.Problems > 0 {
					fmt.Fprintf(cmd.OutOrStdout(), ", %d cannot run", n.Problems)
				}
				fmt.Fprintln(cmd.OutOrStdout())
			}
			return nil
		},
	}
	cmd.Flags().StringVar(&f.collection, "collection", "", "collection (name or id) to look in (default: the only one mounted)")
	return cmd
}

func newNotebookNewCommand(i do.Injector) *cobra.Command {
	var f notebookFlags
	cmd := &cobra.Command{
		Use:   "new <name>",
		Short: "Make a notebook with a block for each request or flow you name",
		Long: "Make a notebook in the collection's notebooks/ folder. Each --step is a request (or flow:<path>) to run, in order;\n" +
			"its block gets a name, and a value for each input it needs: the request's own default, what an earlier block\n" +
			"leaves ({{blocks.login.token}}), or an empty one to fill in. --style is steps (the default), howto (one request,\n" +
			"what it needs and a block to try it) or blank.",
		Example: "  flowi notebook new first-login --title \"First login\" --step auth/login --step auth/verify",
		Args:    cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := session(cmd, i)
			if err != nil {
				return err
			}
			c, err := s.Workspace.Collections().Find(f.collection)
			if err != nil {
				return err
			}
			var steps []flowi.NotebookStep
			for _, st := range f.steps {
				kind, target := "request", st
				if rest, ok := strings.CutPrefix(st, "flow:"); ok {
					kind, target = "flow", rest
				}
				steps = append(steps, flowi.NotebookStep{Kind: kind, Target: target})
			}
			page, err := s.Workspace.Notebooks().New(c, args[0], f.title, flowi.NotebookStyle(f.style), steps)
			if err != nil {
				return err
			}
			if do.MustInvoke[*GlobalOptions](i).Output == OutputJSON {
				return writeJSON(cmd.OutOrStdout(), page)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "made notebooks/%s.md with %d blocks\n", page.Name, len(page.Blocks))
			return nil
		},
	}
	cmd.Flags().StringVar(&f.collection, "collection", "", "collection (name or id) to make it in (default: the only one mounted)")
	cmd.Flags().StringVar(&f.title, "title", "", "the page's title (default: the name)")
	cmd.Flags().StringVar(&f.style, "style", "steps", "steps, howto or blank")
	cmd.Flags().StringArrayVar(&f.steps, "step", nil, "a request path, or flow:<path>, to run (repeat for more)")
	return cmd
}

func newNotebookRunCommand(i do.Injector) *cobra.Command {
	var f notebookFlags
	cmd := &cobra.Command{
		Use:   "run <name>",
		Short: "Run the blocks of a notebook and show the page with their results",
		Long: "Run the blocks of a notebook in order and print the page with each result under its block, as Markdown (or\n" +
			"as a page of HTML with --html). Nothing is written to the notebook unless you pass --write, which puts the\n" +
			"results under their blocks in its file; a second run replaces them. --block runs only the numbered blocks\n" +
			"(from 0). Exits 1 when a block did not pass.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error { return runNotebook(cmd, i, args[0], f) },
	}
	fl := cmd.Flags()
	fl.StringVar(&f.collection, "collection", "", "collection (name or id) to look in (default: the only one mounted)")
	fl.StringVar(&f.env, "env", "", "environment to run in (default: the collection's default)")
	fl.IntSliceVar(&f.blocks, "block", nil, "run only this block (from 0); repeat for several")
	fl.BoolVar(&f.write, "write", false, "put the results under their blocks in the notebook's file")
	fl.BoolVar(&f.stop, "stop", false, "stop at the first block that does not pass")
	fl.BoolVar(&f.html, "html", false, "print a self-contained HTML page instead of Markdown")
	return cmd
}

func runNotebook(cmd *cobra.Command, i do.Injector, name string, f notebookFlags) error {
	s, err := session(cmd, i)
	if err != nil {
		return err
	}
	c, err := s.Workspace.Collections().Find(f.collection)
	if err != nil {
		return err
	}
	run, err := s.Workspace.Notebooks().Run(cmd.Context(), c, name, notebookRunOptions(f))
	if err != nil {
		return err
	}
	out := run.Page
	if f.html {
		out = s.Workspace.Notebooks().HTML(name, run.Page)
	}
	fmt.Fprint(cmd.OutOrStdout(), out)
	if run.Failed > 0 {
		return Exit(ExitFailed)
	}
	return nil
}

func notebookRunOptions(f notebookFlags) flowi.NotebookRunOptions {
	return flowi.NotebookRunOptions{Env: f.env, Only: f.blocks, Write: f.write, Stop: f.stop}
}

func newNotebookExportCommand(i do.Injector) *cobra.Command {
	var f notebookFlags
	cmd := &cobra.Command{
		Use:   "export <name>",
		Short: "Write a notebook as one self-contained HTML page, without running it",
		Long: "Write the notebook as it is saved (with the results it already has under its blocks) as an HTML page with no\n" +
			"script and nothing to fetch, to mail or put on a wiki. Without --out the page goes to standard output.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			env := do.MustInvoke[Env](i)
			s, err := session(cmd, i)
			if err != nil {
				return err
			}
			c, err := s.Workspace.Collections().Find(f.collection)
			if err != nil {
				return err
			}
			page, err := s.Workspace.Notebooks().Read(c, args[0])
			if err != nil {
				return err
			}
			out := s.Workspace.Notebooks().HTML(page.Name, page.Text)
			return writeExport(cmd, env.Cwd, f.out, []byte(out))
		},
	}
	fl := cmd.Flags()
	fl.StringVar(&f.collection, "collection", "", "collection (name or id) to look in (default: the only one mounted)")
	fl.StringVarP(&f.out, "out", "o", "", "write the page to this file")
	return cmd
}
