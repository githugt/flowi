// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"encoding/json"
	"fmt"
	"strings"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	flowi "github.com/githugt/flowi/lib"
)

// reachJSON is what --output json prints for new flow --reach.
type reachJSON struct {
	Flow       string      `json:"flow"`
	Goal       string      `json:"goal"`
	Steps      []reachStep `json:"steps"`
	FlowInputs []string    `json:"flow_inputs"`
	Notes      []string    `json:"notes"`
	Created    bool        `json:"created"`
}

type reachStep struct {
	ID      string   `json:"id"`
	Request string   `json:"request"`
	Writes  string   `json:"writes,omitempty"`
	Inputs  []string `json:"inputs"`
}

// runNewReach is `flowi new flow --reach <request>`: the chain builder of the app. It works out the requests that make
// the values the goal reads, prints the steps, and creates the flow unless --dry-run.
func runNewReach(cmd *cobra.Command, i do.Injector, args []string, f newFlowFlags) error {
	if f.from != "" || len(f.set) > 0 {
		return &UsageError{Err: fmt.Errorf("--reach and --from build a flow in different ways: use one")}
	}
	s, err := session(cmd, i)
	if err != nil {
		return err
	}
	target, err := s.Workspace.Collections().Resolve(f.collection)
	if err != nil {
		return err
	}
	plan, err := s.Workspace.Flows().PlanReach(target.ID, f.reach)
	if err != nil {
		return err
	}
	if len(args) == 1 {
		plan.Name, plan.Flow.Name = args[0], args[0]
	}
	if !f.dryRun {
		if _, err := s.Workspace.Flows().CreateReach(plan); err != nil {
			return err
		}
	}
	return printReach(cmd, do.MustInvoke[*GlobalOptions](i).Output, plan, !f.dryRun)
}

func printReach(cmd *cobra.Command, output string, plan flowi.ReachPlan, created bool) error {
	out := cmd.OutOrStdout()
	if output == OutputJSON {
		res := reachJSON{Flow: plan.Name, Goal: plan.Goal, Steps: []reachStep{}, FlowInputs: append([]string{}, plan.FlowInputs...), Notes: append([]string{}, plan.Notes...), Created: created}
		for _, st := range plan.Steps {
			rs := reachStep{ID: st.ID, Request: st.Request, Writes: st.Writes, Inputs: []string{}}
			for _, in := range st.Inputs {
				rs.Inputs = append(rs.Inputs, in.Name+" <- "+in.From)
			}
			res.Steps = append(res.Steps, rs)
		}
		data, err := json.MarshalIndent(res, "", "  ")
		if err != nil {
			return fmt.Errorf("encoding the plan: %w", err)
		}
		_, err = fmt.Fprintln(out, string(data))
		return err
	}
	verb := "Would create"
	if created {
		verb = "Created"
	}
	if _, err := fmt.Fprintf(out, "%s flow %s, which reaches %s in %s:\n", verb, plan.Name, plan.Goal, plural(len(plan.Steps), "step")); err != nil {
		return err
	}
	for n, st := range plan.Steps {
		if _, err := fmt.Fprintf(out, "  %d. %s (%s)%s\n", n+1, st.ID, st.Request, reachInputs(st)); err != nil {
			return err
		}
	}
	for _, note := range plan.Notes {
		cmd.PrintErrf("Note: %s\n", note)
	}
	if len(plan.FlowInputs) > 0 {
		cmd.PrintErrf("Nothing in the collection makes %s: the flow asks for them as inputs (flowi run %s --input name=value).\n", strings.Join(plan.FlowInputs, ", "), plan.Name)
	}
	for _, st := range plan.Steps {
		if st.Writes != "" && st.Request != plan.Goal {
			cmd.PrintErrf("Warning: step %s changes data (%s) every time the flow runs.\n", st.ID, st.Writes)
		}
	}
	return nil
}

// reachInputs says where a step's values come from, for the printed plan.
func reachInputs(st flowi.ReachStep) string {
	if len(st.Inputs) == 0 {
		return ""
	}
	parts := make([]string, len(st.Inputs))
	for n, in := range st.Inputs {
		parts[n] = in.Name + " from " + in.From
	}
	return ": " + strings.Join(parts, ", ")
}
