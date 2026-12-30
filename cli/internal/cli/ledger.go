// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"errors"
	"fmt"
	"slices"

	flowi "github.com/githugt/flowi/lib"
	"github.com/githugt/flowi/lib/model"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"
)

func newLedgerCommand(i do.Injector) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "ledger",
		Short: "List and remove what flows created and did not remove (the resource ledger)",
		Long: "A flow registers how to remove what it creates with a cleanup step, and removes it when the run ends. What a run\n" +
			"could not remove, or was told to keep (remove_when: never), stays in the ledger until it is removed here or in the app.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(newLedgerLsCommand(i), newLedgerCleanCommand(i))
	return cmd
}

// jsonLedgerEntry is the stable JSON shape of an entry. Its values are the masked text the saved run holds.
type jsonLedgerEntry struct {
	Run       string            `json:"run"`
	Flow      string            `json:"flow"`
	Env       string            `json:"env,omitempty"`
	Label     string            `json:"label"`
	Request   string            `json:"request"`
	With      map[string]string `json:"with,omitempty"`
	State     string            `json:"state"`
	Detail    string            `json:"detail,omitempty"`
	Removable bool              `json:"removable"`
}

func jsonLedger(in []flowi.LedgerEntry) []jsonLedgerEntry {
	out := make([]jsonLedgerEntry, 0, len(in))
	for _, e := range in {
		out = append(out, jsonLedgerEntry{Run: e.Run, Flow: e.FlowPath, Env: e.Env, Label: e.Label, Request: e.Request, With: e.With, State: e.State, Detail: e.Detail, Removable: e.Removable()})
	}
	return out
}

func newLedgerLsCommand(i do.Injector) *cobra.Command {
	var collection string
	cmd := &cobra.Command{
		Use:   "ls",
		Short: "List what runs created and did not remove",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := session(cmd, i)
			if err != nil {
				return err
			}
			c, err := s.Workspace.Collections().Resolve(collection)
			if err != nil {
				return err
			}
			entries, err := s.Workspace.Runs().Ledger(c.ID)
			if err != nil {
				return err
			}
			if do.MustInvoke[*GlobalOptions](i).Output == OutputJSON {
				return writeJSON(cmd.OutOrStdout(), jsonLedger(entries))
			}
			printLedger(cmd, jsonLedger(entries))
			return nil
		},
	}
	cmd.Flags().StringVar(&collection, "collection", "", "the collection to look in (name or id)")
	return cmd
}

func printLedger(cmd *cobra.Command, entries []jsonLedgerEntry) {
	out := cmd.OutOrStdout()
	if len(entries) == 0 {
		fmt.Fprintln(out, "Nothing left behind: every run removed what it created.")
		return
	}
	for _, e := range entries {
		fmt.Fprintf(out, "%s  %s  %s: %s (%s)\n", e.Run, e.Flow, e.State, e.Label, e.Request)
		if e.Detail != "" {
			fmt.Fprintf(out, "    %s\n", e.Detail)
		}
	}
}

func newLedgerCleanCommand(i do.Injector) *cobra.Command {
	var collection string
	var all bool
	cmd := &cobra.Command{
		Use:   "clean [run-id]",
		Short: "Remove what a run created, or everything in the ledger (--all)",
		Long: "Sends each removal again, the last made first, in the environment the run used. A thing whose values held a\n" +
			"secret, or that had headers, cannot be removed afterwards: a saved run keeps neither.",
		Args: cobra.MaximumNArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			if all == (len(args) == 1) {
				return &UsageError{Err: errors.New("give a run id, or --all")}
			}
			s, err := session(cmd, i)
			if err != nil {
				return err
			}
			c, err := s.Workspace.Collections().Resolve(collection)
			if err != nil {
				return err
			}
			entries, err := s.Workspace.Runs().Ledger(c.ID)
			if err != nil {
				return err
			}
			targets := ledgerRuns(entries, args, all)
			if len(targets) == 0 {
				fmt.Fprintln(cmd.OutOrStdout(), "Nothing to remove.")
				return nil
			}
			return cleanRuns(cmd, s.Workspace.Runs(), c.ID, targets)
		},
	}
	cmd.Flags().StringVar(&collection, "collection", "", "the collection to look in (name or id)")
	cmd.Flags().BoolVar(&all, "all", false, "remove what every run in the ledger left")
	return cmd
}

// ledgerRuns are the runs to clean, as flow target and run id, oldest first so what was made first is removed last.
func ledgerRuns(entries []flowi.LedgerEntry, args []string, all bool) []flowi.LedgerEntry {
	var out []flowi.LedgerEntry
	seen := map[string]bool{}
	for _, e := range slices.Backward(entries) {
		if seen[e.Run] || (!all && e.Run != args[0]) {
			continue
		}
		seen[e.Run] = true
		out = append(out, e)
	}
	return out
}

func cleanRuns(cmd *cobra.Command, runs flowi.Runs, collection model.ID, targets []flowi.LedgerEntry) error {
	var failed int
	for _, e := range targets {
		got, err := runs.CleanUp(cmd.Context(), flowi.FlowTarget{Collection: collection, Flow: e.Flow}, e.Run)
		if err != nil {
			return err
		}
		fmt.Fprintf(cmd.OutOrStdout(), "%s: removed %d, failed %d, skipped %d\n", e.Run, got.Removed, got.Failed, got.Skipped)
		for _, p := range got.Problems {
			fmt.Fprintf(cmd.OutOrStdout(), "    %s\n", p)
		}
		failed += got.Failed + got.Skipped
	}
	if failed > 0 {
		return fmt.Errorf("%d could not be removed", failed)
	}
	return nil
}
