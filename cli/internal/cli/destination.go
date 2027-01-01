// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"errors"
	"fmt"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"
)

func newDestinationCommand(i do.Injector) *cobra.Command {
	cmd := &cobra.Command{
		Use:   "destination",
		Short: "List and test the places a run's report is sent (chat, PagerDuty, a webhook, ...)",
		Long: "A destination is named once in a collection's flowi.yaml. A Report step of a flow names it, and sends\n" +
			"a message about the run: who failed, why, and when it passes again.",
		Args: cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error { return cmd.Help() },
	}
	cmd.AddCommand(newDestinationLsCommand(i), newDestinationTestCommand(i))
	return cmd
}

// jsonDestination is the stable JSON shape of a destination. It holds no address and no key: those are templates that
// read secrets, and a listing is pasted into tickets.
type jsonDestination struct {
	Collection  string `json:"collection"`
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	Description string `json:"description,omitempty"`
	Request     string `json:"request,omitempty"`
	Severity    string `json:"severity,omitempty"`
}

func newDestinationLsCommand(i do.Injector) *cobra.Command {
	var collection string
	cmd := &cobra.Command{
		Use:   "ls",
		Short: "List the destinations of mounted collections",
		Args:  cobra.NoArgs,
		RunE: func(cmd *cobra.Command, _ []string) error {
			s, err := session(cmd, i)
			if err != nil {
				return err
			}
			if collection != "" {
				if _, err := s.Workspace.Collections().Find(collection); err != nil {
					return err // a name that matches nothing is not "no destinations"
				}
			}
			found := []jsonDestination{}
			for _, c := range s.Workspace.Collections().List() {
				if collection != "" && c.Manifest.Name != collection && string(c.Manifest.ID) != collection {
					continue
				}
				for _, d := range c.Manifest.Destinations {
					found = append(found, jsonDestination{Collection: c.Manifest.Name, Name: d.Name, Kind: d.Kind, Description: d.Description, Request: d.Request, Severity: d.Severity})
				}
			}
			if do.MustInvoke[*GlobalOptions](i).Output == OutputJSON {
				return writeJSON(cmd.OutOrStdout(), found)
			}
			printDestinations(cmd, found)
			return nil
		},
	}
	cmd.Flags().StringVar(&collection, "collection", "", "only this collection (name or id)")
	return cmd
}

func printDestinations(cmd *cobra.Command, found []jsonDestination) {
	out := cmd.OutOrStdout()
	if len(found) == 0 {
		fmt.Fprintln(out, "No destinations. Add them under destinations: in a collection's flowi.yaml, or from Destinations in the app.")
		return
	}
	for _, d := range found {
		fmt.Fprintf(out, "%s: %s  (%s)\n", d.Collection, d.Name, d.Kind)
		if d.Description != "" {
			fmt.Fprintf(out, "    %s\n", d.Description)
		}
	}
}

func newDestinationTestCommand(i do.Injector) *cobra.Command {
	var collection, env string
	cmd := &cobra.Command{
		Use:   "test <name>",
		Short: "Send a sample message to a destination",
		Long: "Sends one sample message, reading the address and key as a run would, so a wrong secret or a revoked hook\n" +
			"shows now and not at the first failure. The sample says a run passed: an incident service closes an incident\n" +
			"and never opens one, so a test pages nobody.",
		Args: cobra.ExactArgs(1),
		RunE: func(cmd *cobra.Command, args []string) error {
			s, err := session(cmd, i)
			if err != nil {
				return err
			}
			c, err := s.Workspace.Collections().Resolve(collection)
			if err != nil {
				return err
			}
			got, err := s.Workspace.Sending().TestDestination(cmd.Context(), c.ID, args[0], env)
			if err != nil {
				return err
			}
			if !got.Sent {
				return errors.New("the destination did not accept the message: " + got.Problem)
			}
			fmt.Fprintf(cmd.OutOrStdout(), "Sent a test message to %s.\n", args[0])
			return nil
		},
	}
	cmd.Flags().StringVar(&collection, "collection", "", "the collection to look in (name or id)")
	cmd.Flags().StringVar(&env, "env", "", "the environment whose values and secrets the destination reads (default: the collection's)")
	return cmd
}
