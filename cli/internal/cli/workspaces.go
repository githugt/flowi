// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"errors"
	"fmt"
	"text/tabwriter"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	flowi "github.com/githugt/flowi/lib"
)

// newWorkspacesCommand is the set of workspaces: list, make, rename, choose, put away and remove. (`workspace` is the one
// that is open, and the collections mounted in it.) None of these opens a workspace.
func newWorkspacesCommand(i do.Injector) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "workspaces",
		Short: "List, create, rename, choose and remove workspaces",
		Long: `A workspace keeps your settings, environments, vault, drafts and trash, and the list of collections you have mounted.
Flowi opens one at a time: the chosen one (see "use"), or the one named by --workspace or FLOWI_WORKSPACE for a single run.
A workspace is named by its folder name or by the name you gave it.`,
		Args: cobra.NoArgs,
	}
	cmd.AddCommand(
		newWorkspacesLsCommand(i),
		newWorkspacesNewCommand(i),
		newWorkspacesRenameCommand(i),
		newWorkspacesUseCommand(i),
		newWorkspacesRmCommand(i),
		newWorkspacesRestoreCommand(i),
	)
	return cmd
}

func workspaceList(i do.Injector) (*flowi.Workspaces, error) {
	g := do.MustInvoke[*GlobalOptions](i)
	env := do.MustInvoke[Env](i)
	paths, err := g.Paths(env.Environ)
	if err != nil {
		return nil, err
	}
	return flowi.NewWorkspaces(paths), nil
}

// workspaceUsage makes the errors a person can fix (a wrong name, a clash, the one in use) usage errors.
func workspaceUsage(err error) error {
	for _, e := range []error{flowi.ErrNoSuchWorkspace, flowi.ErrWorkspaceInUse, flowi.ErrWorkspaceNameTaken, flowi.ErrWorkspaceNeedsAName} {
		if errors.Is(err, e) {
			return &UsageError{Err: err}
		}
	}
	return err
}

func newWorkspacesLsCommand(i do.Injector) *cobra.Command {
	var all bool
	cmd := &cobra.Command{
		Use:   "ls",
		Short: "List workspaces",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			ws, err := workspaceList(i)
			if err != nil {
				return err
			}
			list, err := ws.List(all)
			if err != nil {
				return err
			}
			if do.MustInvoke[*GlobalOptions](i).Output == OutputJSON {
				return writeJSONLines(cmd.OutOrStdout(), list)
			}
			tw := tabwriter.NewWriter(cmd.OutOrStdout(), 0, 0, 2, ' ', 0)
			_, _ = fmt.Fprintln(tw, "FOLDER\tNAME\tCOLLECTIONS\tSTATE")
			for _, w := range list {
				state := ""
				switch {
				case w.Active:
					state = "in use"
				case w.Hidden:
					state = "put away"
				}
				_, _ = fmt.Fprintf(tw, "%s\t%s\t%d\t%s\n", w.Name, w.Display, w.Collections, state)
			}
			return tw.Flush()
		},
	}
	cmd.Flags().BoolVar(&all, "all", false, "also list the workspaces that were put away")
	return cmd
}

func newWorkspacesNewCommand(i do.Injector) *cobra.Command {
	var use bool
	cmd := &cobra.Command{
		Use:   "new <name>",
		Short: "Create a workspace",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ws, err := workspaceList(i)
			if err != nil {
				return err
			}
			w, err := ws.Create(args[0])
			if err != nil {
				return workspaceUsage(err)
			}
			cmd.Printf("Created %s (folder %s)\n", w.Display, w.Name)
			if use {
				if _, err := ws.Use(w.Name); err != nil {
					return err
				}
				cmd.Printf("%s opens at the next start\n", w.Display)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&use, "use", false, "also make it the workspace that opens")
	return cmd
}

func newWorkspacesRenameCommand(i do.Injector) *cobra.Command {
	return &cobra.Command{
		Use:   "rename <workspace> <new name>",
		Short: "Give a workspace another name (its folder does not move)",
		Args:  cobra.ExactArgs(2),
		RunE: func(cmd *cobra.Command, args []string) error {
			ws, err := workspaceList(i)
			if err != nil {
				return err
			}
			w, err := ws.Rename(args[0], args[1])
			if err != nil {
				return workspaceUsage(err)
			}
			cmd.Printf("Renamed to %s (folder %s)\n", w.Display, w.Name)
			return nil
		},
	}
}

func newWorkspacesUseCommand(i do.Injector) *cobra.Command {
	return &cobra.Command{
		Use:   "use <workspace>",
		Short: "Choose the workspace that opens, in the app and here",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ws, err := workspaceList(i)
			if err != nil {
				return err
			}
			w, err := ws.Use(args[0])
			if err != nil {
				return workspaceUsage(err)
			}
			cmd.Printf("%s opens at the next start\n", w.Display)
			return nil
		},
	}
}

func newWorkspacesRmCommand(i do.Injector) *cobra.Command {
	var permanent bool
	cmd := &cobra.Command{
		Use:   "rm <workspace>",
		Short: "Remove a workspace from the list (its files stay unless --permanent)",
		Long: `Takes a workspace out of the list. Its folder and everything in it stay on the disk, and "restore" brings it back.
With --permanent the folder is removed as well: moved to the system's trash (the Recycle Bin on Windows) and, where the
system has none, erased. The workspace that is in use cannot be removed: choose another with "use" first.`,
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ws, err := workspaceList(i)
			if err != nil {
				return err
			}
			res, err := ws.Remove(args[0], permanent)
			if err != nil {
				return workspaceUsage(err)
			}
			switch {
			case res.Trashed:
				cmd.Printf("Removed %s; its folder %s is in the trash\n", res.Info.Display, res.Info.Path)
			case res.Files:
				cmd.Printf("Removed %s; there is no trash here, so its folder %s was erased\n", res.Info.Display, res.Info.Path)
			default:
				cmd.Printf("Removed %s from the list; its files are still in %s (\"flowi workspaces restore %s\" brings it back)\n", res.Info.Display, res.Info.Path, res.Info.Name)
			}
			return nil
		},
	}
	cmd.Flags().BoolVar(&permanent, "permanent", false, "also remove the workspace's folder: to the system's trash, or erased where there is none")
	return cmd
}

func newWorkspacesRestoreCommand(i do.Injector) *cobra.Command {
	return &cobra.Command{
		Use:   "restore <workspace>",
		Short: "List a workspace that was removed without --permanent again",
		Args:  cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			ws, err := workspaceList(i)
			if err != nil {
				return err
			}
			w, err := ws.Restore(args[0])
			if err != nil {
				return workspaceUsage(err)
			}
			cmd.Printf("%s is listed again\n", w.Display)
			return nil
		},
	}
}
