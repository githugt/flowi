// SPDX-License-Identifier: AGPL-3.0-or-later

package cli

import (
	"errors"

	"github.com/samber/do/v2"
	"github.com/spf13/cobra"

	flowi "github.com/githugt/flowi/lib"
)

// checkSkipSteps tells what skipping the steps named by --skip-step would break (FLW-RUN-022) before the run starts.
// A later step that reads a value a skipped step would have made and has no default fails the run, so that is a usage
// error; a read with a default is a warning and the run goes on.
func checkSkipSteps(cmd *cobra.Command, i do.Injector, s *Session, target flowi.FlowTarget, skip []string) error {
	if len(skip) == 0 {
		return nil
	}
	diags, err := s.Workspace.Flows().CheckSkips(target, skip)
	if err != nil {
		return err
	}
	if err := PrintDiagnostics(cmd.ErrOrStderr(), OutputText, do.MustInvoke[Env](i).Cwd, diags); err != nil {
		return err
	}
	if diags.HasErrors() {
		return &UsageError{Err: errors.New("a step that is not skipped reads what a skipped step makes: skip it too, or give the read a default with ??")}
	}
	return nil
}
